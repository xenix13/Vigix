package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

func TestLanguageRoutes(t *testing.T) {
	defer i18n.Set("fr")
	path := filepath.Join(t.TempDir(), "vigix.yaml")
	os.WriteFile(path, []byte("site: Maison\ninterval: 30s\n"), 0o600)
	opt := Options{SaveLanguage: func(l string) error { return config.SetLanguage(path, l) }}
	mux := http.NewServeMux()
	languageRoutes(mux, func(h http.Handler) http.Handler { return h }, opt)
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/language", strings.NewReader(body)))
		return w
	}
	if w := call("GET", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"language":"fr"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := call("PUT", `{"language":"en"}`); w.Code != 200 || i18n.Lang() != "en" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b, _ := os.ReadFile(path)
	if string(b) != "site: Maison\nlanguage: en\ninterval: 30s\n" {
		t.Fatalf("config :\n%s", b)
	}
	// La langue du fichier vaut au prochain démarrage.
	i18n.Set("fr")
	if _, err := config.Load(path); err != nil || i18n.Lang() != "en" {
		t.Fatalf("%v %s", err, i18n.Lang())
	}
	if w := call("PUT", `{"language":""}`); w.Code != 400 {
		t.Fatalf("langue vide refusée attendu : %d", w.Code)
	}
	if w := call("PUT", `{"language":"fr"}`); w.Code != 200 || i18n.Lang() != "fr" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
