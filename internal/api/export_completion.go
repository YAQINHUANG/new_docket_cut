package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

const exportCompletionPrefix = ".completed-"

type exportCompletion struct {
	ProjectID   int64  `json:"project_id"`
	Fingerprint string `json:"fingerprint"`
	FinishedAt  string `json:"finished_at"`
}

type reservedExportOutput struct {
	parent *os.Root
	file   *os.File
	name   string
	info   fs.FileInfo
}

func exportCompletionName(id int64) string {
	return fmt.Sprintf("%s%d.json", exportCompletionPrefix, id)
}

func (out *reservedExportOutput) release(keep bool) {
	defer out.parent.Close()
	defer out.file.Close()
	if !keep {
		if actual, err := out.parent.Lstat(out.name); err == nil && os.SameFile(out.info, actual) {
			if err := out.parent.Remove(out.name); err != nil {
				log.Printf("export: failed to remove reserved output (%T)", err)
			}
		}
	}
}

func (out *reservedExportOutput) completion(projectID int64) (exportCompletion, error) {
	if err := out.file.Sync(); err != nil {
		return exportCompletion{}, err
	}
	info, err := out.parent.Lstat(out.name)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(out.info, info) || info.Size() == 0 {
		return exportCompletion{}, errors.Join(errCleanupIdentity, err)
	}
	hash, err := media.QuickHashFile(out.file)
	if err != nil {
		return exportCompletion{}, err
	}
	return exportCompletion{ProjectID: projectID, Fingerprint: hash, FinishedAt: time.Now().UTC().Format(time.RFC3339)}, nil
}

// 仅在编码成功且成片已同步后留下可重放的凭据。重启不能用一个已有 MP4 推断任务成功。
func saveExportCompletion(root *os.Root, id int64, receipt exportCompletion) error {
	name := exportCompletionName(id)
	file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(receipt)
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return syncTransferDir(root, ".")
}

func openExportRegularFile(root *os.Root, name string) (*os.File, fs.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, errCleanupIdentity
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, nil, err
	}
	if opened, err := file.Stat(); err != nil || !os.SameFile(info, opened) {
		file.Close()
		return nil, nil, errors.Join(errCleanupIdentity, err)
	}
	return file, info, nil
}

func registerExportCompletion(st *store.Store, root *os.Root, id, projectID int64) (*store.Export, bool, error) {
	name := exportCompletionName(id)
	marker, markerInfo, err := openExportRegularFile(root, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	raw, err := io.ReadAll(io.LimitReader(marker, 4096))
	marker.Close()
	if err != nil {
		return nil, false, err
	}
	var receipt exportCompletion
	if err := json.Unmarshal(raw, &receipt); err != nil || receipt.ProjectID <= 0 || len(receipt.Fingerprint) != 64 {
		return nil, false, errors.New("invalid export completion receipt")
	}
	if projectID != 0 && receipt.ProjectID != projectID {
		return nil, false, errCleanupIdentity
	}
	if _, err := time.Parse(time.RFC3339, receipt.FinishedAt); err != nil {
		return nil, false, errors.New("invalid export completion time")
	}
	row, err := st.GetExport(id)
	if err != nil || row == nil || row.ProjectID != receipt.ProjectID {
		return nil, false, err
	}
	forget := func() {
		if actual, err := root.Lstat(name); err == nil && os.SameFile(markerInfo, actual) {
			if err := root.Remove(name); err != nil {
				log.Printf("export %d: unable to clear completion receipt (%T)", id, err)
			}
		}
	}
	url := exportPlaybackURL(id)
	if row.Status == "done" && row.File == url {
		forget()
		return row, false, nil
	}
	if !exportMayNeedRegistration(row) {
		return nil, false, nil
	}
	output, info, err := openExportRegularFile(root, filepath.Base(url))
	if err != nil {
		return nil, false, err
	}
	defer output.Close()
	if hash, err := media.QuickHashFile(output); err != nil || info.Size() == 0 || hash != receipt.Fingerprint {
		return nil, false, errors.Join(errCleanupIdentity, err)
	}
	updated, err := st.RegisterCompletedExport(id, receipt.ProjectID, url, receipt.FinishedAt)
	if err != nil || !updated {
		return nil, false, err
	}
	row.File, row.Status, row.Progress, row.FinishedAt = url, "done", 1, receipt.FinishedAt
	row.ErrorCode, row.LastError = "", ""
	forget()
	return row, true, nil
}

func exportMayNeedRegistration(row *store.Export) bool {
	return row.File == "" && (row.Status == "running" || (row.Status == "failed" && row.ErrorCode == ExportErrInterrupted))
}

// RecoverCompletedExports 必须先于将运行中任务标记为中断的启动恢复执行。
func RecoverCompletedExports(st *store.Store, dataDir string) (int, error) {
	root, err := openExportRoot(dataDir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return 0, err
	}
	var count int
	var failed error
	for _, entry := range entries {
		number, ok := strings.CutPrefix(entry.Name(), exportCompletionPrefix)
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSuffix(number, ".json"), 10, 64)
		if err != nil || id <= 0 || entry.Name() != exportCompletionName(id) {
			continue
		}
		_, updated, err := registerExportCompletion(st, root, id, 0)
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("export %d: %w", id, err))
		}
		if updated {
			count++
		}
	}
	return count, failed
}

func (s *server) completeExport(output *reservedExportOutput, id int64, receipt exportCompletion) error {
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	if err := saveExportCompletion(output.parent, id, receipt); err != nil {
		return err
	}
	if s.replayCompletedExport(output.parent, id, receipt.ProjectID) == nil {
		s.mu.Lock()
		if current := s.exports[receipt.ProjectID]; current != nil && current.ExportID == id {
			current.ETA = "成片已生成，等待保存记录"
		}
		s.mu.Unlock()
	}
	return nil
}

func (s *server) retryCompletedExport(projectID, id int64) *store.Export {
	s.exportFileMu.Lock()
	defer s.exportFileMu.Unlock()
	root, err := openExportRoot(s.d.DataDir)
	if err != nil {
		return nil
	}
	defer root.Close()
	return s.replayCompletedExport(root, id, projectID)
}

// replayCompletedExport 在 exportFileMu 内调用，使 HTTP 轮询和历史列表可以重试登记。
func (s *server) replayCompletedExport(root *os.Root, id, projectID int64) *store.Export {
	row, updated, err := registerExportCompletion(s.d.Store, root, id, projectID)
	if err != nil {
		log.Printf("export %d: completion registration deferred (%T)", id, err)
		return nil
	}
	if !updated {
		return row
	}
	s.mu.Lock()
	if current := s.exports[projectID]; current != nil && current.ExportID == id {
		state := expStateFromExport(row)
		s.exports[projectID] = &state
	}
	s.mu.Unlock()
	s.pubExportProgress(projectID, id, "done", 1, "", row.RetryCount, "", "")
	return row
}
