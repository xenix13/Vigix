//go:build windows

package logs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/selfstat"
)

// Lecture des journaux Windows (System, Application, Security par défaut) par
// l'API native wevtapi, en abonnement : Windows réveille l'agent quand un
// événement arrive, sans lancer de processus ni relire le journal. wevtutil
// reste en secours si l'API est indisponible.

var (
	wevtapi              = windows.NewLazySystemDLL("wevtapi.dll")
	procEvtSubscribe     = wevtapi.NewProc("EvtSubscribe")
	procEvtQuery         = wevtapi.NewProc("EvtQuery")
	procEvtNext          = wevtapi.NewProc("EvtNext")
	procEvtRender        = wevtapi.NewProc("EvtRender")
	procEvtFormatMessage = wevtapi.NewProc("EvtFormatMessage")
	procEvtOpenPublisher = wevtapi.NewProc("EvtOpenPublisherMetadata")
	procEvtCreateBM      = wevtapi.NewProc("EvtCreateBookmark")
	procEvtClose         = wevtapi.NewProc("EvtClose")
)

const (
	evtQueryChannelPath      = 0x1
	evtQueryReverseDirection = 0x200
	evtSubscribeFuture       = 1
	evtSubscribeAfterBM      = 3
	evtRenderEventXML        = 1
	evtFormatMessageXML      = 9
	errNoMoreItems           = syscall.Errno(259)
	errInsufficientBuffer    = syscall.Errno(122)
	firstStartEvents         = 300  // historique lu au tout premier démarrage
	batchMax                 = 2000 // événements lus au plus par réveil
)

// FollowEventLog relève les nouveaux événements des journaux Windows.
func FollowEventLog(ctx context.Context, dir string, channels []string, s *Store, logf func(string, ...any)) {
	if len(channels) == 0 {
		channels = []string{"System", "Application", "Security"}
	}
	st := newEvtState(filepath.Join(dir, "eventlog.json"))
	if err := wevtapi.Load(); err != nil {
		logf(i18n.T("journaux : API des journaux Windows indisponible (%v), lecture par wevtutil"), err)
		pollWevtutil(ctx, channels, st, s, logf)
		return
	}
	r := &evtReader{pub: map[string]uintptr{}}
	defer r.close()
	var wg sync.WaitGroup
	for _, ch := range channels {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := r.follow(ctx, ch, st, s); err != nil && ctx.Err() == nil {
				logf(i18n.T("journaux : abonnement au journal Windows %s impossible (%v), lecture par wevtutil"), ch, err)
				pollWevtutil(ctx, []string{ch}, st, s, logf)
			}
		}()
	}
	wg.Wait()
}

// evtState : dernier numéro d'enregistrement lu par journal, gardé sur disque
// (même fichier qu'avant : les agents mis à jour reprennent où ils en étaient).
type evtState struct {
	path  string
	mu    sync.Mutex
	last  map[string]uint64
	saved time.Time
}

func newEvtState(path string) *evtState {
	st := &evtState{path: path, last: map[string]uint64{}}
	if b, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(b, &st.last)
	}
	return st
}

func (st *evtState) get(ch string) (uint64, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	id, ok := st.last[ch]
	return id, ok
}

// set enregistre le numéro lu ; écrit sur disque au plus toutes les 10 s.
func (st *evtState) set(ch string, id uint64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if old, ok := st.last[ch]; ok && id <= old {
		return
	}
	st.last[ch] = id
	if time.Since(st.saved) >= 10*time.Second {
		b, _ := json.Marshal(st.last)
		_ = os.WriteFile(st.path, b, 0o600)
		st.saved = time.Now()
	}
}

func (st *evtState) flush() {
	st.mu.Lock()
	defer st.mu.Unlock()
	b, _ := json.Marshal(st.last)
	_ = os.WriteFile(st.path, b, 0o600)
}

type evtReader struct {
	mu  sync.Mutex
	pub map[string]uintptr // métadonnées des fournisseurs (textes des messages), 0 si absentes
}

func (r *evtReader) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, h := range r.pub {
		if h != 0 {
			evtClose(h)
		}
	}
}

