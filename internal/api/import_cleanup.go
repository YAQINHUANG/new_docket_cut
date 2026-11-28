package api

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sync"

	"videoeditor/internal/store"
)

// 只有排他创建过的目录才持有这个凭据。打开的根固定目录身份直到收尾。
type ownedStagingDir struct {
	root    *os.Root
	info    os.FileInfo
	path    string
	kind    string
	entries map[string]ownedStagingEntry
	once    sync.Once
}

type ownedStagingEntry struct {
	handle *os.File
	info   os.FileInfo
}

func (stage *ownedStagingDir) recordOwner() {
	parent, err := openCleanupParent(stage.path)
	if err != nil {
		return
	}
	defer parent.Close()
	name := filepath.Base(stage.path)
	recordStagingOwnerAt(parent, name, stage.kind, name, stage.info)
}

func openOwnedStagingDir(path, kind string) (*ownedStagingDir, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	before, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() {
		return nil, errCleanupIdentity
	}
	root, err := os.OpenRoot(abs)
	if err != nil {
		return nil, err
	}
	current, err := root.Lstat(".")
	if err != nil || !os.SameFile(before, current) {
		root.Close()
		return nil, errCleanupIdentity
	}
	return &ownedStagingDir{root: root, info: current, path: abs, kind: kind}, nil
}

func (stage *ownedStagingDir) cleanup(dataDir string, lock bool) {
	if stage == nil {
		return
	}
	stage.once.Do(func() {
		defer stage.root.Close()
		defer func() {
			for _, entry := range stage.entries {
				_ = entry.handle.Close()
			}
		}()
		if lock && dataDir != "" {
			release, err := acquireStagingProcessLock(context.Background(), dataDir)
			if err != nil {
				log.Printf("staging cleanup retained kind=%s: %v", stage.kind, err)
				return
			}
			defer release()
		}
		if err := stage.remove(); err != nil {
			log.Printf("staging cleanup retained kind=%s: %v", stage.kind, err)
		}
	})
}

func (stage *ownedStagingDir) remove() error {
	parent, err := openCleanupParent(stage.path)
	if err != nil {
		return err
	}
	defer parent.Close()
	name := filepath.Base(stage.path)
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !os.SameFile(stage.info, info) || !knownStagingContents(parent, name, stage.kind, info) {
		return errCleanupIdentity
	}
	if stage.entries != nil {
		entries, err := fs.ReadDir(stage.root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			expected := stage.entries[entry.Name()]
			current, err := stage.root.Lstat(entry.Name())
			if expected.info == nil || err != nil || !os.SameFile(expected.info, current) {
				return errCleanupIdentity
			}
		}
	}
	return removeConfirmedCleanupEntry(parent, name, info)
}

func (task *importTask) reserveArtifact(path string, directory bool) error {
	if task == nil {
		return nil
	}
	stage := task.stage
	if stage == nil || filepath.Clean(filepath.Dir(path)) != filepath.Clean(task.artifactRoot) {
		return errCleanupIdentity
	}
	name := filepath.Base(path)
	var file *os.File
	var err error
	if directory {
		if err := stage.root.Mkdir(name, 0o700); err != nil {
			return err
		}
		file, err = stage.root.Open(name)
	} else {
		file, err = stage.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	}
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil || (directory && !info.IsDir()) || (!directory && !info.Mode().IsRegular()) {
		file.Close()
		return errors.Join(errCleanupIdentity, err)
	}
	recordStagingOwnerAt(stage.root, name, "import-member/"+filepath.Base(stage.path), name, info)
	stage.entries[name] = ownedStagingEntry{handle: file, info: info}
	return nil
}

func (s *server) cleanupImportTaskArtifacts(task *importTask) {
	if task == nil {
		return
	}
	task.artifactCleanupOnce.Do(func() {
		task.stage.cleanup(s.d.DataDir, true)
		for path, expected := range task.publishedArtifacts {
			// 已移交给 Source 或恢复中的资产不可作为临时对象清理。
			if st := s.d.Store; st != nil {
				lease := st.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: path}})
				refs, refsErr := st.CountSourcesByPath(path)
				pending, pendingErr := pendingTransferProtectsPath(st, s.d.DataDir, path)
				if refs > 0 || pending || refsErr != nil || pendingErr != nil {
					lease.Release()
					continue
				}
				err := removeBoundCleanupPath(path, s.d.DataDir, nil, expected)
				lease.Release()
				if err != nil {
					log.Printf("import cleanup retained task=%d: %v", task.taskID, err)
				}
			} else if err := removeBoundCleanupPath(path, s.d.DataDir, nil, expected); err != nil {
				log.Printf("import cleanup retained task=%d: %v", task.taskID, err)
			}
		}
	})
}

func (s *server) publishOwnedImportArtifact(task *importTask, source, destination string, expected os.FileInfo) error {
	stage := task.stage
	if expected.IsDir() && !knownStagingContents(stage.root, source, "import-artifact/strip", expected) {
		return errCleanupIdentity
	}
	root, err := os.OpenRoot(s.d.DataDir)
	if err != nil {
		return err
	}
	defer root.Close()
	rel, err := filepath.Rel(s.d.DataDir, filepath.Dir(destination))
	if err != nil {
		return err
	}
	parent, err := openTransferSubroot(root, rel)
	if err != nil {
		return err
	}
	defer parent.Close()
	from, err := stage.root.Open(".")
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer to.Close()
	name := filepath.Base(destination)
	recordStagingOwnerAt(stage.root, source, "import-artifact/"+filepath.Base(filepath.Dir(destination)), name, expected)
	if err := moveImportArtifactAt(from, source, to, name, expected.IsDir()); err != nil {
		return err
	}
	created, err := parent.Lstat(name)
	if err != nil || !os.SameFile(expected, created) {
		return errors.Join(errCleanupIdentity, err)
	}
	if task.publishedArtifacts == nil {
		task.publishedArtifacts = make(map[string]os.FileInfo)
	}
	task.publishedArtifacts[destination] = created
	return nil
}
