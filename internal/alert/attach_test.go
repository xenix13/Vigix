package alert

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/mail"
	"strings"
	"testing"
	"time"
)

func TestAttachment(t *testing.T) {
	data := bytes.Repeat([]byte("%PDF-1.3 é"), 40)
	raw := buildAttachment("vigix@ex.fr", []string{"a@ex.fr"}, "[Site] Rapport mensuel · Novembre 2026", "Bonjour,\nvoici.",
		"vigix-rapport-2026-11.pdf", "application/pdf", data, time.Now())
	m, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subj, _ := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if subj != "[Site] Rapport mensuel · Novembre 2026" {
		t.Fatalf("sujet %q", subj)
	}
	_, params, _ := mime.ParseMediaType(m.Header.Get("Content-Type"))
	r := multipart.NewReader(m.Body, params["boundary"])
	text, _ := r.NextPart()
	if b, _ := io.ReadAll(text); !strings.Contains(string(b), "voici.") {
		t.Fatalf("texte %q", b)
	}
	att, err := r.NextPart()
	if err != nil || att.FileName() != "vigix-rapport-2026-11.pdf" {
		t.Fatalf("pièce jointe : %v", err)
	}
	// multipart ne décode pas le base64 tout seul : on vérifie la taille encodée
	enc, _ := io.ReadAll(att)
	if len(bytes.ReplaceAll(enc, []byte("\r\n"), nil)) != (len(data)+2)/3*4 {
		t.Fatalf("contenu de %d octets", len(enc))
	}
}
