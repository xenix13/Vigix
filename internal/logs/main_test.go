package logs

import (
	"os"
	"testing"
)

// Les tests ne dépendent pas de la place libre sur la machine qui les lance.
func TestMain(m *testing.M) {
	defaultDiskFree = func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil }
	os.Exit(m.Run())
}
