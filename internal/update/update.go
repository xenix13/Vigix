// Package update met l'agent à jour depuis le dépôt public des versions
// (xenix13/vigix-releases). Chaque version publie SHA256SUMS, signé avec la
// clé Ed25519 de l'éditeur : l'agent refuse tout fichier dont l'empreinte ne
// figure pas dans une liste correctement signée.
package update

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/xenix13/vigix/internal/i18n"
)

// PublicKey : clé publique Ed25519 (base64), fixée à la compilation
// (-X github.com/xenix13/vigix/internal/update.PublicKey=…).
var PublicKey = ""

// Repo : dépôt public où sont publiées les versions.
var Repo = "xenix13/vigix-releases"

// Release est une version publiée.
type Release struct {
	Version    string            `json:"version"`
	Prerelease bool              `json:"prerelease"`
	Notes      string            `json:"notes,omitempty"`
	URL        string            `json:"url"`
	Assets     map[string]string `json:"-"` // nom → adresse de téléchargement
}

var client = &http.Client{Timeout: 2 * time.Minute}

// Latest renvoie la version la plus récente (pré-versions comprises tant que
// Vigix est en 0.x ; la 1.0 sera la première version officielle).
func Latest(ctx context.Context) (*Release, error) {
	base := "https://api.github.com"
	if v := os.Getenv("VIGIX_RELEASES_API"); v != "" { // essais : dépôt de versions local (la signature reste exigée)
		base = v
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/repos/"+Repo+"/releases?per_page=20", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(i18n.T("liste des versions : %w"), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(i18n.T("liste des versions : HTTP %d"), resp.StatusCode)
	}
	var list []struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Body       string `json:"body"`
		HTML       string `json:"html_url"`
		Assets     []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&list); err != nil {
		return nil, err
	}
	var best *Release
	for _, r := range list {
		v := strings.TrimPrefix(r.Tag, "v")
		if r.Draft || parse(v) == nil {
			continue
		}
		if best != nil && Compare(v, best.Version) <= 0 {
			continue
		}
		rel := &Release{Version: v, Prerelease: r.Prerelease, Notes: r.Body, URL: r.HTML, Assets: map[string]string{}}
		for _, a := range r.Assets {
			rel.Assets[a.Name] = a.URL
		}
		best = rel
	}
	if best == nil {
		return nil, errors.New(i18n.T("aucune version publiée"))
	}
	return best, nil
}

// Asset : nom de l'archive de l'agent pour ce système.
func Asset() string {
	if runtime.GOOS == "windows" {
		return "vigix-windows-" + runtime.GOARCH + ".zip"
	}
	return "vigix-" + runtime.GOOS + "-" + runtime.GOARCH + ".tar.gz"
}

func get(ctx context.Context, url string, max int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(i18n.T("téléchargement %s : HTTP %d"), path.Base(url), resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf(i18n.T("%s : fichier trop gros"), path.Base(url))
	}
	return b, nil
}

// Sums vérifie la signature de SHA256SUMS et renvoie nom → empreinte.
func Sums(sums, sig []byte) (map[string]string, error) {
	pub, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return nil, errors.New(i18n.T("mise à jour impossible : cet agent a été installé sans clé de vérification. Réinstalle-le une fois à la main avec la dernière version (install.sh, configuration conservée) ; les mises à jour passeront ensuite depuis l'appli"))
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || !ed25519.Verify(pub, sums, raw) {
		return nil, errors.New(i18n.T("signature des mises à jour invalide : fichiers refusés"))
	}
	out := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 {
			out[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return out, nil
}

// Fetch télécharge et vérifie l'archive de l'agent, puis en extrait le binaire.
func Fetch(ctx context.Context, rel *Release) ([]byte, error) {
	name := Asset()
	url, ok := rel.Assets[name]
	if !ok {
		return nil, fmt.Errorf(i18n.T("la version %s ne fournit pas %s"), rel.Version, name)
	}
	if rel.Assets["SHA256SUMS"] == "" || rel.Assets["SHA256SUMS.sig"] == "" {
		return nil, fmt.Errorf(i18n.T("la version %s n'est pas signée"), rel.Version)
	}
	sums, err := get(ctx, rel.Assets["SHA256SUMS"], 1<<20)
	if err != nil {
		return nil, err
	}
	sig, err := get(ctx, rel.Assets["SHA256SUMS.sig"], 4<<10)
	if err != nil {
		return nil, err
	}
	want, err := Sums(sums, sig)
	if err != nil {
		return nil, err
	}
	archive, err := get(ctx, url, 200<<20)
	if err != nil {
		return nil, err
	}
	got := sha256.Sum256(archive)
	if want[name] == "" || hex.EncodeToString(got[:]) != want[name] {
		return nil, fmt.Errorf(i18n.T("%s : empreinte incorrecte, fichier refusé"), name)
	}
	return Extract(name, archive)
}

// Extract sort le binaire de l'agent de l'archive (tar.gz ou zip).
func Extract(name string, archive []byte) ([]byte, error) {
	bin := "vigix"
	if strings.HasSuffix(name, ".zip") {
		bin = "vigix.exe"
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if path.Base(f.Name) == bin {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 200<<20))
			}
		}
		return nil, errors.New(i18n.T("vigix.exe absent de l'archive"))
	}
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New(i18n.T("vigix absent de l'archive"))
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == bin {
			return io.ReadAll(io.LimitReader(tr, 200<<20))
		}
	}
}

// Install remplace le binaire en cours d'exécution ; l'ancien est gardé à
// côté (.previous) pour revenir en arrière à la main si besoin.
func Install(bin []byte) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	prev := exe + ".previous"
	if runtime.GOOS == "windows" {
		prev = strings.TrimSuffix(exe, ".exe") + ".previous.exe"
	}
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, bin, 0o755); err != nil {
		return fmt.Errorf(i18n.T("écriture de la nouvelle version : %w"), err)
	}
	_ = os.Remove(prev)
	// Un programme en cours d'exécution peut être renommé (Linux comme Windows).
	if err := os.Rename(exe, prev); err != nil {
		os.Remove(tmp)
		return fmt.Errorf(i18n.T("mise de côté de l'ancienne version : %w"), err)
	}
	if err := os.Rename(tmp, exe); err != nil {
		_ = os.Rename(prev, exe)
		return fmt.Errorf(i18n.T("installation de la nouvelle version : %w"), err)
	}
	return nil
}

func parse(v string) []int {
	v = strings.SplitN(v, "-", 2)[0]
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return nil
	}
	out := make([]int, 3)
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out[i] = n
	}
	return out
}

// Compare compare deux versions X.Y.Z : -1, 0 ou 1. Une version de
// développement (0.0.0-dev, illisible) est plus ancienne que tout.
func Compare(a, b string) int {
	pa, pb := parse(a), parse(b)
	switch {
	case pa == nil && pb == nil:
		return 0
	case pa == nil:
		return -1
	case pb == nil:
		return 1
	}
	for i := range 3 {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	// à numéro égal, une version finale passe devant une pré-version (-rc…)
	sa, sb := strings.Contains(a, "-"), strings.Contains(b, "-")
	switch {
	case sa == sb:
		return 0
	case sa:
		return -1
	default:
		return 1
	}
}
