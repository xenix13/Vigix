package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/xenix13/vigix/internal/checks/snmp"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
)

// SNMP : équipements interrogés et réglage depuis l'appli.
type SNMP interface {
	Devices(target string) []snmp.Device
	Uplinks() map[string]snmp.Link
	Set(target string, s *config.SNMP) error // nil : désactive
}

// GET /api/snmp?target=Switch → {"devices":[{…,"ports":[…]}]}  (jamais les identifiants)
// PUT /api/snmp {"target":"Switch","version":"2c","community":"public"} ; {"target":…,"disable":true}
func snmpRoutes(mux *http.ServeMux, auth func(http.Handler) http.Handler, opt Options) {
	if opt.SNMP == nil {
		return
	}
	mux.Handle("GET /api/snmp", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"devices": opt.SNMP.Devices(r.URL.Query().Get("target"))})
	})))
	mux.Handle("PUT /api/snmp", auth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Target    string `json:"target"`
			Disable   bool   `json:"disable"`
			Version   string `json:"version"`
			Community string `json:"community"`
			User      string `json:"user"`
			AuthProto string `json:"auth_proto"`
			AuthPass  string `json:"auth_pass"`
			PrivProto string `json:"priv_proto"`
			PrivPass  string `json:"priv_pass"`
			Port      int    `json:"port"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil || req.Target == "" {
			http.Error(w, i18n.T(`{"error":"requête illisible"}`), http.StatusBadRequest)
			return
		}
		var s *config.SNMP
		if !req.Disable {
			s = &config.SNMP{Version: req.Version, Community: req.Community, User: req.User, AuthProto: req.AuthProto,
				AuthPass: req.AuthPass, PrivProto: req.PrivProto, PrivPass: req.PrivPass, Port: req.Port}
			if s.Version != "3" {
				s.Version = "2c"
				s.User, s.AuthProto, s.AuthPass, s.PrivProto, s.PrivPass = "", "", "", "", ""
			} else if strings.TrimSpace(s.User) == "" {
				writeError(w, http.StatusBadRequest, errString("SNMPv3 : nom d'utilisateur requis"))
				return
			}
			if s.Version == "2c" {
				s.Community = strings.TrimSpace(s.Community)
				if s.Community == "" {
					s.Community = "public"
				}
			}
		}
		if err := opt.SNMP.Set(req.Target, s); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, map[string]any{"target": req.Target, "enabled": s != nil})
	})))
}

type errString string

func (e errString) Error() string { return string(e) }
