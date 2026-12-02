//go:build !linux

package store

import "os"

func sourceEntryIdentity(string, os.FileInfo) string {
	return ""
}
