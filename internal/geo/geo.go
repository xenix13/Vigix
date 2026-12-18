// Package geo situe les adresses publiques (globe des flux) avec les bases
// libres DB-IP Lite (villes et opérateurs, licence CC BY 4.0), téléchargées
// une fois par mois par l'agent : aucune adresse n'est envoyée à un service extérieur.
package geo

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/oschwald/maxminddb-golang/v2"
	"github.com/pion/stun/v4"

	"github.com/xenix13/vigix/internal/i18n"
)

// Attribution exigée par la licence des bases.
const Attribution = "IP Geolocation by DB-IP (db-ip.com)"

// BaseURL des téléchargements (modifiable pour les tests).
var BaseURL = "https://download.db-ip.com/free"

// Place : où se trouve une adresse, et à qui elle appartient.
type Place struct {
	Lat     float64 `json:"lat"`
	Lon     float64 `json:"lon"`
	City    string  `json:"city,omitempty"`
	CC      string  `json:"cc,omitempty"`
	Country string  `json:"country,omitempty"`
	Org     string  `json:"org,omitempty"`
	ASN     uint    `json:"asn,omitempty"`
}

// DB : bases ouvertes, téléchargées à la demande.
type DB struct {
	dir string

	mu      sync.Mutex
	city    *maxminddb.Reader
	asn     *maxminddb.Reader
	state   string // off | downloading | ready | error
	note    string
	started bool
	home    *Place
	homeAt  time.Time
	fixed   map[netip.Addr]Place // tests et démonstration
}

// NewFixed : base figée (tests).
func NewFixed(places map[string]Place, home *Place) *DB {
	d := &DB{state: "ready", started: true, home: home, homeAt: time.Now().Add(100 * 365 * 24 * time.Hour), fixed: map[netip.Addr]Place{}}
	for ip, p := range places {
		d.fixed[netip.MustParseAddr(ip)] = p
	}
	return d
}

func New(dir string) *DB { return &DB{dir: dir, state: "off"} }

// State : état des bases (pour l'appli) et explication éventuelle.
func (d *DB) State() (string, string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state, d.note
}

// Ensure ouvre les bases, et lance leur téléchargement si besoin (en arrière-plan).
func (d *DB) Ensure() {
	d.mu.Lock()
	if d.started {
		d.mu.Unlock()
		return
	}
	d.started = true
	d.state = "downloading"
	d.mu.Unlock()
	go d.loop()
}

func (d *DB) loop() {
	for {
		err := d.refresh(context.Background())
		d.mu.Lock()
		if err != nil && d.city == nil {
			d.state, d.note = "error", err.Error()
		} else {
			d.state, d.note = "ready", ""
		}
		d.mu.Unlock()
		wait := 24 * time.Hour
		if err != nil {
			wait = time.Hour
		}
		time.Sleep(wait)
	}
}

// refresh télécharge les bases du mois si celles sur disque ont plus de 35 jours.
func (d *DB) refresh(ctx context.Context) error {
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return err
	}
	var firstErr error
	for _, kind := range []string{"city", "asn"} {
		path := filepath.Join(d.dir, "dbip-"+kind+"-lite.mmdb")
		fi, err := os.Stat(path)
		if err != nil || time.Since(fi.ModTime()) > 35*24*time.Hour {
			if err := download(ctx, kind, path); err != nil && firstErr == nil {
				firstErr = fmt.Errorf(i18n.T("téléchargement de la base %s impossible : %w"), kind, err)
			}
		}
		if r, err := maxminddb.Open(path); err == nil {
			d.mu.Lock()
			if kind == "city" {
				if d.city != nil {
					_ = d.city.Close()
				}
				d.city = r
			} else {
				if d.asn != nil {
					_ = d.asn.Close()
				}
				d.asn = r
			}
			d.mu.Unlock()
		}
	}
	return firstErr
}

var client = &http.Client{Timeout: 10 * time.Minute}

// download récupère la base du mois (ou du mois précédent, pas encore publiée en début de mois).
func download(ctx context.Context, kind, path string) error {
	now := time.Now().UTC()
	var last error
	for _, m := range []time.Time{now, now.AddDate(0, -1, 0)} {
		url := fmt.Sprintf("%s/dbip-%s-lite-%s.mmdb.gz", BaseURL, kind, m.Format("2006-01"))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		resp, err := client.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			last = fmt.Errorf("HTTP %d", resp.StatusCode)
			continue
		}
		err = save(resp.Body, path)
		resp.Body.Close()
		if err == nil {
			return nil
		}
		last = err
	}
	return last
}

