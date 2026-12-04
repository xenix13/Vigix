package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/logs"
)

func TestForwardRoutes(t *testing.T) {
	fw := logs.NewForwarder("Maison", "pve")
	var saved *config.LogForward
	opt := Options{LogForward: fw, SaveLogForward: func(f *config.LogForward) error { saved = f; return nil }}
	mux := http.NewServeMux()
	forwardRoutes(mux, func(h http.Handler) http.Handler { return h }, opt)
	call := func(method, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/logs/forward", strings.NewReader(body)))
		return w
	}
	if w := call("PUT", `{"host":"graylog.lan","protocol":"tcp","min_level":"avertissement"}`); w.Code != 200 ||
		saved == nil || saved.Port != 12201 || !strings.Contains(w.Body.String(), `"host":"graylog.lan"`) {
		t.Fatalf("%d %s %+v", w.Code, w.Body, saved)
	}
	if w := call("PUT", `{"host":"graylog.lan","protocol":"http"}`); w.Code != 400 {
		t.Fatalf("protocole refusé attendu : %d", w.Code)
	}
	if w := call("PUT", `{"disabled":true}`); w.Code != 200 || saved != nil || fw.Status().Config != nil {
		t.Fatalf("arrêt : %d %+v", w.Code, saved)
	}
	if w := call("GET", ""); w.Code != 200 || strings.Contains(w.Body.String(), "graylog") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