func (r *evtReader) follow(ctx context.Context, ch string, st *evtState, s *Store) error {
	defer st.flush()
	signal, err := windows.CreateEvent(nil, 1, 1, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(signal)

	var bookmark uintptr
	flags := uintptr(evtSubscribeAfterBM)
	if id, ok := st.get(ch); ok {
		bookmark, err = createBookmark(ch, id)
		if err != nil {
			return err
		}
	} else {
		// Premier démarrage : les derniers événements, puis tout ce qui suit.
		id, err := r.backfill(ch, st, s)
		if err != nil {
			return err
		}
		if id > 0 {
			if bookmark, err = createBookmark(ch, id); err != nil {
				return err
			}
		} else {
			flags = evtSubscribeFuture
		}
	}
	if bookmark != 0 {
		defer evtClose(bookmark)
	}
	chp, _ := windows.UTF16PtrFromString(ch)
	q, _ := windows.UTF16PtrFromString("*")
	sub, _, e := procEvtSubscribe.Call(0, uintptr(signal), uintptr(unsafe.Pointer(chp)), uintptr(unsafe.Pointer(q)),
		bookmark, 0, 0, flags)
	if sub == 0 {
		return e
	}
	defer evtClose(sub)

	for {
		// Attente d'un événement, en vérifiant l'arrêt toutes les 2 s.
		ev, _ := windows.WaitForSingleObject(signal, 2000)
		if ctx.Err() != nil {
			return nil
		}
		if ev != windows.WAIT_OBJECT_0 {
			continue
		}
		_ = windows.ResetEvent(signal) // avant de vider : rien n'est perdu entre les deux
		if err := r.drain(sub, ch, st, s, batchMax); err != nil {
			return err
		}
		// Rafale (ex. ouvertures de session sur un contrôleur de domaine) :
		// on regroupe plutôt que de se réveiller à chaque événement.
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(time.Second):
		}
	}
}

// backfill lit les derniers événements du journal ; renvoie le numéro du plus récent.
func (r *evtReader) backfill(ch string, st *evtState, s *Store) (uint64, error) {
	chp, _ := windows.UTF16PtrFromString(ch)
	q, _ := windows.UTF16PtrFromString("*")
	rs, _, e := procEvtQuery.Call(0, uintptr(unsafe.Pointer(chp)), uintptr(unsafe.Pointer(q)),
		evtQueryChannelPath|evtQueryReverseDirection)
	if rs == 0 {
		return 0, e
	}
	defer evtClose(rs)
	var xmls []string
	for len(xmls) < firstStartEvents {
		hs, err := evtNext(rs, 50, 0)
		if err != nil {
			if errors.Is(err, errNoMoreItems) {
				break
			}
			return 0, err
		}
		for _, h := range hs {
			xmls = append(xmls, r.eventXML(h))
			evtClose(h)
		}
	}
	// Du plus ancien au plus récent.
	for i, j := 0, len(xmls)-1; i < j; i, j = i+1, j-1 {
		xmls[i], xmls[j] = xmls[j], xmls[i]
	}
	maxID := r.add(xmls, s)
	if maxID > 0 {
		st.set(ch, maxID)
	} else {
		st.set(ch, 0)
	}
	return maxID, nil
}

// drain lit les événements arrivés depuis le dernier réveil.
func (r *evtReader) drain(sub uintptr, ch string, st *evtState, s *Store, limit int) error {
	var xmls []string
	for len(xmls) < limit {
		hs, err := evtNext(sub, 100, 0)
		if err != nil {
			if errors.Is(err, errNoMoreItems) {
				break
			}
			return err
		}
		for _, h := range hs {
			xmls = append(xmls, r.eventXML(h))
			evtClose(h)
		}
	}
	if len(xmls) == 0 {
		return nil
	}
	if id := r.add(xmls, s); id > 0 {
		st.set(ch, id)
	}
	return nil
}

func (r *evtReader) add(xmls []string, s *Store) uint64 {
	if len(xmls) == 0 {
		return 0
	}
	entries, maxID := ParseWinEvents([]byte("<Events>" + strings.Join(xmls, "") + "</Events>"))
	now := time.Now().UnixMilli()
	for _, e := range entries {
		if e.T == 0 {
			e.T = now
		}
		s.Add(e)
	}
	return maxID
}

var providerAttr = regexp.MustCompile(`<Provider Name=['"]([^'"]+)['"]`)

