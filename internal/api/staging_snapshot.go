package api

import (
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"videoeditor/internal/media"
)

const snapshotReceiptName = ".source-snapshots.json"

type snapshotReceipt struct {
	Kind   string            `json:"kind"`
	Folder string            `json:"folder"`
	Copies map[string]string `json:"copies"`
}

type stagedSnapshot struct {
	info   os.FileInfo
	digest string
}

func (stage *ownedStagingDir) noteSnapshot(file *os.File, name string) error {
	if stage.snapshots == nil {
		stage.snapshots = make(map[string]stagedSnapshot)
	}
	info, err := file.Stat()
	if err == nil {
		stage.snapshots[name] = stagedSnapshot{info: info}
	}
	return err
}

func (stage *ownedStagingDir) noteSnapshotDigest(name, digest string) {
	entry := stage.snapshots[name]
	entry.digest = digest
	stage.snapshots[name] = entry
}

func (stage *ownedStagingDir) saveSnapshotReceipt(copies map[string]string) {
	if len(copies) == 0 {
		return
	}
	// Volume changes and restored backups need a proof independent of inode
	// numbers and xattrs. These hashes are already computed by the copy.
	receipt := snapshotReceipt{Kind: stage.kind, Folder: filepath.Base(stage.path), Copies: copies}
	err := writeSyncedReceipt(stage.root, snapshotReceiptName, receipt)
	if err == nil {
		err = syncTransferDir(stage.root, ".")
	}
	if err != nil {
		log.Printf("staging snapshot receipt unavailable kind=%s (%T)", stage.kind, err)
	}
}

// A present but invalid receipt must preserve the folder, even when its old
// ownership attribute survives. A same-name replacement isn't a copy we own.
func checkSnapshotReceipt(parent *os.Root, name, kind string, expected os.FileInfo) (present, valid bool) {
	if kind != "import" && kind != "export" {
		return false, false
	}
	root, err := openTransferComponent(parent, name, false)
	if err != nil {
		return true, false
	}
	defer root.Close()
	info, err := root.Lstat(".")
	if err != nil || !os.SameFile(expected, info) {
		return true, false
	}
	file, _, err := openRegularFileInRoot(root, snapshotReceiptName)
	if os.IsNotExist(err) {
		// The old directory attribute only proves who made the folder. It
		// cannot authorize removing bytes that an operator may have edited.
		entries, readErr := fs.ReadDir(root.FS(), ".")
		if readErr != nil {
			return true, false
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), "source-") {
				return true, false
			}
		}
		return false, false
	}
	if err != nil {
		return true, false
	}
	defer file.Close()
	var receipt snapshotReceipt
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &receipt) != nil || receipt.Kind != kind || receipt.Folder != name || len(receipt.Copies) == 0 {
		return true, false
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return true, false
	}
	count := 0
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "source-") {
			continue
		}
		digest := receipt.Copies[entry.Name()]
		if !isKnownStagingMember(kind, entry.Name(), entry) || !matchesSnapshotCopy(root, entry.Name(), digest, nil) {
			return true, false
		}
		count++
	}
	return true, count == len(receipt.Copies)
}

func matchesSnapshotCopy(root *os.Root, name, expectedHash string, expectedFile os.FileInfo) bool {
	if len(expectedHash) != 64 {
		return false
	}
	file, info, err := openRegularFileInRoot(root, name)
	if err != nil {
		return false
	}
	defer file.Close()
	if expectedFile != nil && !os.SameFile(expectedFile, info) {
		return false
	}
	actual, err := media.ContentHashFileContext(context.Background(), file)
	if err != nil || actual != expectedHash {
		return false
	}
	current, err := root.Lstat(name)
	return err == nil && os.SameFile(info, current) && info.Size() == current.Size() &&
		info.ModTime().Equal(current.ModTime()) && cleanupFileIdentity(info) == cleanupFileIdentity(current)
}
