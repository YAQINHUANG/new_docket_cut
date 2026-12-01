package api

import (
	"crypto/rand"
	"os"
)

type DataDirectoryStatus struct {
	Writable    bool `json:"writable"`
	Publication bool `json:"publication"`
	Xattrs      bool `json:"xattrs"`
}

func CheckDataDirectory(path string) DataDirectoryStatus {
	root, err := os.OpenRoot(path)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Close()
	name := ".docket-check-" + rand.Text()
	if err := root.Mkdir(name, 0o700); err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Remove(name)
	probe, err := openTransferComponent(root, name, false)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer probe.Close()
	file, err := probe.OpenFile("input", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer probe.Remove("input")
	defer probe.Remove("published")
	defer file.Close()
	if _, err := file.Write([]byte{0}); err != nil || file.Sync() != nil {
		return DataDirectoryStatus{}
	}
	info, err := file.Stat()
	status := DataDirectoryStatus{Writable: true, Xattrs: err == nil && writeStagingOwnerAt(probe, "input", "data-check", name, info) == nil}
	dir, err := probe.Open(".")
	if err != nil {
		return status
	}
	defer dir.Close()
	status.Publication = moveImportArtifactAt(dir, "input", dir, "published", false) == nil && flushTransferDirectory(dir) == nil
	return status
}
