package api

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/sync/semaphore"
	"videoeditor/internal/store"
)

const importPublishStagePrefix = ".import-publish-"

type importArtifactGate struct {
	init sync.Once
	sem  *semaphore.Weighted
}

func (g *importArtifactGate) permit() *semaphore.Weighted {
	g.init.Do(func() { g.sem = semaphore.NewWeighted(1) })
	return g.sem
}

func (g *importArtifactGate) LockContext(ctx context.Context) error {
	return g.permit().Acquire(ctx, 1)
}
func (g *importArtifactGate) TryLock() bool { return g.permit().TryAcquire(1) }
func (g *importArtifactGate) Unlock()       { g.permit().Release(1) }

// 只有排他创建过的目录才持有这个凭据。打开的根固定目录身份直到收尾。
type ownedStagingDir struct {
	root      *os.Root
	info      os.FileInfo
	path      string
	kind      string
	entries   map[string]ownedStagingEntry
	snapshots map[string]stagedSnapshot
	once      sync.Once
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

func (stage *ownedStagingDir) cleanup(dataDir string, st *store.Store, lock bool) {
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
		lease, refs, err := checkStagingReferences(st, stage.root)
		defer lease.Release()
		if err != nil {
			log.Printf("staging cleanup reference check failed kind=%s: %v", stage.kind, err)
			return
		}
		if refs > 0 {
			return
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
	if stage.snapshots != nil {
		entries, err := fs.ReadDir(stage.root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "source-") {
				continue
			}
			expected := stage.snapshots[entry.Name()]
			if expected.info == nil || !matchesSnapshotCopy(stage.root, entry.Name(), expected.digest, expected.info) {
				return errCleanupIdentity
			}
		}
	}
	return removeOwnedStagingDirectory(parent, name, info)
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
	if err := stage.reserveArtifact(name, directory); err != nil {
		return err
	}
	if task.mediaReservations != nil && (name == "proxy.mp4" || name == "proxy480.mp4") {
		entry := stage.entries[name]
		task.mediaReservations.Store(entry.handle, entry.info)
		task.unpublishedMedia = append(task.unpublishedMedia, entry.handle)
	}
	return nil
}

func (stage *ownedStagingDir) reserveArtifact(name string, directory bool) error {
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
		defer func() {
			for _, file := range task.unpublishedMedia {
				s.unpublishedMediaFiles.Delete(file)
			}
		}()
		task.stage.cleanup(s.d.DataDir, s.d.Store, true)
		for path, expected := range task.publishedArtifacts {
			// 已移交给 Source 或恢复中的资产不可作为临时对象清理。
			if st := s.d.Store; st != nil {
				lease := st.AcquireSourcePathWrite([]store.SourceCleanupPath{{Path: path}})
				refs, refsErr := st.CheckSourcePathReferences([]store.SourceCleanupPath{{Path: path}})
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
	to, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer to.Close()
	name := filepath.Base(destination)
	category := filepath.Base(filepath.Dir(destination))
	move := func(stage *ownedStagingDir, expected os.FileInfo) error {
		from, err := stage.root.Open(".")
		if err != nil {
			return err
		}
		defer from.Close()
		if category == "proxy" {
			file := stage.entries[source].handle
			if _, reserved := s.unpublishedMediaFiles.LoadOrStore(file, expected); !reserved {
				task.unpublishedMedia = append(task.unpublishedMedia, file)
			}
		}
		recordStagingOwnerAt(stage.root, source, "import-artifact/"+category, name, expected)
		return moveImportArtifactAt(from, source, to, name, expected)
	}
	err = move(stage, expected)
	if expected.IsDir() && exclusiveRenameUnavailable(err) {
		return task.publishImportStripWithExclusiveCreate(parent, name, destination, source, expected)
	}
	copied := shouldFallbackToCopy(err)
	if copied {
		// 先在目标卷复制完整产物，再用同卷的排他移动发布。
		copyPath := filepath.Join(filepath.Dir(destination), importPublishStagePrefix+name)
		copyStage, err := createOwnedImportStage(parent, copyPath, "import-task/"+category)
		if err != nil {
			return err
		}
		defer copyStage.cleanup(s.d.DataDir, s.d.Store, false)
		if err := copyImportArtifact(task.ctx, source, stage.root, copyStage, expected); err != nil {
			return err
		}
		if err := task.ctx.Err(); err != nil {
			return err
		}
		expected, err = copyStage.root.Lstat(source)
		if err != nil || !os.SameFile(copyStage.entries[source].info, expected) {
			return errors.Join(errCleanupIdentity, err)
		}
		if err := move(copyStage, expected); expected.IsDir() && exclusiveRenameUnavailable(err) {
			return task.publishImportStripWithExclusiveCreate(parent, name, destination, source, stage.entries[source].info)
		} else if err != nil {
			return err
		}
	} else if err != nil {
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
	if copied {
		return syncTransferDir(parent, ".")
	}
	return nil
}

func (task *importTask) publishImportStripWithExclusiveCreate(parent *os.Root, name, destination, source string, expected os.FileInfo) error {
	// Only the database publishes task-specific paths to readers. Populate the
	// exclusively created private directory and sync it before committing it.
	if err := parent.Mkdir(name, 0o700); err != nil {
		return err
	}
	frames, err := openTransferComponent(parent, name, false)
	if err != nil {
		return err
	}
	defer frames.Close()
	info, err := frames.Lstat(".")
	if err != nil {
		return err
	}
	recordStagingOwnerAt(parent, name, "import-artifact/strip", name, info)
	if err := copyImportStrip(task.ctx, task.stage.root, source, expected, frames, info); err != nil {
		current, statErr := frames.Lstat(".")
		if statErr != nil || !os.SameFile(info, current) {
			return errors.Join(err, errCleanupIdentity, statErr)
		}
		return errors.Join(err, removeOwnedStagingDirectory(parent, name, current))
	}
	created, err := parent.Lstat(name)
	if err != nil || !os.SameFile(info, created) {
		return errors.Join(errCleanupIdentity, err)
	}
	if task.publishedArtifacts == nil {
		task.publishedArtifacts = make(map[string]os.FileInfo)
	}
	task.publishedArtifacts[destination] = created
	return syncTransferDir(parent, ".")
}

func copyImportArtifact(ctx context.Context, name string, source *os.Root, target *ownedStagingDir, expected os.FileInfo) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := target.reserveArtifact(name, expected.IsDir()); err != nil {
		return err
	}
	if !expected.IsDir() {
		return copyImportArtifactFile(ctx, source, name, target.entries[name].handle, expected)
	}
	targetFrames, err := openTransferComponent(target.root, name, false)
	if err != nil {
		return err
	}
	defer targetFrames.Close()
	return copyImportStrip(ctx, source, name, expected, targetFrames, target.entries[name].info)
}

func copyImportStrip(ctx context.Context, source *os.Root, name string, expected os.FileInfo, targetFrames *os.Root, targetInfo os.FileInfo) error {
	sourceFrames, err := openTransferComponent(source, name, false)
	if err != nil {
		return err
	}
	defer sourceFrames.Close()
	if actual, err := sourceFrames.Lstat("."); err != nil || !os.SameFile(expected, actual) {
		return errCleanupIdentity
	}
	if actual, err := targetFrames.Lstat("."); err != nil || !os.SameFile(targetInfo, actual) {
		return errCleanupIdentity
	}
	frames, err := fs.ReadDir(sourceFrames.FS(), ".")
	if err != nil {
		return err
	}
	for _, frame := range frames {
		filename := frame.Name()
		if !frame.Type().IsRegular() || !isStagingStripFrame(filename) {
			return errCleanupIdentity
		}
		info, err := frame.Info()
		if err != nil {
			return err
		}
		out, err := targetFrames.OpenFile(filename, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		if err := errors.Join(copyImportArtifactFile(ctx, sourceFrames, filename, out, info), out.Close()); err != nil {
			return err
		}
	}
	return syncTransferDir(targetFrames, ".")
}

func copyImportArtifactFile(ctx context.Context, source *os.Root, name string, target *os.File, expected os.FileInfo) error {
	info, err := source.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(expected, info) {
		return errCleanupIdentity
	}
	file, err := source.Open(name)
	if err != nil {
		return err
	}
	defer file.Close()
	if actual, err := file.Stat(); err != nil || !os.SameFile(info, actual) {
		return errCleanupIdentity
	}
	written, err := copyReaderWithContext(ctx, nil, target, file)
	if err != nil {
		return err
	}
	current, err := source.Lstat(name)
	if err != nil || !os.SameFile(info, current) || written != info.Size() || current.Size() != info.Size() || !current.ModTime().Equal(info.ModTime()) {
		return errCleanupIdentity
	}
	return target.Sync()
}
