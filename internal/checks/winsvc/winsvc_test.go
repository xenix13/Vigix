package winsvc

import "testing"

func TestIgnored(t *testing.T) {
	cases := map[string]bool{
		"gupdate":                          true,
		"clr_optimization_v4.0.30319_64":   true,
		"GoogleUpdaterService128.0.6537.0": true,
		"DNS":                              false,
		"NTDS":                             false,
		"TermService":                      false,
		"MonServiceMaison":                 true, // via la liste de l'utilisateur
	}
	for name, want := range cases {
		if got := Ignored(name, []string{"monservice"}); got != want {
			t.Errorf("%s : attendu %v, obtenu %v", name, want, got)
		}
	}
}
