package discover

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// OUIURL est la base officielle des fabricants (préfixes MAC) publiée par l'IEEE.
const OUIURL = "https://standards-oui.ieee.org/oui/oui.csv"

// DefaultOUIPath renvoie l'emplacement local de la base des fabricants.
func DefaultOUIPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "vigix", "oui.csv")
}

// UpdateOUI télécharge la base IEEE dans path.
func UpdateOUI(path string) (int, error) {
	req, err := http.NewRequest(http.MethodGet, OUIURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Vigix network discovery)")
	resp, err := (&http.Client{Timeout: 2 * time.Minute}).Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("IEEE : HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return 0, err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		f.Close()
		return 0, err
	}
	f.Close()
	db, err := LoadOUI(tmp)
	if err != nil || len(db) == 0 {
		os.Remove(tmp)
		return 0, fmt.Errorf(i18n.T("fichier IEEE illisible : %v"), err)
	}
	return len(db), os.Rename(tmp, path)
}

// LoadOUI lit la base : préfixe "AABBCC" → nom du fabricant.
func LoadOUI(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	db := map[string]string{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			continue
		}
		// Registry, Assignment, Organization Name, Organization Address
		if len(rec) >= 3 && len(rec[1]) == 6 {
			db[strings.ToUpper(rec[1])] = cleanVendor(rec[2])
		}
	}
	return db, nil
}

// LookupVendor trouve le fabricant d'une adresse MAC.
func LookupVendor(db map[string]string, mac string) string {
	p := strings.ToUpper(strings.NewReplacer(":", "", "-", "").Replace(mac))
	if len(p) < 6 {
		return ""
	}
	return db[p[:6]]
}

// RandomMAC indique une adresse « administrée localement », typique des
// téléphones et tablettes qui randomisent leur MAC sur le Wi-Fi.
func RandomMAC(mac string) bool {
	if len(mac) < 2 {
		return false
	}
	var b byte
	if _, err := fmt.Sscanf(mac[:2], "%02x", &b); err != nil {
		return false
	}
	return b&0x02 != 0
}

// cleanVendor raccourcit « NETGEAR, Inc. » en « NETGEAR ».
func cleanVendor(s string) string {
	s = strings.TrimSpace(s)
	for _, suf := range []string{", Inc.", " Inc.", ", Inc", " Co.,Ltd", " Co., Ltd.", " Co.,Ltd.", " Corporation", " Corp.", " GmbH", " Ltd.", " LLC", " Technologies"} {
		s = strings.TrimSuffix(s, suf)
	}
	return strings.TrimSpace(s)
}
