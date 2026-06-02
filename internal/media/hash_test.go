package media

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuickHashStableAndDistinct(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.bin")
	os.WriteFile(a, []byte("hello world content for hashing 12345"), 0o600)
	h1, err := QuickHash(a)
	if err != nil || h1 == "" {
		t.Fatalf("hash a: %v", err)
	}
	h2, _ := QuickHash(a)
	if h1 != h2 {
		t.Fatal("hash must be stable")
	}
	b := filepath.Join(dir, "b.bin")
	os.WriteFile(b, []byte("different content entirely here 67890"), 0o600)
	hb, _ := QuickHash(b)
	if hb == h1 {
		t.Fatal("different files must differ")
	}
}
