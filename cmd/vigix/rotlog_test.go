package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestRotLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vigix.log")
	l, err := openRotLog(path, 1000)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 500; i++ {
		fmt.Fprintf(l, "ligne %03d du journal de l'agent\n", i)
	}
	a, _ := os.Stat(path)
	b, _ := os.Stat(path + ".1")
	if a == nil || b == nil || a.Size() > 1000 || b.Size() > 1000 {
		t.Fatalf("rotation : %v %v", a, b)
	}
	if m, _ := filepath.Glob(path + "*"); len(m) != 2 {
		t.Fatalf("fichiers : %v", m)
	}
}
