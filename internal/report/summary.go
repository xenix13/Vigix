package report

import (
	"fmt"
	"sort"
	"time"
	"unicode"

	"github.com/xenix13/vigix/internal/check"
	"github.com/xenix13/vigix/internal/i18n"
)

var monthNames = []string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août",
	"septembre", "octobre", "novembre", "décembre"}

// AvailRow : disponibilité d'un appareil sur le mois.
type AvailRow struct {
	Target  string  `json:"target"`
	Kind    string  `json:"kind"`
	Percent float64 `json:"percent"`
	Down    string  `json:"down"` // temps d'arrêt lisible
}

// IncidentRow : un incident du mois.
type IncidentRow struct {
	Target   string    `json:"target"`
	Start    time.Time `json:"start"`
	Duration string    `json:"duration"`
	Ongoing  bool      `json:"ongoing"`
	Text     string    `json:"text"`
}

// BackupRow : une sauvegarde sur le mois.
type BackupRow struct {
	Target  string       `json:"target"`
	Status  check.Status `json:"status"` // état du dernier jour relevé
	OKDays  int          `json:"ok_days"`
	BadDays int          `json:"bad_days"`
	Info    string       `json:"info"`
}

// UpdateRow : hôte avec des mises à jour en retard.
type UpdateRow struct {
	Host    string `json:"host"`
	Message string `json:"message"`
}

// Summary : le rapport d'un mois, prêt à afficher.
type Summary struct {
	Month        string        `json:"month"`
	Title        string        `json:"title"` // « Décembre 2026 »
	Site         string        `json:"site"`
	Current      bool          `json:"current"` // mois en cours (rapport partiel)
	Sent         *time.Time    `json:"sent,omitempty"`
	Availability float64       `json:"availability"` // moyenne des appareils suivis
	DownTotal    string        `json:"down_total"`
	Devices      []AvailRow    `json:"devices"`
	Incidents    []IncidentRow `json:"incidents"`
	Backups      []BackupRow   `json:"backups"`
	BackupsOK    int           `json:"backups_ok"`
	NewDevices   []Device      `json:"new_devices"`
	Updates      []UpdateRow   `json:"updates"`
}

// Title : « Décembre 2026 ».
func Title(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return month
	}
	n := []rune(monthNames[t.Month()-1])
	if i18n.Lang() == "en" {
		n = []rune(t.Month().String())
	}
	return string(unicode.ToUpper(n[0])) + string(n[1:]) + fmt.Sprintf(" %d", t.Year())
}

// Summarize prépare l'affichage d'un registre.
func Summarize(l *Ledger, now time.Time) Summary {
	s := Summary{Month: l.Month, Title: Title(l.Month), Site: l.Site, Current: now.Format("2006-01") == l.Month,
		Sent: l.Sent, Availability: 100, Devices: []AvailRow{}, Incidents: []IncidentRow{}, Backups: []BackupRow{},
		NewDevices: l.Devices, Updates: []UpdateRow{}}
	if s.NewDevices == nil {
		s.NewDevices = []Device{}
	}

	var sum, down float64
	for t, a := range l.Avail {
		if a.Up+a.Down == 0 {
			continue
		}
		s.Devices = append(s.Devices, AvailRow{Target: t, Kind: a.Kind, Percent: round2(a.Percent()),
			Down: human(time.Duration(a.Down) * time.Second)})
		sum += a.Percent()
		down += a.Down
	}
	if n := len(s.Devices); n > 0 {
		s.Availability = round2(sum / float64(n))
	}
	s.DownTotal = human(time.Duration(down) * time.Second)
	sort.Slice(s.Devices, func(i, j int) bool {
		if s.Devices[i].Percent != s.Devices[j].Percent {
			return s.Devices[i].Percent < s.Devices[j].Percent
		}
		return s.Devices[i].Target < s.Devices[j].Target
	})

	for _, in := range l.Incidents {
		d := in.Duration(now)
		if in.End != nil && d < time.Minute {
			continue // simple accroc
		}
		s.Incidents = append(s.Incidents, IncidentRow{Target: in.Target, Start: in.Start, Duration: human(d),
			Ongoing: in.End == nil, Text: in.Text})
	}
	sort.Slice(s.Incidents, func(i, j int) bool { return s.Incidents[i].Start.Before(s.Incidents[j].Start) })

	for t, days := range l.Backups {
		row := BackupRow{Target: t, Info: l.BackupInfo[t], Status: check.Unknown}
		var lastDay string
		for d, st := range days {
			if st == check.OK {
				row.OKDays++
			} else {
				row.BadDays++
			}
			if d > lastDay {
				lastDay, row.Status = d, st
			}
		}
		if row.Status == check.OK {
			s.BackupsOK++
		}
		s.Backups = append(s.Backups, row)
	}
	sort.Slice(s.Backups, func(i, j int) bool {
		if rank(s.Backups[i].Status) != rank(s.Backups[j].Status) {
			return rank(s.Backups[i].Status) > rank(s.Backups[j].Status)
		}
		return s.Backups[i].Target < s.Backups[j].Target
	})

	for h, m := range l.Updates {
		s.Updates = append(s.Updates, UpdateRow{Host: h, Message: m})
	}
	sort.Slice(s.Updates, func(i, j int) bool { return s.Updates[i].Host < s.Updates[j].Host })
	return s
}

func round2(v float64) float64 { return float64(int64(v*100+0.5)) / 100 }

// human : « 2 h 14 », « 35 min », « 3 j 4 h ».
func human(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "0 min"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h %02d", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%d %s %d h", int(d.Hours())/24, i18n.Unit("j"), int(d.Hours())%24)
}
