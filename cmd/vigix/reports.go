package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xenix13/vigix/internal/alert"
	"github.com/xenix13/vigix/internal/config"
	"github.com/xenix13/vigix/internal/i18n"
	"github.com/xenix13/vigix/internal/report"
)

// reports : rapports mensuels (offre Entreprise). L'agent qui répond pour le site
// (hub, maître de la pile, ou agent seul) envoie le rapport du mois écoulé le 1er.
type reports struct {
	rec     *report.Recorder
	cfg     config.Reports
	email   config.Email
	site    string
	allowed func() bool // l'offre inclut les rapports
	lead    atomic.Bool // cet agent répond pour le site

	mu      sync.Mutex
	checked time.Time
}

func (r *reports) Months() []report.Month { return r.rec.List() }

func (r *reports) Summary(month string) (*report.Summary, error) {
	l, err := r.rec.Get(month)
	if err != nil || l == nil {
		return nil, err
	}
	s := report.Summarize(l, time.Now())
	return &s, nil
}

func (r *reports) CanEmail() bool { return r.email.Host != "" && len(r.to()) > 0 }

func (r *reports) to() []string {
	if len(r.cfg.To) > 0 {
		return r.cfg.To
	}
	return r.email.To
}

// Send construit le PDF du mois et l'envoie par e-mail.
func (r *reports) Send(ctx context.Context, month string) error {
	if !r.CanEmail() {
		return errors.New(i18n.T("aucun serveur e-mail configuré (section email de la configuration)"))
	}
	s, err := r.Summary(month)
	if err != nil {
		return err
	}
	if s == nil {
		return fmt.Errorf(i18n.T("aucun relevé pour %s"), month)
	}
	now := time.Now()
	pdf, err := report.PDF(*s, r.cfg.Logo, now)
	if err != nil {
		return fmt.Errorf(i18n.T("PDF impossible : %w"), err)
	}
	cfg := r.email
	cfg.To = r.to()
	subject := i18n.T("Rapport mensuel · ") + s.Title
	if r.site != "" {
		subject = "[" + r.site + "] " + subject
	}
	if s.Current {
		subject += i18n.T(" (en cours)")
	}
	if err := (&alert.Email{Cfg: cfg}).SendFile(ctx, subject, body(*s), "vigix-rapport-"+month+".pdf", "application/pdf", pdf); err != nil {
		return err
	}
	if !s.Current {
		return r.rec.MarkSent(month, now)
	}
	return nil
}

func body(s report.Summary) string {
	var b strings.Builder
	fmt.Fprintf(&b, i18n.T("Bonjour,\n\nVoici le rapport de supervision de %s pour %s.\n\n"), s.Site, strings.ToLower(s.Title))
	fmt.Fprintf(&b, i18n.T("· Disponibilité moyenne : %s\n"), report.Pct(s.Availability))
	fmt.Fprintf(&b, i18n.T("· Incidents : %d (arrêt cumulé : %s)\n"), len(s.Incidents), s.DownTotal)
	if len(s.Backups) > 0 {
		fmt.Fprintf(&b, i18n.T("· Sauvegardes à jour : %d sur %d\n"), s.BackupsOK, len(s.Backups))
	}
	fmt.Fprintf(&b, i18n.T("· Nouveaux appareils : %d\n"), len(s.NewDevices))
	if len(s.Updates) > 0 {
		fmt.Fprintf(&b, i18n.T("· Hôtes avec des mises à jour en retard : %d\n"), len(s.Updates))
	}
	b.WriteString(i18n.T("\nLe détail est dans le PDF joint, et dans l'appli Vigix.\n"))
	return b.String()
}

// due envoie, une fois par heure au plus, le rapport du mois écoulé s'il ne l'a pas été
// (fin de mois pendant un arrêt, relève de la pile, offre prise en cours de route).
func (r *reports) due(ctx context.Context) {
	if r.cfg.Disabled || !r.lead.Load() || !r.allowed() || !r.CanEmail() {
		return
	}
	r.mu.Lock()
	if time.Since(r.checked) < time.Hour {
		r.mu.Unlock()
		return
	}
	r.checked = time.Now()
	r.mu.Unlock()
	prev := time.Now().AddDate(0, 0, -time.Now().Day()).Format("2006-01") // dernier jour du mois précédent
	l, err := r.rec.Get(prev)
	if err != nil || l == nil || l.Sent != nil {
		return
	}
	go func() {
		if err := r.Send(ctx, prev); err != nil {
			log.Printf(i18n.T("rapport mensuel de %s non envoyé : %v"), prev, err)
		} else {
			log.Printf(i18n.T("rapport mensuel de %s envoyé"), prev)
		}
	}()
}
