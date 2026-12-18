package logs

import (
	"encoding/xml"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// Événement Windows tel que rendu par « wevtutil qe … /f:RenderedXml ».
type winEvent struct {
	System struct {
		Provider struct {
			Name string `xml:"Name,attr"`
		} `xml:"Provider"`
		EventID     string `xml:"EventID"`
		Level       int    `xml:"Level"`
		Keywords    string `xml:"Keywords"`
		TimeCreated struct {
			SystemTime string `xml:"SystemTime,attr"`
		} `xml:"TimeCreated"`
		RecordID uint64 `xml:"EventRecordID"`
		Channel  string `xml:"Channel"`
		Computer string `xml:"Computer"`
	} `xml:"System"`
	Rendering struct {
		Message string `xml:"Message"`
		Level   string `xml:"Level"`
	} `xml:"RenderingInfo"`
}

// ParseWinEvents lit la sortie de wevtutil (avec /e:Events) ; renvoie les
// lignes et le plus grand numéro d'enregistrement vu.
func ParseWinEvents(data []byte) ([]Entry, uint64) {
	var doc struct {
		Events []winEvent `xml:"Event"`
	}
	if xml.Unmarshal(data, &doc) != nil {
		return nil, 0
	}
	var out []Entry
	var maxID uint64
	for _, ev := range doc.Events {
		sys := ev.System
		maxID = max(maxID, sys.RecordID)
		e := Entry{H: strings.Split(sys.Computer, ".")[0], S: sys.Provider.Name, F: map[string]string{
			"événement": sys.EventID, "journal": sys.Channel,
		}}
		if t, err := time.Parse(time.RFC3339Nano, sys.TimeCreated.SystemTime); err == nil {
			e.T = t.UnixMilli()
		}
		switch sys.Level { // niveaux Windows → syslog
		case 1:
			e.L = Crit
		case 2:
			e.L = Err
		case 3:
			e.L = Warning
		case 5:
			e.L = Debug
		default:
			e.L = Info
		}
		if k, err := strconv.ParseUint(strings.TrimPrefix(sys.Keywords, "0x"), 16, 64); err == nil && k&0x10000000000000 != 0 {
			e.L = Err // échec d'audit (ex. 4625 : ouverture de session refusée)
			e.F["audit"] = "échec"
		}
		msg := strings.TrimSpace(strings.ReplaceAll(ev.Rendering.Message, "\r", ""))
		if msg == "" {
			msg = i18n.T("Événement ") + sys.EventID
		}
		first, rest, _ := strings.Cut(msg, "\n")
		e.M = strings.TrimSpace(first)
		if rest = strings.TrimSpace(rest); rest != "" {
			if len(rest) > 4000 {
				rest = rest[:4000] + "…"
			}
			e.F["détail"] = rest
		}
		out = append(out, e)
	}
	return out, maxID
}
