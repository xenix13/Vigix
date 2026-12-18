package center

import (
	"html/template"
	"net/http"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// Première interface de Center : la liste des sites, du pire état au meilleur. Tout texte
// venu d'un hub passe par html/template, qui l'échappe : il s'affiche, il ne s'exécute pas.
// L'interface complète (l'appli compilée pour le web) viendra à l'étape suivante.
var page = template.Must(template.New("center").Funcs(template.FuncMap{
	"T": i18n.T,
	"ago": func(t time.Time) string {
		if t.IsZero() {
			return "—"
		}
		d := time.Since(t).Round(time.Second)
		if d < time.Minute {
			return i18n.Sprintf("il y a %d s", int(d.Seconds()))
		}
		return i18n.Sprintf("il y a %d min", int(d.Minutes()))
	},
	"lang": i18n.Lang,
}).Parse(`<!doctype html>
<html lang="{{lang}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<meta http-equiv="refresh" content="30"><title>Vigix Center</title>
<style>
:root{color-scheme:dark;--bg:#0f0e14;--panel:#17161f;--line:#2a2833;--text:#eceaf3;--dim:#9b98a8;--ok:#3ecf8e;--warn:#f5b941;--crit:#ff5c6c;--acc:#8b7cf6}
*{box-sizing:border-box}body{margin:0;font:14px/1.45 system-ui,-apple-system,"Segoe UI",sans-serif;background:var(--bg);color:var(--text)}
header{display:flex;align-items:center;gap:16px;padding:18px 28px;border-bottom:1px solid var(--line)}
header h1{font-size:18px;margin:0}header .acc{color:var(--dim);margin-left:auto}
main{max-width:1180px;margin:0 auto;padding:24px 28px}
.sum{display:flex;gap:12px;margin-bottom:20px}.sum div{background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:12px 16px;min-width:130px}
.sum b{display:block;font-size:22px}
.site{background:var(--panel);border:1px solid var(--line);border-radius:12px;padding:14px 18px;margin-bottom:10px;border-left:4px solid var(--dim)}
.site.ok{border-left-color:var(--ok)}.site.warning{border-left-color:var(--warn)}.site.critical,.site.error{border-left-color:var(--crit)}
.row{display:flex;gap:14px;align-items:baseline;flex-wrap:wrap}.name{font-weight:600;font-size:15px}.dim{color:var(--dim)}
.pill{border-radius:999px;padding:1px 9px;font-size:12px;border:1px solid var(--line)}.pill.c{color:var(--crit)}.pill.w{color:var(--warn)}.pill.o{color:var(--ok)}
ul{margin:8px 0 0;padding-left:18px}li{margin:2px 0}.err{color:var(--crit);margin-top:6px}
.empty{color:var(--dim);padding:40px 0;text-align:center}
</style></head><body>
<header><h1>Vigix Center</h1><span class="dim">{{T "Sites du compte, du pire état au meilleur"}}</span>
<span class="acc">{{with .Account}}{{.Email}}{{else}}{{T "aucun compte relié : vigix center login"}}{{end}}</span></header>
<main>
<div class="sum"><div><b>{{.Total}}</b>{{T "sites"}}</div><div><b style="color:var(--crit)">{{.Down}}</b>{{T "en panne ou injoignables"}}</div><div><b style="color:var(--warn)">{{.Warn}}</b>{{T "à surveiller"}}</div></div>
{{range .Sites}}<div class="site {{.State}}">
<div class="row"><span class="name">{{.Name}}</span>{{if .Host}}<span class="dim">{{T "hub"}} {{.Host}}</span>{{end}}
{{if .Crit}}<span class="pill c">{{.Crit}} {{T "critique(s)"}}</span>{{end}}{{if .Warn}}<span class="pill w">{{.Warn}} {{T "attention"}}</span>{{end}}
{{if not .Error}}<span class="pill o">{{.OK}} OK</span><span class="dim">{{ago .Seen}}</span>{{end}}</div>
{{if .Error}}<div class="err">{{.Error}}</div>{{end}}
{{if .Problems}}<ul>{{range .Problems}}<li><span class="{{if eq .Status "critical"}}pill c{{else}}pill w{{end}}">{{.Target}}</span> {{.Message}}</li>{{end}}</ul>{{end}}
</div>{{else}}<div class="empty">{{T "Aucun site pour l'instant. Les sites appairés depuis l'appli, sur le même compte, apparaissent ici tout seuls."}}</div>{{end}}
</main></body></html>`))

// Handler : interface et état de Center.
func (c *Center) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		sites := c.Views()
		data := struct {
			Account           *Account
			Sites             []SiteView
			Total, Down, Warn int
		}{Account: c.Account(), Sites: sites, Total: len(sites)}
		for _, s := range sites {
			switch s.State {
			case "critical", "error":
				data.Down++
			case "warning":
				data.Warn++
			}
		}
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		page.Execute(w, data)
	})
	return mux
}
