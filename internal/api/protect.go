package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/protect"
)

// ProtectView : inventaire du réseau pour l'écran Sécurité.
type ProtectView struct {
	Enabled       bool             `json:"enabled"`
	LearningUntil *time.Time       `json:"learning_until,omitempty"`
	Devices       []protect.Device `json:"devices"`
}

func protectRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	mux.Handle("GET /api/protect", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "protect", w, r) {
			return
		}
		v := ProtectView{Devices: []protect.Device{}}
		if p := opt.Protect; p != nil {
			v.Enabled, v.Devices = p.Active(), p.Devices()
			if t := p.Learning(); !t.IsZero() {
				v.LearningUntil = &t
			}
		}
		writeJSON(w, v)
	})))
	mux.Handle("POST /api/protect/approve", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if locked(opt, "protect", w, r) {
			return
		}
		if opt.Protect == nil {
			writeError(w, http.StatusNotFound, errors.New(i18n.T("surveillance du réseau inactive sur cet agent")))
			return
		}
		if opt.ProtectGuard != nil {
			if err := opt.ProtectGuard(); err != nil {
				writeError(w, http.StatusConflict, err)
				return
			}
		}
		var in struct {
			MAC string `json:"mac"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || in.MAC == "" {
			writeError(w, http.StatusBadRequest, errors.New(i18n.T("adresse MAC attendue")))
			return
		}
		if !opt.Protect.Approve(in.MAC) {
			writeError(w, http.StatusNotFound, errors.New(i18n.T("appareil inconnu")))
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})))
}
