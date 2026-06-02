package api

import (
	"os"
	"strings"
)

func ensureDir(d string) error { return os.MkdirAll(d, 0o755) }

func startsWithDotDot(rel string) bool {
	return rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}