// eventXML : l'événement avec son message rendu (comme wevtutil /f:RenderedXml),
// ou sans message si le fournisseur ne le décrit pas.
func (r *evtReader) eventXML(h uintptr) string {
	raw := renderXML(h)
	if m := providerAttr.FindStringSubmatch(raw); m != nil {
		if pub := r.publisher(m[1]); pub != 0 {
			if full := formatXML(pub, h); full != "" {
				return full
			}
		}
	}
	return raw
}

func (r *evtReader) publisher(name string) uintptr {
	r.mu.Lock()
	defer r.mu.Unlock()
	if h, ok := r.pub[name]; ok {
		return h
	}
	np, _ := windows.UTF16PtrFromString(name)
	h, _, _ := procEvtOpenPublisher.Call(0, uintptr(unsafe.Pointer(np)), 0, 0, 0)
	r.pub[name] = h // 0 retenu aussi : on ne réessaie pas à chaque événement
	return h
}

func evtNext(rs uintptr, n int, timeout uint32) ([]uintptr, error) {
	hs := make([]uintptr, n)
	var got uint32
	ok, _, e := procEvtNext.Call(rs, uintptr(n), uintptr(unsafe.Pointer(&hs[0])), uintptr(timeout), 0,
		uintptr(unsafe.Pointer(&got)))
	if ok == 0 {
		return nil, e
	}
	return hs[:got], nil
}

func renderXML(h uintptr) string {
	buf := make([]uint16, 4096)
	for range 3 {
		var used, props uint32
		ok, _, e := procEvtRender.Call(0, h, evtRenderEventXML, uintptr(len(buf)*2),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)), uintptr(unsafe.Pointer(&props)))
		if ok != 0 {
			return windows.UTF16ToString(buf)
		}
		if !errors.Is(e, errInsufficientBuffer) {
			return ""
		}
		buf = make([]uint16, used/2+1)
	}
	return ""
}

func formatXML(pub, h uintptr) string {
	buf := make([]uint16, 8192)
	for range 3 {
		var used uint32
		ok, _, e := procEvtFormatMessage.Call(pub, h, 0, 0, 0, evtFormatMessageXML, uintptr(len(buf)),
			uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&used)))
		if ok != 0 {
			return windows.UTF16ToString(buf)
		}
		if !errors.Is(e, errInsufficientBuffer) {
			return ""
		}
		buf = make([]uint16, used+1)
	}
	return ""
}

func createBookmark(ch string, id uint64) (uintptr, error) {
	x := fmt.Sprintf(`<BookmarkList><Bookmark Channel='%s' RecordId='%d' IsCurrent='true'/></BookmarkList>`,
		strings.ReplaceAll(ch, "'", "&apos;"), id)
	xp, _ := windows.UTF16PtrFromString(x)
	h, _, e := procEvtCreateBM.Call(uintptr(unsafe.Pointer(xp)))
	if h == 0 {
		return 0, e
	}
	return h, nil
}

func evtClose(h uintptr) { procEvtClose.Call(h) }

// pollWevtutil : secours, toutes les 30 s avec wevtutil.
func pollWevtutil(ctx context.Context, channels []string, st *evtState, s *Store, logf func(string, ...any)) {
	defer st.flush()
	warned := map[string]bool{}
	for {
		for _, ch := range channels {
			var args []string
			if id, ok := st.get(ch); ok {
				args = []string{"qe", ch, fmt.Sprintf("/q:*[System[EventRecordID>%d]]", id), "/f:RenderedXml", "/e:Events", "/c:2000"}
			} else {
				args = []string{"qe", ch, "/rd:true", "/c:300", "/f:RenderedXml", "/e:Events"} // premier démarrage
			}
			cmd := exec.CommandContext(ctx, "wevtutil", args...)
			cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
			out, err := selfstat.Output(cmd)
			if err != nil {
				if !warned[ch] && ctx.Err() == nil {
					logf(i18n.T("journaux : lecture du journal Windows %s impossible : %v"), ch, err)
					warned[ch] = true
				}
				continue
			}
			entries, maxID := ParseWinEvents(out)
			now := time.Now().UnixMilli()
			for i := len(entries) - 1; i >= 0; i-- {
				if entries[i].T == 0 {
					entries[i].T = now
				}
			}
			for _, e := range entries {
				s.Add(e)
			}
			if _, ok := st.get(ch); maxID > 0 || !ok {
				st.set(ch, maxID)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}
