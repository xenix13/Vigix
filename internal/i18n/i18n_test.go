package i18n

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestTranslate(t *testing.T) {
	defer Set("fr")
	if Normalize("en_US.UTF-8") != "en" || Normalize("") != "fr" || Normalize("de") != "fr" {
		t.Fatal("Normalize")
	}
	Set("en")
	if got := Sprintf("CPU à %.0f %%", 42.0); got != "CPU at 42 %" {
		t.Fatal(got)
	}
	if T("texte inconnu") != "texte inconnu" {
		t.Fatal("repli sur le français")
	}
	err := error(Err("paquet NetFlow tronqué"))
	if err.Error() != "truncated NetFlow packet" || !errors.Is(err, Err("paquet NetFlow tronqué")) {
		t.Fatal(err)
	}
	Set("fr")
	if err.Error() != "paquet NetFlow tronqué" {
		t.Fatal(err)
	}
}

var verb = regexp.MustCompile(`%(\[\d+\])?[-+#0]*(\d+|\*)?(\.\d+)?[a-zA-Z%]`)

// verbs : verbes de format, dans l'ordre des arguments (%% exclu).
func verbs(s string) []string {
	var out []string
	for _, m := range verb.FindAllString(s, -1) {
		if strings.HasSuffix(m, "%") {
			continue
		}
		out = append(out, m[len(m)-1:])
	}
	return out
}

// Chaque texte passé à T, Sprintf ou Err dans le code a sa traduction anglaise, avec les mêmes valeurs.
func TestEveryTextTranslated(t *testing.T) {
	root := filepath.Join("..", "..")
	var missing []string
	fset := token.NewFileSet()
	for _, dir := range []string{"cmd", "internal"} {
		filepath.Walk(filepath.Join(root, dir), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			f, err := parser.ParseFile(fset, p, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				var lit *ast.BasicLit
				switch c := n.(type) {
				case *ast.CallExpr:
					s, ok := c.Fun.(*ast.SelectorExpr)
					x, ok2 := func() (*ast.Ident, bool) {
						if !ok {
							return nil, false
						}
						id, ok := s.X.(*ast.Ident)
						return id, ok
					}()
					if ok2 && x.Name == "i18n" && (s.Sel.Name == "T" || s.Sel.Name == "Sprintf" || s.Sel.Name == "Err") && len(c.Args) > 0 {
						lit, _ = c.Args[0].(*ast.BasicLit)
					}
				}
				if lit == nil || lit.Kind != token.STRING {
					return true
				}
				fr, _ := strconv.Unquote(lit.Value)
				e, ok := en[fr]
				if !ok {
					missing = append(missing, fset.Position(lit.Pos()).String()+" "+fr)
				} else if strings.Join(verbs(fr), "") != strings.Join(verbs(e), "") && !strings.Contains(e, "%[") {
					t.Errorf("valeurs différentes : %q → %q", fr, e)
				}
				return true
			})
			return nil
		})
	}
	if len(missing) > 0 {
		t.Fatalf("textes sans traduction (internal/i18n/en.go) :\n%s", strings.Join(missing, "\n"))
	}
}
