package federation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// Joiner gère l'adhésion d'un agent à son hub.
//
// Le premier hub qui accepte la demande est mémorisé (joined-hub.json) avec
// l'empreinte de son certificat : un autre « hub » apparu ensuite sur le
// réseau est ignoré. Pour changer de hub, supprimer ce fichier.
type Joiner struct {
	Self    JoinRequest // ID, Host, Site, Fingerprint, Token (URL calculée par hub)
	Port    int         // port de l'API de cet agent
	Managed func() bool // vrai si le hub interroge déjà cet agent

	path    string
	mu      sync.Mutex
	pinned  pinnedHub
	last    time.Time
	ignored map[string]bool
}

type pinnedHub struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	Fingerprint string `json:"fingerprint"`
}

// Every est l'intervalle minimal entre deux demandes d'adhésion.
var Every = 5 * time.Minute

func NewJoiner(dir string, self JoinRequest, port int, managed func() bool) *Joiner {
	j := &Joiner{Self: self, Port: port, Managed: managed, path: filepath.Join(dir, "joined-hub.json"), ignored: map[string]bool{}}
	if b, err := os.ReadFile(j.path); err == nil {
		json.Unmarshal(b, &j.pinned)
	}
	return j
}

// Consider traite l'annonce d'un hub reçue sur le réseau.
func (j *Joiner) Consider(ctx context.Context, a Announce, ip net.IP) {
	if !a.Hub {
		return
	}
	url := "https://" + net.JoinHostPort(ip.String(), strconv.Itoa(a.Port))
	j.try(ctx, a.ID, url, a.Fingerprint)
}

// TryAddr rejoint un hub dont l'adresse est configurée (autre VLAN, pas d'annonce).
func (j *Joiner) TryAddr(ctx context.Context, addr string) {
	if !strings.Contains(addr, ":") {
		addr += ":9100"
	}
	url := "https://" + addr
	fp, err := ProbeFingerprint(addr)
	if err != nil {
		log.Printf(i18n.T("fédération : hub %s injoignable : %v"), addr, err)
		return
	}
	id := j.hubID(url, fp)
	if id == "" {
		return
	}
	j.try(ctx, id, url, fp)
}

func (j *Joiner) try(ctx context.Context, hubID, url, fp string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.pinned.ID != "" && (j.pinned.ID != hubID || j.pinned.Fingerprint != fp) {
		if !j.ignored[hubID+fp] {
			j.ignored[hubID+fp] = true
			log.Printf(i18n.T("fédération : hub %s ignoré, cet agent appartient déjà au hub %s"), url, j.pinned.URL)
		}
		return
	}
	if (j.Managed != nil && j.Managed()) || time.Since(j.last) < Every {
		return
	}
	j.last = time.Now()

	req := j.Self
	req.URL = "https://" + net.JoinHostPort(localIPToward(url), strconv.Itoa(j.Port))
	body, _ := json.Marshal(req)
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, url+"/api/join", bytes.NewReader(body))
	if err != nil {
		return
	}
	hreq.Header.Set("Content-Type", "application/json")
	resp, err := PinnedClient(fp, 10*time.Second).Do(hreq)
	if err != nil {
		log.Printf(i18n.T("fédération : demande d'adhésion à %s impossible : %v"), url, err)
		return
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted {
		log.Printf(i18n.T("fédération : le hub %s a refusé la demande (HTTP %d)"), url, resp.StatusCode)
		return
	}
	if j.pinned.ID == "" {
		j.pinned = pinnedHub{ID: hubID, URL: url, Fingerprint: fp}
		b, _ := json.MarshalIndent(j.pinned, "", "  ")
		os.WriteFile(j.path, b, 0o600)
	}
	log.Printf(i18n.T("fédération : demande envoyée au hub %s — à valider sur le hub : vigix hub accept %s"), url, j.Self.ID)
}

// hubID lit l'identifiant d'un hub sur /api/health.
func (j *Joiner) hubID(url, fp string) string {
	resp, err := PinnedClient(fp, 10*time.Second).Get(url + "/api/health")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var h struct {
		ID  string `json:"id"`
		Hub bool   `json:"hub"`
	}
	if json.NewDecoder(resp.Body).Decode(&h) != nil || !h.Hub || h.ID == "" {
		log.Printf(i18n.T("fédération : %s n'est pas un hub Vigix"), url)
		return ""
	}
	return h.ID
}

// ProbeFingerprint se connecte en TLS et renvoie l'empreinte du certificat présenté.
func ProbeFingerprint(addr string) (string, error) {
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		return "", err
	}
	defer conn.Close()
	certs := conn.ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return "", errors.New(i18n.T("aucun certificat"))
	}
	sum := sha256.Sum256(certs[0].Raw)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	var parts []string
	for i := 0; i < len(h); i += 2 {
		parts = append(parts, h[i:i+2])
	}
	return strings.Join(parts, ":"), nil
}

// localIPToward renvoie l'adresse IP locale utilisée pour joindre url.
func localIPToward(url string) string {
	host := strings.TrimPrefix(url, "https://")
	conn, err := net.Dial("udp4", host) // aucun paquet envoyé : choix de la route seulement
	if err != nil {
		return "127.0.0.1"
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

// String résume un agent pour l'affichage.
func (m Member) String() string {
	state := i18n.T("en attente")
	if m.Accepted {
		state = i18n.T("validé")
	}
	return fmt.Sprintf("%-18s %-20s %-10s %s", m.ID, m.Host, state, m.URL)
}
