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
	status := probeDataPublication(probe)
	// Upgrades can already have shared directories with different permissions
	// and mount capabilities from the fresh private startup probe.
	for _, subdir := range []string{"uploads", "export"} {
		if _, err := root.Lstat(subdir); os.IsNotExist(err) {
			continue
		}
		existing, err := openTransferComponent(root, subdir, false)
		if err != nil {
			status.Publication = false
			continue
		}
		installed := probeDataPublication(existing)
		existing.Close()
		status.Publication = status.Publication && installed.Publication
	}
	return status
}

func probeDataPublication(root *os.Root) DataDirectoryStatus {
	from := ".docket-check-" + rand.Text()
	to := from + "-published"
	file, err := root.OpenFile(from, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer func() {
		for _, name := range []string{from, to} {
			if actual, err := root.Lstat(name); err == nil && os.SameFile(info, actual) {
				_ = root.Remove(name)
			}
		}
	}()
	if _, err := file.Write([]byte{0}); err != nil || file.Sync() != nil {
		return DataDirectoryStatus{}
	}
	current, err := file.Stat()
	status := DataDirectoryStatus{Writable: true, Xattrs: err == nil && writeStagingOwnerAt(root, from, "data-check", from, current) == nil}
	dir, err := root.Open(".")
	if err != nil {
		return status
	}
	defer dir.Close()
	if moveImportArtifactAt(dir, from, dir, to, info) == nil && flushTransferDirectory(dir) == nil {
		published, err := root.Lstat(to)
		status.Publication = err == nil && os.SameFile(info, published)
	}
	return status
}
