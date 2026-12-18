package report

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

// Couleurs de Vigix.
var (
	cInk    = [3]int{30, 34, 44}
	cMuted  = [3]int{110, 116, 128}
	cAccent = [3]int{63, 81, 181}
	cLine   = [3]int{225, 228, 234}
	cOK     = [3]int{46, 160, 90}
	cWarn   = [3]int{230, 145, 30}
	cCrit   = [3]int{215, 60, 60}
)

func statusColor(s check.Status) [3]int {
	switch s {
	case check.OK:
		return cOK
	case check.Warning:
		return cWarn
	case check.Critical:
		return cCrit
	}
	return cMuted
}

// PDF met en page le rapport d'un mois. logo : chemin d'une image PNG ou JPEG (facultatif).
func PDF(s Summary, logo string, now time.Time) ([]byte, error) {
	p := fpdf.New("P", "mm", "A4", "")
	p.SetMargins(16, 16, 16)
	p.SetAutoPageBreak(true, 18)
	tr := p.UnicodeTranslatorFromDescriptor("") // cp1252 : accents, « », €
	t := func(v string) string { return tr(latin(v)) }
	color := func(c [3]int) { p.SetTextColor(c[0], c[1], c[2]) }

	p.SetFooterFunc(func() {
		p.SetY(-12)
		p.SetFont("Helvetica", "", 8)
		color(cMuted)
		p.CellFormat(0, 5, t(fmt.Sprintf(i18n.T("Vigix · %s · rapport du %s · page %d"), s.Site, now.Format("02/01/2006"),
			p.PageNo())), "", 0, "C", false, 0, "")
	})
	p.AddPage()

	// En-tête : logo du client, titre, site.
	x := 16.0
	if logo != "" {
		if _, err := os.Stat(logo); err == nil {
			typ := strings.ToUpper(strings.TrimPrefix(filepath.Ext(logo), "."))
			if typ == "JPEG" {
				typ = "JPG"
			}
			p.ImageOptions(logo, 16, 14, 0, 16, false, fpdf.ImageOptions{ImageType: typ, ReadDpi: true}, 0, "")
			if p.Err() {
				p.ClearError() // logo illisible : on s'en passe
			} else {
				x = 16 + 16*imageRatio(p, logo, typ) + 6
			}
		}
	}
	p.SetXY(x, 14)
	p.SetFont("Helvetica", "B", 18)
	color(cInk)
	p.CellFormat(0, 9, t(i18n.T("Rapport mensuel · ")+s.Title), "", 2, "L", false, 0, "")
	p.SetX(x)
	p.SetFont("Helvetica", "", 11)
	color(cMuted)
	sub := s.Site
	if s.Current {
		sub += i18n.T(" · mois en cours, arrêté au ") + now.Format("02/01 à 15 h 04")
	}
	p.CellFormat(0, 6, t(sub), "", 2, "L", false, 0, "")
	p.SetY(36)
	p.SetDrawColor(cLine[0], cLine[1], cLine[2])
	p.Line(16, 36, 194, 36)
	p.Ln(5)

	// Chiffres clés.
	kpi := []struct{ v, l string }{
		{Pct(s.Availability), i18n.T("disponibilité moyenne")},
		{fmt.Sprintf("%d", len(s.Incidents)), "incidents"},
		{s.DownTotal, i18n.T("d'arrêt cumulé")},
		{fmt.Sprintf("%d/%d", s.BackupsOK, len(s.Backups)), i18n.T("sauvegardes à jour")},
		{fmt.Sprintf("%d", len(s.NewDevices)), "nouveaux appareils"},
	}
	w := 178.0 / float64(len(kpi))
	y := p.GetY()
	for i, k := range kpi {
		p.SetXY(16+float64(i)*w, y)
		p.SetFont("Helvetica", "B", 15)
		color(cAccent)
		p.CellFormat(w, 8, t(k.v), "", 2, "C", false, 0, "")
		p.SetX(16 + float64(i)*w)
		p.SetFont("Helvetica", "", 8)
		color(cMuted)
		p.CellFormat(w, 4, t(k.l), "", 0, "C", false, 0, "")
	}
	p.SetY(y + 16)

	section := func(title string) {
		if p.GetY() > 250 {
			p.AddPage()
		}
		p.Ln(3)
		p.SetFont("Helvetica", "B", 12)
		color(cInk)
		p.CellFormat(0, 7, t(title), "", 1, "L", false, 0, "")
		p.SetDrawColor(cAccent[0], cAccent[1], cAccent[2])
		p.Line(16, p.GetY(), 40, p.GetY())
		p.Ln(2)
	}
	empty := func(msg string) {
		p.SetFont("Helvetica", "I", 9)
		color(cMuted)
		p.CellFormat(0, 6, t(msg), "", 1, "L", false, 0, "")
	}
	dot := func(c [3]int) {
		y := p.GetY()
		p.SetFillColor(c[0], c[1], c[2])
		p.Circle(p.GetX()+1.5, y+3, 1.3, "F")
		p.SetX(p.GetX() + 5)
	}
	row := func(cols []float64, vals []string, styles []string, c [3]int, withDot bool) {
		if p.GetY() > 270 {
			p.AddPage()
		}
		p.SetX(16)
		if withDot {
			dot(c)
		}
		for i, v := range vals {
			st := ""
			if i < len(styles) {
				st = styles[i]
			}
			p.SetFont("Helvetica", st, 9)
			color(cInk)
			if i == len(vals)-1 && st == "" {
				color(cMuted)
			}
			wd := cols[i]
			if withDot && i == 0 {
				wd -= 5
			}
			p.CellFormat(wd, 6, t(fit(p, tr, v, wd)), "", 0, "L", false, 0, "")
		}
		p.Ln(6)
	}

	section(i18n.T("Disponibilité"))
	if len(s.Devices) == 0 {
		empty(i18n.T("Aucun appareil suivi ce mois-ci."))
	}
	for i, d := range s.Devices {
		if i == 25 {
			empty(fmt.Sprintf(i18n.T("… et %d autres, tous à 100 %%."), len(s.Devices)-25))
			break
		}
		c := cOK
		switch {
		case d.Percent < 99:
			c = cCrit
		case d.Percent < 99.9:
			c = cWarn
		}
		row([]float64{90, 30, 58}, []string{d.Target, Pct(d.Percent), i18n.T("arrêt : ") + d.Down},
			[]string{"", "B", ""}, c, true)
	}

	section("Incidents")
	if len(s.Incidents) == 0 {
		empty(i18n.T("Aucun incident ce mois-ci."))
	}
	for _, in := range s.Incidents {
		if p.GetY() > 262 {
			p.AddPage()
		}
		p.SetX(16)
		dot(cCrit)
		p.SetFont("Helvetica", "B", 9)
		color(cInk)
		dur := in.Duration
		if in.Ongoing {
			dur += i18n.T(" (en cours)")
		}
		p.CellFormat(0, 6, t(fmt.Sprintf("%s · %s · %s", in.Start.Format("02/01 15 h 04"), in.Target, dur)), "", 1, "L", false, 0, "")
		if in.Text != "" {
			p.SetX(21)
			p.SetFont("Helvetica", "", 8.5)
			color(cMuted)
			p.MultiCell(173, 4.5, t(in.Text), "", "L", false)
			p.Ln(1)
		}
	}

	section(i18n.T("Sauvegardes"))
	if len(s.Backups) == 0 {
		empty(i18n.T("Aucune sauvegarde suivie (Proxmox ou Hyper Backup)."))
	}
	for _, b := range s.Backups {
		days := fmt.Sprintf("%d %s OK", b.OKDays, i18n.Unit("j"))
		if b.BadDays > 0 {
			days += fmt.Sprintf(i18n.T(", %d j en défaut"), b.BadDays)
		}
		row([]float64{70, 38, 70}, []string{b.Target, days, b.Info}, []string{"", "B", ""}, statusColor(b.Status), true)
	}

	section(i18n.T("Nouveaux appareils"))
	if len(s.NewDevices) == 0 {
		empty(i18n.T("Aucun nouvel appareil."))
	}
	for _, d := range s.NewDevices {
		row([]float64{35, 143}, []string{d.First.Format("02/01 15 h 04"), d.Info}, []string{"B", ""}, cAccent, false)
	}

	section(i18n.T("Mises à jour en retard"))
	if len(s.Updates) == 0 {
		empty(i18n.T("Tous les hôtes sont à jour."))
	}
	for _, u := range s.Updates {
		row([]float64{45, 133}, []string{u.Host, u.Message}, []string{"B", ""}, cWarn, true)
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func imageRatio(p *fpdf.Fpdf, path, typ string) float64 {
	info := p.RegisterImageOptions(path, fpdf.ImageOptions{ImageType: typ})
	if info == nil || info.Height() == 0 {
		return 1
	}
	return info.Width() / info.Height()
}

// fit coupe un texte trop long pour sa colonne.
func fit(p *fpdf.Fpdf, tr func(string) string, s string, w float64) string {
	if p.GetStringWidth(tr(latin(s))) <= w-1 {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && p.GetStringWidth(tr(latin(string(r)))+"...") > w-1 {
		r = r[:len(r)-1]
	}
	return strings.TrimSpace(string(r)) + "…"
}

// latin remplace ce que la police de base ne sait pas écrire.
func latin(s string) string {
	repl := strings.NewReplacer("→", "->", "’", "'", " ", " ", " ", " ", "≥", ">=", "≤", "<=")
	s = repl.Replace(s)
	return strings.Map(func(r rune) rune {
		if r < 0x2000 || strings.ContainsRune("–—‘’‚“”„†‡•…‰‹›€™", r) {
			if r >= 0x100 && r < 0x2000 && !strings.ContainsRune("ŒœŠšŸŽžƒˆ˜", r) {
				return -1
			}
			return r
		}
		return -1 // émojis et autres symboles
	}, s)
}

// Pct : « 99,62 % ».
func Pct(v float64) string { return i18n.Decimal(fmt.Sprintf("%.2f", v)) + " %" }
