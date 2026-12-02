//go:build !linux

package store

import "os"

func FileEntryIdentity(string, os.FileInfo) string {
	return ""
}