func save(body io.Reader, path string) error {
	zr, err := gzip.NewReader(body)
	if err != nil {
		return err
	}
	tmp := path + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(zr, 1<<30)); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := maxminddb.Open(tmp); err != nil { // fichier abîmé : on garde l'ancien
		os.Remove(tmp)
		return errors.New(i18n.T("base téléchargée illisible"))
	}
	return os.Rename(tmp, path)
}

type cityRecord struct {
	City struct {
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"city"`
	Country struct {
		ISO   string            `maxminddb:"iso_code"`
		Names map[string]string `maxminddb:"names"`
	} `maxminddb:"country"`
	Location struct {
		Lat float64 `maxminddb:"latitude"`
		Lon float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
}

type asnRecord struct {
	Number uint   `maxminddb:"autonomous_system_number"`
	Org    string `maxminddb:"autonomous_system_organization"`
}

func fr(names map[string]string) string {
	if n := names["fr"]; n != "" {
		return n
	}
	return names["en"]
}

// Lookup situe une adresse ; faux si les bases ne sont pas prêtes ou l'adresse inconnue.
func (d *DB) Lookup(ip netip.Addr) (Place, bool) {
	d.mu.Lock()
	city, asn := d.city, d.asn
	d.mu.Unlock()
	if d.fixed != nil {
		p, ok := d.fixed[ip.Unmap()]
		return p, ok
	}
	if city == nil {
		return Place{}, false
	}
	var c cityRecord
	if err := city.Lookup(ip).Decode(&c); err != nil || (c.Location.Lat == 0 && c.Location.Lon == 0) {
		return Place{}, false
	}
	p := Place{Lat: c.Location.Lat, Lon: c.Location.Lon, City: fr(c.City.Names), CC: c.Country.ISO, Country: fr(c.Country.Names)}
	if asn != nil {
		var a asnRecord
		if asn.Lookup(ip).Decode(&a) == nil {
			p.Org, p.ASN = a.Org, a.Number
		}
	}
	return p, true
}

// STUN : serveur utilisé pour connaître l'adresse publique du site.
var STUN = "stun.l.google.com:19302"

// Home situe le site lui-même, d'après son adresse publique (demandée une fois par heure).
func (d *DB) Home() (Place, bool) {
	d.mu.Lock()
	if d.home != nil && time.Since(d.homeAt) < time.Hour {
		p := *d.home
		d.mu.Unlock()
		return p, true
	}
	d.mu.Unlock()
	ip, err := PublicIP(STUN)
	if err != nil {
		return Place{}, false
	}
	p, ok := d.Lookup(ip)
	if !ok {
		return Place{}, false
	}
	d.mu.Lock()
	d.home, d.homeAt = &p, time.Now()
	d.mu.Unlock()
	return p, true
}

// PublicIP demande à un serveur STUN l'adresse publique vue d'Internet.
func PublicIP(server string) (netip.Addr, error) {
	conn, err := net.DialTimeout("udp4", server, 3*time.Second)
	if err != nil {
		return netip.Addr{}, err
	}
	c, err := stun.NewClient(conn)
	if err != nil {
		conn.Close()
		return netip.Addr{}, err
	}
	defer c.Close()
	var ip netip.Addr
	var serr error
	msg := stun.MustBuild(stun.TransactionID, stun.BindingRequest)
	done := make(chan struct{})
	go func() {
		defer close(done)
		serr = c.Do(msg, func(ev stun.Event) {
			if ev.Error != nil {
				serr = ev.Error
				return
			}
			var x stun.XORMappedAddress
			if err := x.GetFrom(ev.Message); err != nil {
				serr = err
				return
			}
			ip, _ = netip.AddrFromSlice(x.IP)
			ip = ip.Unmap()
		})
	}()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		return netip.Addr{}, errors.New(i18n.T("pas de réponse STUN"))
	}
	if serr != nil {
		return netip.Addr{}, serr
	}
	return ip, nil
}
