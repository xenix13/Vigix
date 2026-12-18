package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"

	"gopkg.in/yaml.v3"

	"github.com/xenix13/vigix/internal/i18n"
)

// Les modifications faites depuis l'appli passent par l'arbre YAML du fichier,
// pour conserver les commentaires et l'ordre des clés écrits par l'utilisateur.

func editFile(path string, fn func(root *yaml.Node) error) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return err
	}
	if doc.Kind == 0 { // fichier vide
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return errors.New(i18n.T("structure de la configuration inattendue"))
	}
	if err := fn(doc.Content[0]); err != nil {
		return err
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	enc.Close()
	// Vérifie que le résultat reste une configuration valide avant de remplacer le fichier.
	var check Config
	if err := yaml.Unmarshal(out.Bytes(), &check); err != nil {
		return fmt.Errorf(i18n.T("modification refusée : %w"), err)
	}
	info, err := os.Stat(path)
	mode := os.FileMode(0o600)
	if err == nil {
		mode = info.Mode().Perm()
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out.Bytes(), mode); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// mapValue renvoie la valeur d'une clé d'un nœud « mapping » (nil si absente).
func mapValue(m *yaml.Node, key string) (*yaml.Node, int) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1], i
		}
	}
	return nil, -1
}

// SetMuted ajoute (muted=true) ou retire une clé « module|élément » de la liste muted.
func SetMuted(path, key string, muted bool) error {
	return editFile(path, func(root *yaml.Node) error {
		seq, _ := mapValue(root, "muted")
		if seq == nil {
			if !muted {
				return nil
			}
			seq = &yaml.Node{Kind: yaml.SequenceNode}
			root.Content = append(root.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: "muted", HeadComment: i18n.T("Éléments sans alerte (réglés depuis l'appli Vigix)")},
				seq)
		}
		if seq.Kind != yaml.SequenceNode {
			return errors.New(i18n.T("« muted » doit être une liste"))
		}
		kept := seq.Content[:0]
		found := false
		for _, n := range seq.Content {
			if n.Value == key {
				found = true
				if !muted {
					continue
				}
			}
			kept = append(kept, n)
		}
		seq.Content = kept
		if muted && !found {
			seq.Content = append(seq.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key, Style: yaml.DoubleQuotedStyle})
		}
		return nil
	})
}

// SetTargetAlert règle « alert » d'une cible (désignée par son nom) ;
// alert=true retire simplement la clé (valeur par défaut).
func SetTargetAlert(path, name string, alert bool) error {
	return editFile(path, func(root *yaml.Node) error {
		seq, _ := mapValue(root, "targets")
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return fmt.Errorf(i18n.T("aucune cible %q"), name)
		}
		for _, item := range seq.Content {
			n, _ := mapValue(item, "name")
			a, _ := mapValue(item, "address")
			if (n != nil && n.Value == name) || (n == nil && a != nil && a.Value == name) {
				// Choix explicite, toujours écrit : il l'emporte sur le réglage par défaut du rôle.
				val := strconv.FormatBool(alert)
				if v, _ := mapValue(item, "alert"); v != nil {
					v.Value, v.Tag, v.Style = val, "!!bool", 0
					v.LineComment = ""
				} else {
					item.Content = append(item.Content,
						&yaml.Node{Kind: yaml.ScalarNode, Value: "alert"},
						&yaml.Node{Kind: yaml.ScalarNode, Value: val, Tag: "!!bool"})
				}
				return nil
			}
		}
		return fmt.Errorf(i18n.T("aucune cible %q"), name)
	})
}

// EnsureAppPush ajoute une section app_push (canal et clé neufs) si elle manque,
// et renvoie la configuration résultante. created indique un ajout.
func EnsureAppPush(path string, topic, key string) (created bool, err error) {
	err = editFile(path, func(root *yaml.Node) error {
		if v, _ := mapValue(root, "app_push"); v != nil {
			return nil
		}
		created = true
		str := func(s string) *yaml.Node {
			return &yaml.Node{Kind: yaml.ScalarNode, Value: s, Style: yaml.DoubleQuotedStyle}
		}
		key2 := func(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: s} }
		root.Content = append(root.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Value: "app_push",
				HeadComment: i18n.T("Notifications chiffrées vers l'appli Vigix (canal et clé transmis par le QR code de « vigix pair »)")},
			&yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{
				key2("server"), str("https://ntfy.sh"),
				key2("topic"), str(topic),
				key2("key"), str(key),
			}})
		return nil
	})
	return created, err
}

// SetUplink enregistre l'équipement sur lequel « node » est branché
// (vue physique de la carte) ; parent vide : retire le lien.
func SetUplink(path, node, parent string) error {
	if node == "" || node == parent {
		return errors.New(i18n.T("lien invalide"))
	}
	return editFile(path, func(root *yaml.Node) error {
		m, _ := mapValue(root, "map")
		if m == nil {
			if parent == "" {
				return nil
			}
			m = &yaml.Node{Kind: yaml.MappingNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "map"}, m)
		}
		if m.Kind != yaml.MappingNode { // « map: » vide
			m.Kind, m.Tag, m.Value = yaml.MappingNode, "", ""
		}
		up, _ := mapValue(m, "uplinks")
		if up == nil {
			if parent == "" {
				return nil
			}
			up = &yaml.Node{Kind: yaml.MappingNode}
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "uplinks"}, up)
		}
		if up.Kind != yaml.MappingNode {
			up.Kind, up.Tag, up.Value = yaml.MappingNode, "", ""
		}
		v, i := mapValue(up, node)
		switch {
		case parent == "" && v != nil:
			up.Content = append(up.Content[:i], up.Content[i+2:]...)
		case v != nil:
			v.Value, v.Tag, v.Style = parent, "!!str", 0
		case parent != "":
			up.Content = append(up.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: node, Tag: "!!str"},
				&yaml.Node{Kind: yaml.ScalarNode, Value: parent, Tag: "!!str"})
		}
		return nil
	})
}

