// Package i18n traduit les textes de l'agent : messages des éléments, alertes, rapports,
// journal et commandes. Le français est la langue source : les textes sont écrits en français
// dans le code et traduits à l'affichage par T. Les identifiants (noms des cibles, modules,
// catégories de journaux, rôles des appareils) restent en français : l'appli les traduit.
package i18n

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// Langues proposées.
var Languages = []string{"fr", "en"}

var current atomic.Value

func init() { current.Store("fr") }

// Normalize ramène une langue à une langue proposée ("" et inconnue → français).
func Normalize(lang string) string {
	l := strings.ToLower(strings.TrimSpace(lang))
	if i := strings.IndexAny(l, "-_."); i > 0 {
		l = l[:i]
	}
	for _, s := range Languages {
		if l == s {
			return s
		}
	}
	return "fr"
}

// Set choisit la langue de l'agent.
func Set(lang string) { current.Store(Normalize(lang)) }

// Lang renvoie la langue de l'agent.
func Lang() string { return current.Load().(string) }

// T traduit un texte (une chaîne de format fmt reste une chaîne de format).
func T(fr string) string {
	if Lang() == "en" {
		if s, ok := en[fr]; ok {
			return s
		}
	}
	return fr
}

// Sprintf est fmt.Sprintf sur le format traduit.
func Sprintf(format string, args ...any) string { return fmt.Sprintf(T(format), args...) }

// Err est une erreur dont le texte est traduit au moment où il est lu : pour les erreurs
// déclarées une fois pour toutes (variables de paquet), qu'on compare avec errors.Is.
type Err string

func (e Err) Error() string { return T(string(e)) }

// Target traduit pour l'affichage le nom d'un élément (« disque / », « hôte pve »…) :
// les noms restent en français dans les données (alertes coupées, historique, épingles).
func Target(name string) string {
	if Lang() != "en" || name == "" {
		return name
	}
	if s, ok := en[name]; ok {
		return s
	}
	for _, p := range targetPrefixes {
		if rest, ok := strings.CutPrefix(name, p[0]); ok {
			return p[1] + rest
		}
	}
	if rest, ok := strings.CutPrefix(name, "Sauvegarde « "); ok && strings.HasSuffix(rest, " »") {
		return "Backup “" + strings.TrimSuffix(rest, " »") + "”"
	}
	return strings.Replace(name, " (disque ", " (disk ", 1)
}

var targetPrefixes = [][2]string{
	{"disque ", "disk "}, {"hôte ", "host "}, {"nœud ", "node "}, {"stockage ", "storage "},
	{"contrôleur ", "controller "}, {"volume RAID ", "RAID volume "}, {"sauvegardes (", "backups ("},
	{"Nouvel appareil ", "New device "}, {"Conflit d'adresse ", "Address conflict "},
}

// Decimal écrit un nombre décimal déjà formaté (« 2.5 ») : virgule en français.
func Decimal(s string) string {
	if Lang() == "en" {
		return s
	}
	return strings.Replace(s, ".", ",", 1)
}

// Unit traduit une unité de taille ou de durée courte (o, Ko, Mo, Go, To, Po, j).
func Unit(u string) string {
	if Lang() != "en" {
		return u
	}
	switch u {
	case "o":
		return "B"
	case "Ko":
		return "kB"
	case "Mo", "Go", "To", "Po":
		return u[:1] + "B"
	case "j":
		return "d"
	}
	return u
}
