package api

import (
	"crypto/rand"
	"os"
)

type DataDirectoryStatus struct {
	Writable bool `json:"writable"`
	Xattrs   bool `json:"xattrs"`
}

func CheckDataDirectory(path string) DataDirectoryStatus {
	root, err := os.OpenRoot(path)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Close()
	name := ".docket-check-" + rand.Text()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Remove(name)
	defer file.Close()
	if _, err := file.Write([]byte{0}); err != nil || file.Sync() != nil {
		return DataDirectoryStatus{}
	}
	info, err := file.Stat()
	return DataDirectoryStatus{Writable: true, Xattrs: err == nil && writeStagingOwnerAt(root, name, "data-check", name, info) == nil}
}
