package geo

import (
	"bytes"
	"compress/gzip"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

func mmdb(t *testing.T, kind string, rec mmdbtype.Map) []byte {
	t.Helper()
	w, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "DBIP-" + kind + "-Lite", RecordSize: 24, IncludeReservedNetworks: true})
	if err != nil {
		t.Fatal(err)
	}
	_, n, _ := net.ParseCIDR("45.57.0.0/16")
	if err := w.Insert(n, rec); err != nil {
		t.Fatal(err)
	}
	var raw, gz bytes.Buffer
	if _, err := w.WriteTo(&raw); err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(&gz)
	z.Write(raw.Bytes())
	z.Close()
	return gz.Bytes()
}

func TestTelechargementEtRecherche(t *testing.T) {
	city := mmdb(t, "City", mmdbtype.Map{
		"city":     mmdbtype.Map{"names": mmdbtype.Map{"en": mmdbtype.String("Amsterdam"), "fr": mmdbtype.String("Amsterdam")}},
		"country":  mmdbtype.Map{"iso_code": mmdbtype.String("NL"), "names": mmdbtype.Map{"en": mmdbtype.String("Netherlands"), "fr": mmdbtype.String("Pays-Bas")}},
		"location": mmdbtype.Map{"latitude": mmdbtype.Float64(52.37), "longitude": mmdbtype.Float64(4.9)},
	})
	asn := mmdb(t, "ASN", mmdbtype.Map{
		"autonomous_system_number":       mmdbtype.Uint32(2906),
		"autonomous_system_organization": mmdbtype.String("Netflix Streaming Services Inc."),
	})
	month := time.Now().UTC().AddDate(0, -1, 0).Format("2006-01") // base du mois pas encore publiée
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "dbip-city-lite-"+month+".mmdb.gz"):
			w.Write(city)
		case strings.HasSuffix(r.URL.Path, "dbip-asn-lite-"+month+".mmdb.gz"):
			w.Write(asn)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	old := BaseURL
	BaseURL = srv.URL
	defer func() { BaseURL = old }()

	d := New(t.TempDir())
	if _, ok := d.Lookup(netip.MustParseAddr("45.57.1.2")); ok {
		t.Fatal("réponse sans base")
	}
	d.Ensure()
	for i := 0; i < 100; i++ {
		if st, _ := d.State(); st == "ready" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	p, ok := d.Lookup(netip.MustParseAddr("45.57.1.2"))
	if !ok || p.City != "Amsterdam" || p.Country != "Pays-Bas" || p.CC != "NL" || p.ASN != 2906 || !strings.HasPrefix(p.Org, "Netflix") || p.Lat != 52.37 {
		t.Fatalf("%+v %v", p, ok)
	}
	if _, ok := d.Lookup(netip.MustParseAddr("8.8.8.8")); ok {
		t.Fatal("adresse hors base trouvée")
	}
}

func TestBaseAbimee(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var gz bytes.Buffer
		z := gzip.NewWriter(&gz)
		z.Write([]byte("pas une base"))
		z.Close()
		w.Write(gz.Bytes())
	}))
	defer srv.Close()
	old := BaseURL
	BaseURL = srv.URL
	defer func() { BaseURL = old }()
	dir := t.TempDir()
	if err := New(dir).refresh(t.Context()); err == nil {
		t.Fatal("base abîmée acceptée")
	}
	if fs, _ := os.ReadDir(dir); len(fs) != 0 {
		t.Fatalf("fichiers laissés : %v", fs)
	}
}

// VIGIX_STUN_LIVE=1 : adresse publique réelle.
func TestAdressePublique(t *testing.T) {
	if os.Getenv("VIGIX_STUN_LIVE") == "" {
		t.Skip("VIGIX_STUN_LIVE non défini")
	}
	ip, err := PublicIP(STUN)
	if err != nil || !ip.IsValid() {
		t.Fatalf("%v %v", ip, err)
	}
	t.Logf("adresse publique : %v", ip)
}
