// Outil de la chaîne de publication : signe SHA256SUMS avec la clé privée
// Ed25519 (secret VIGIX_SIGNING_KEY : base64 de la graine de 32 octets, telle
// que produite par « openssl pkey -outform DER | tail -c 32 | base64 »).
//
//	go run ./tools/sign SHA256SUMS > SHA256SUMS.sig
//	go run ./tools/sign -keygen   # paire de clés de test
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "-keygen" {
		pub, priv, _ := ed25519.GenerateKey(rand.Reader)
		fmt.Println("public :", base64.StdEncoding.EncodeToString(pub))
		fmt.Println("privée :", base64.StdEncoding.EncodeToString(priv.Seed()))
		return
	}
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage : sign FICHIER")
		os.Exit(2)
	}
	seed, err := base64.StdEncoding.DecodeString(os.Getenv("VIGIX_SIGNING_KEY"))
	if err != nil || len(seed) != ed25519.SeedSize {
		fmt.Fprintln(os.Stderr, "VIGIX_SIGNING_KEY absente ou invalide")
		os.Exit(1)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.NewKeyFromSeed(seed), data)))
}