// SetLogForward enregistre (ou retire, si f est nil) l'envoi des journaux vers un serveur syslog ou Graylog.
func SetLogForward(path string, f *LogForward) error {
	return editFile(path, func(root *yaml.Node) error {
		logs, _ := mapValue(root, "logs")
		if logs == nil {
			if f == nil {
				return nil
			}
			logs = &yaml.Node{Kind: yaml.MappingNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "logs"}, logs)
		}
		if logs.Kind != yaml.MappingNode {
			logs.Kind, logs.Tag, logs.Value = yaml.MappingNode, "", ""
		}
		v, i := mapValue(logs, "forward")
		if f == nil {
			if v != nil {
				logs.Content = append(logs.Content[:i], logs.Content[i+2:]...)
			}
			return nil
		}
		var n yaml.Node
		if err := n.Encode(f); err != nil {
			return err
		}
		if v != nil {
			*v = n
		} else {
			logs.Content = append(logs.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "forward"}, &n)
		}
		return nil
	})
}

// SetLocation enregistre la position du site sur le globe (flows.location,
// « latitude,longitude », et son nom) ; loc vide : position automatique.
func SetLocation(path, loc, name string) error {
	return editFile(path, func(root *yaml.Node) error {
		fl, _ := mapValue(root, "flows")
		if fl == nil {
			if loc == "" {
				return nil
			}
			fl = &yaml.Node{Kind: yaml.MappingNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "flows"}, fl)
		}
		if fl.Kind != yaml.MappingNode {
			fl.Kind, fl.Tag, fl.Value = yaml.MappingNode, "", ""
		}
		set := func(key, val string) {
			v, i := mapValue(fl, key)
			switch {
			case val == "" && v != nil:
				fl.Content = append(fl.Content[:i], fl.Content[i+2:]...)
			case v != nil:
				v.Kind, v.Value, v.Tag, v.Style = yaml.ScalarNode, val, "!!str", yaml.DoubleQuotedStyle
			case val != "":
				fl.Content = append(fl.Content,
					&yaml.Node{Kind: yaml.ScalarNode, Value: key},
					&yaml.Node{Kind: yaml.ScalarNode, Value: val, Tag: "!!str", Style: yaml.DoubleQuotedStyle})
			}
		}
		set("location", loc)
		if loc == "" {
			name = ""
		}
		set("location_name", name)
		return nil
	})
}

// SetTargetSNMP active (s non nil) ou retire le SNMP d'une cible.
func SetTargetSNMP(path, name string, s *SNMP) error {
	return editFile(path, func(root *yaml.Node) error {
		seq, _ := mapValue(root, "targets")
		if seq == nil || seq.Kind != yaml.SequenceNode {
			return fmt.Errorf(i18n.T("aucune cible %q"), name)
		}
		for _, item := range seq.Content {
			n, _ := mapValue(item, "name")
			a, _ := mapValue(item, "address")
			if !((n != nil && n.Value == name) || (n == nil && a != nil && a.Value == name)) {
				continue
			}
			// On retire l'ancienne section, puis on écrit la nouvelle.
			for i := 0; i+1 < len(item.Content); i += 2 {
				if item.Content[i].Value == "snmp" {
					item.Content = append(item.Content[:i], item.Content[i+2:]...)
					break
				}
			}
			if s == nil {
				return nil
			}
			var node yaml.Node
			if err := node.Encode(s); err != nil {
				return err
			}
			item.Content = append(item.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "snmp"}, &node)
			return nil
		}
		return fmt.Errorf(i18n.T("aucune cible %q"), name)
	})
}

// SetLogCategories enregistre les règles de classement des journaux (vide : les retire).
func SetLogCategories(path string, rules []LogCategory) error {
	return editFile(path, func(root *yaml.Node) error {
		logs, _ := mapValue(root, "logs")
		if logs == nil {
			if len(rules) == 0 {
				return nil
			}
			logs = &yaml.Node{Kind: yaml.MappingNode}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "logs"}, logs)
		}
		if logs.Kind != yaml.MappingNode {
			logs.Kind, logs.Tag, logs.Value = yaml.MappingNode, "", ""
		}
		v, i := mapValue(logs, "categories")
		if len(rules) == 0 {
			if v != nil {
				logs.Content = append(logs.Content[:i], logs.Content[i+2:]...)
			}
			return nil
		}
		var n yaml.Node
		if err := n.Encode(rules); err != nil {
			return err
		}
		if v != nil {
			*v = n
		} else {
			logs.Content = append(logs.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: "categories"}, &n)
		}
		return nil
	})
}

// SetLanguage enregistre la langue de l'agent (language: fr ou en).
func SetLanguage(path, lang string) error {
	return editFile(path, func(root *yaml.Node) error {
		v, _ := mapValue(root, "language")
		if v != nil {
			v.Kind, v.Tag, v.Value, v.Style = yaml.ScalarNode, "", lang, 0
			return nil
		}
		// Juste après « site », pour qu'on la voie en tête du fichier.
		at := len(root.Content)
		if _, i := mapValue(root, "site"); i >= 0 {
			at = i + 2
		}
		kv := []*yaml.Node{{Kind: yaml.ScalarNode, Value: "language"}, {Kind: yaml.ScalarNode, Value: lang}}
		root.Content = append(root.Content[:at], append(kv, root.Content[at:]...)...)
		return nil
	})
}
