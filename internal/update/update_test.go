package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestCompare(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.13.2", "0.13.1", 1},
		{"0.9.0", "0.10.0", -1},
		{"1.0.0", "0.99.9", 1},
		{"1.0.0-rc1", "1.0.0", -1},
		{"0.0.0-dev", "0.1.0", -1},
		{"0.13.2", "0.13.2", 0},
	} {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%s, %s) = %d, attendu %d", c.a, c.b, got, c.want)
		}
	}
}

func TestSumsSignature(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	old := PublicKey
	PublicKey = base64.StdEncoding.EncodeToString(pub)
	defer func() { PublicKey = old }()

	sum := sha256.Sum256([]byte("archive"))
	sums := []byte(hex.EncodeToString(sum[:]) + "  vigix-linux-amd64.tar.gz\n")
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, sums))
	m, err := Sums(sums, []byte(sig))
	if err != nil || m["vigix-linux-amd64.tar.gz"] != hex.EncodeToString(sum[:]) {
		t.Fatalf("signature valide refusée : %v %v", m, err)
	}
	// liste modifiée après signature : refusée
	if _, err := Sums(append(sums, "deadbeef  autre\n"...), []byte(sig)); err == nil {
		t.Fatal("liste modifiée acceptée")
	}
	// autre clé : refusée
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	if _, err := Sums(sums, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(other, sums)))); err == nil {
		t.Fatal("signature d'une autre clé acceptée")
	}
	// agent sans clé : mise à jour impossible
	PublicKey = ""
	if _, err := Sums(sums, []byte(sig)); err == nil {
		t.Fatal("agent sans clé : mise à jour acceptée")
	}
}

func TestExtractTarGz(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{"vigix-linux-amd64/README.md": "doc", "vigix-linux-amd64/vigix": "BINAIRE"} {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	tw.Close()
	gz.Close()
	b, err := Extract("vigix-linux-amd64.tar.gz", buf.Bytes())
	if err != nil || string(b) != "BINAIRE" {
		t.Fatalf("%q %v", b, err)
	}
}
