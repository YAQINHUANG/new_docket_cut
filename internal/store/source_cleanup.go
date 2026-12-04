package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// SourceCleanupPath 描述一个待清理的 Source 物理路径。
type SourceCleanupPath struct {
	Path     string `json:"path"`
	IsDir    bool   `json:"is_dir"`
	Identity string `json:"identity,omitempty"`
	// An in-memory proof supplied after the caller verifies the named file.
	VerifiedFile        os.FileInfo `json:"-"`
	VerifiedQuickHash   string      `json:"-"`
	VerifiedContentHash string      `json:"-"`
}

// SourceCleanupManifest 是 Source 删除事务持久化的 cleanup 任务。
type SourceCleanupManifest struct {
	ID        int64
	SourceID  int64
	Paths     []SourceCleanupPath
	Status    string
	Attempts  int
	LastError string
	CreatedAt string
	UpdatedAt string
}

// SourceCleanupBatch 持有已经提交的 cleanup manifest 及其路径写 lease。
// 调用方必须在所有物理清理和 manifest 状态写回完成后调用 Release。
type SourceCleanupBatch struct {
	Manifests []SourceCleanupManifest
	Lease     *SourcePathLease
}

func (b *SourceCleanupBatch) Release() {
	if b != nil && b.Lease != nil {
		b.Lease.Release()
	}
}

type sourcePathLeaseEntry struct {
	refs  int
	write bool
	path  sourcePathLocation
}

type sourcePathLeaseManager struct {
	mu      sync.Mutex
	entries map[string]*sourcePathLeaseEntry
	changed *sync.Cond
}

type sourcePathLeaseItem struct {
	key   string
	entry *sourcePathLeaseEntry
	write bool
}

// SourcePathLease 是一组路径的读或写 lease。
// Release 幂等；释放后 manager 不保留无引用路径的条目。
type SourcePathLease struct {
	manager *sourcePathLeaseManager
	items   []sourcePathLeaseItem
	once    sync.Once
}

func newSourcePathLeaseManager() *sourcePathLeaseManager {
	m := &sourcePathLeaseManager{entries: make(map[string]*sourcePathLeaseEntry)}
	m.changed = sync.NewCond(&m.mu)
	return m
}

func (s *Store) AcquireSourcePathRead(paths []string) *SourcePathLease {
	return s.acquireSourcePathLease(paths, false)
}

func (s *Store) AcquireSourcePathWrite(paths []SourceCleanupPath) *SourcePathLease {
	keys := make([]string, 0, len(paths))
	for _, path := range paths {
		keys = append(keys, path.Path)
	}
	return s.acquireSourcePathLease(keys, true)
}

func (s *Store) acquireSourcePathLease(paths []string, write bool) *SourcePathLease {
	locations := make([]sourcePathLocation, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	stats := make(sourcePathStats)
	for _, path := range paths {
		key := sourcePathKey(path)
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		locations = append(locations, stats.location(key))
	}
	sort.Slice(locations, func(i, j int) bool { return locations[i].key < locations[j].key })

	lease := &SourcePathLease{manager: s.sourcePathLeases}
	m := s.sourcePathLeases
	m.mu.Lock()
	defer m.mu.Unlock()
	// 同时取得整组路径，目录及成员互斥，避免逐锁取得造成锁序反转。
	for {
		conflict := false
		for _, location := range locations {
			for _, entry := range m.entries {
				if (write || entry.write) && location.overlaps(entry.path) {
					conflict = true
					break
				}
			}
			if conflict {
				break
			}
		}
		if !conflict {
			break
		}
		m.changed.Wait()
	}
	for _, location := range locations {
		entry := m.entries[location.key]
		if entry == nil {
			entry = &sourcePathLeaseEntry{write: write, path: location}
			m.entries[location.key] = entry
		}
		entry.refs++
		lease.items = append(lease.items, sourcePathLeaseItem{key: location.key, entry: entry, write: write})
	}
	return lease
}

// Release 释放整个 lease；重复释放无副作用。
func (l *SourcePathLease) Release() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		l.manager.mu.Lock()
		defer l.manager.mu.Unlock()
		for _, item := range l.items {
			item.entry.refs--
			if item.entry.refs == 0 {
				delete(l.manager.entries, item.key)
			}
		}
		l.manager.changed.Broadcast()
	})
}

// SourcePathsOverlap includes filesystem aliases of files and directories.
func SourcePathsOverlap(a, b string) bool {
	stats := make(sourcePathStats)
	return stats.location(sourcePathKey(a)).overlaps(stats.location(sourcePathKey(b)))
}

type sourcePathLocation struct {
	key     string
	info    os.FileInfo
	parents []os.FileInfo
}

type sourcePathStats map[string]os.FileInfo

type sourceIdentityCache map[string]string

func (cache sourceIdentityCache) identify(path string, stats sourcePathStats) string {
	if identity, ok := cache[path]; ok {
		return identity
	}
	var identity string
	if path != "" {
		if info := stats.stat(path); info != nil {
			identity = FileEntryIdentity(path, info)
		}
	}
	cache[path] = identity
	return identity
}

// SourceFileLocation records the disk entry inspected by the caller. A
// replacement mounted at the same path must not acquire that ownership.
func SourceFileLocation(path string, inspected os.FileInfo) string {
	path = sourcePathKey(path)
	stats := make(sourcePathStats)
	info := stats.stat(path)
	if info == nil || !info.Mode().IsRegular() || (inspected != nil && !sameSourceFileVersion(inspected, info)) {
		return ""
	}
	cache := make(sourceIdentityCache)
	file := cache.identify(path, stats)
	if file == "" {
		return ""
	}
	return file + "|" + cache.identify(filepath.Dir(path), stats) + "|" + filepath.Base(path)
}

func identityVolume(identity string) string {
	if i := strings.LastIndexByte(identity, '/'); i >= 0 {
		return identity[:i]
	}
	return ""
}

func (stats sourcePathStats) stat(path string) os.FileInfo {
	if info, ok := stats[path]; ok {
		return info
	}
	info, _ := os.Stat(path)
	stats[path] = info
	return info
}

func (stats sourcePathStats) location(key string) sourcePathLocation {
	p := sourcePathLocation{key: key}
	if key == "" {
		return p
	}
	p.info = stats.stat(key)
	for child := key; filepath.Dir(child) != child; {
		child = filepath.Dir(child)
		if parent := stats.stat(child); parent != nil {
			p.parents = append(p.parents, parent)
		}
	}
	return p
}

func (p sourcePathLocation) overlaps(other sourcePathLocation) bool {
	if p.key == "" || other.key == "" {
		return false
	}
	if p.key == other.key || strings.HasPrefix(p.key, other.key+string(os.PathSeparator)) ||
		strings.HasPrefix(other.key, p.key+string(os.PathSeparator)) ||
		(p.info != nil && other.info != nil && os.SameFile(p.info, other.info)) {
		return true
	}
	return physicalAncestor(p.info, other.parents) || physicalAncestor(other.info, p.parents)
}

func physicalAncestor(info os.FileInfo, parents []os.FileInfo) bool {
	if info != nil && info.IsDir() {
		for _, parent := range parents {
			if os.SameFile(info, parent) {
				return true
			}
		}
	}
	return false
}

func sourcePathKey(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	cleaned := filepath.Clean(path)
	if abs, err := filepath.Abs(cleaned); err == nil {
		cleaned = abs
	}
	// 发布前文件可能还不存在，仍需将其解析到相同的现有父目录。
	for prefix := cleaned; ; prefix = filepath.Dir(prefix) {
		real, err := filepath.EvalSymlinks(prefix)
		if err == nil {
			if suffix, err := filepath.Rel(prefix, cleaned); err == nil {
				cleaned = filepath.Join(real, suffix)
			}
			break
		}
		if !os.IsNotExist(err) || filepath.Dir(prefix) == prefix {
			break
		}
	}
	if runtime.GOOS == "windows" {
		cleaned = strings.ToLower(cleaned)
	}
	return cleaned
}

func (s *Store) CreateSourceCleanupManifest(sourceID int64, paths []SourceCleanupPath) (*SourceCleanupManifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("begin cleanup manifest: %w", err)
	}
	defer tx.Rollback()
	manifest, err := insertSourceCleanupManifestTx(tx, sourceID, paths)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit cleanup manifest: %w", err)
	}
	return manifest, nil
}

func insertSourceCleanupManifestTx(tx *sql.Tx, sourceID int64, paths []SourceCleanupPath) (*SourceCleanupManifest, error) {
	pathsJSON, err := json.Marshal(paths)
	if err != nil {
		return nil, fmt.Errorf("marshal cleanup paths: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := tx.Exec(`INSERT INTO source_cleanup_jobs(source_id,paths_json,status,attempts,last_error,created_at,updated_at)
		VALUES(?,?, 'pending', 0, '', ?, ?)`, sourceID, string(pathsJSON), now, now)
	if err != nil {
		return nil, fmt.Errorf("insert cleanup manifest: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, fmt.Errorf("get cleanup manifest id: %w", err)
	}
	return &SourceCleanupManifest{
		ID:        id,
		SourceID:  sourceID,
		Paths:     append([]SourceCleanupPath(nil), paths...),
		Status:    "pending",
		CreatedAt: now,
		UpdatedAt: now,
	}, nil
}

func (s *Store) ListPendingSourceCleanup() ([]SourceCleanupManifest, error) {
	rows, err := s.db.Query(`SELECT id,source_id,paths_json,status,attempts,last_error,created_at,updated_at
		FROM source_cleanup_jobs
		WHERE status IN ('pending','failed','running')
		ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var manifests []SourceCleanupManifest
	for rows.Next() {
		manifest, err := scanSourceCleanupManifest(rows)
		if err != nil {
			return nil, err
		}
		manifests = append(manifests, *manifest)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return manifests, nil
}

func (s *Store) MarkSourceCleanupRunning(id int64) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(`UPDATE source_cleanup_jobs
		SET status='running',attempts=attempts+1,updated_at=?
		WHERE id=? AND status IN ('pending','failed','running')`, now, id)
	if err != nil {
		return err
	}
	return cleanupRowsAffectedError(result, id)
}

// BindSourceCleanupPaths 仅在首次执行时保存已确认的对象身份，供重启和重试使用。
func (s *Store) BindSourceCleanupPaths(id int64, paths []SourceCleanupPath) error {
	encoded, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(`UPDATE source_cleanup_jobs
		SET paths_json=?,status='running',attempts=attempts+1,updated_at=?
		WHERE id=? AND status='pending' AND attempts=0`, string(encoded), now, id)
	if err != nil {
		return err
	}
	return cleanupRowsAffectedError(result, id)
}

func (s *Store) UpdateSourceCleanupStatus(id int64, status, lastError string) error {
	if status != "pending" && status != "running" && status != "completed" && status != "failed" {
		return fmt.Errorf("invalid cleanup status %q", status)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	result, err := s.db.Exec(`UPDATE source_cleanup_jobs SET status=?,last_error=?,updated_at=? WHERE id=?`, status, lastError, now, id)
	if err != nil {
		return err
	}
	return cleanupRowsAffectedError(result, id)
}

func sourceCleanupPaths(src Source) []SourceCleanupPath {
	return []SourceCleanupPath{
		{Path: src.Path},
		{Path: src.ProxyPath},
		{Path: src.Proxy480},
		{Path: src.StripDir, IsDir: true},
		{Path: src.WaveformPath},
	}
}

func sourcePathStrings(src Source) []string {
	paths := sourceCleanupPaths(src)
	result := make([]string, 0, len(paths))
	for _, path := range paths {
		result = append(result, path.Path)
	}
	return result
}

func sourceListPathStrings(sources []Source) []string {
	var paths []string
	for _, src := range sources {
		paths = append(paths, sourcePathStrings(src)...)
	}
	return paths
}

func sourceCleanupPathsEqual(left, right []SourceCleanupPath) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}

func (s *Store) sourcePathReadLeaseForUpdate(id int64, paths ...string) *SourcePathLease {
	allPaths := append([]string(nil), paths...)
	if current, err := s.GetSource(id); err == nil {
		for _, path := range sourceCleanupPaths(*current) {
			allPaths = append(allPaths, path.Path)
		}
	}
	return s.AcquireSourcePathRead(allPaths)
}

func (s *Store) sourcePathReadLeaseForUpdates(updates []TransferPathUpdate) *SourcePathLease {
	paths := make([]string, 0, len(updates)*2)
	seenSourceIDs := make(map[int64]struct{}, len(updates))
	for _, update := range updates {
		paths = append(paths, update.NewPath)
		if _, seen := seenSourceIDs[update.SourceID]; seen {
			continue
		}
		seenSourceIDs[update.SourceID] = struct{}{}
		if current, err := s.GetSource(update.SourceID); err == nil {
			for _, path := range sourceCleanupPaths(*current) {
				paths = append(paths, path.Path)
			}
		}
	}
	return s.AcquireSourcePathRead(paths)
}

// DeleteOrphanSourceWithCleanup 删除孤儿 Source 并在同一事务中持久化 cleanup manifest。
// 返回时数据库锁已经释放，但 batch.Lease 仍被持有，调用方必须完成 cleanup 后 Release。
func (s *Store) DeleteOrphanSourceWithCleanup(id, projectID int64) (bool, *SourceCleanupBatch, error) {
	for {
		snapshot, err := s.GetSource(id)
		if err != nil {
			return false, nil, err
		}
		if snapshot.ProjectID != projectID {
			return false, nil, nil
		}
		paths := sourceCleanupPaths(*snapshot)
		lease := s.AcquireSourcePathWrite(paths)

		s.mu.Lock()
		current, readErr := s.GetSource(id)
		if readErr != nil {
			s.mu.Unlock()
			lease.Release()
			return false, nil, readErr
		}
		if current.ProjectID != projectID || !sourceCleanupPathsEqual(paths, sourceCleanupPaths(*current)) {
			s.mu.Unlock()
			lease.Release()
			continue
		}

		tx, err := s.db.Begin()
		if err != nil {
			s.mu.Unlock()
			lease.Release()
			return false, nil, err
		}
		if err := preserveHistorySource(tx, id); err != nil {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return false, nil, err
		}
		manifest, err := insertSourceCleanupManifestTx(tx, current.ID, sourceCleanupPaths(*current))
		if err != nil {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return false, nil, err
		}
		s.invokeLifecycleTestHook("beforeOrphanSourceDelete")
		deleted, err := deleteOrphanSourceTx(tx, id, projectID)
		if err != nil || !deleted {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return false, nil, err
		}
		if err := tx.Commit(); err != nil {
			s.mu.Unlock()
			lease.Release()
			return false, nil, err
		}
		s.mu.Unlock()
		return true, &SourceCleanupBatch{Manifests: []SourceCleanupManifest{*manifest}, Lease: lease}, nil
	}
}

// DeleteProjectWithCleanup 删除项目并为全部 Source 持久化 cleanup manifest。
// 返回时数据库锁已经释放，但 batch.Lease 仍被持有，调用方必须完成 cleanup 后 Release。
func (s *Store) DeleteProjectWithCleanup(id int64) (*SourceCleanupBatch, error) {
	for {
		if _, err := s.GetProject(id); err != nil {
			return nil, err
		}
		snapshot, err := s.ListSources(id)
		if err != nil {
			return nil, err
		}
		var leasePaths []SourceCleanupPath
		for _, src := range snapshot {
			leasePaths = append(leasePaths, sourceCleanupPaths(src)...)
		}
		lease := s.AcquireSourcePathWrite(leasePaths)

		s.mu.Lock()
		if _, projectErr := s.GetProject(id); projectErr != nil {
			s.mu.Unlock()
			lease.Release()
			return nil, projectErr
		}
		current, readErr := s.ListSources(id)
		if readErr != nil {
			s.mu.Unlock()
			lease.Release()
			return nil, readErr
		}
		if !sourceListCleanupPathsEqual(snapshot, current) {
			s.mu.Unlock()
			lease.Release()
			continue
		}

		tx, err := s.db.Begin()
		if err != nil {
			s.mu.Unlock()
			lease.Release()
			return nil, err
		}
		var externalRefs int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM clips c
			JOIN sources s ON s.id=c.source_id
			WHERE s.project_id=? AND c.project_id<>?`, id, id).Scan(&externalRefs); err != nil {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return nil, fmt.Errorf("check external source references: %w", err)
		}
		if externalRefs > 0 {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return nil, ErrProjectSourceReferencedExternally
		}
		if err := preserveOtherProjectHistory(tx, id); err != nil {
			_ = tx.Rollback()
			s.mu.Unlock()
			lease.Release()
			return nil, err
		}
		manifests := make([]SourceCleanupManifest, 0, len(current))
		for _, src := range current {
			manifest, err := insertSourceCleanupManifestTx(tx, src.ID, sourceCleanupPaths(src))
			if err != nil {
				_ = tx.Rollback()
				s.mu.Unlock()
				lease.Release()
				return nil, err
			}
			manifests = append(manifests, *manifest)
		}
		for _, statement := range []struct {
			query string
			args  []any
		}{
			{query: "DELETE FROM clips WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM sources WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM exports WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM snaps WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM markers WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM user_actions WHERE project_id=?", args: []any{id}},
			{query: "DELETE FROM projects WHERE id=?", args: []any{id}},
		} {
			if _, err := tx.Exec(statement.query, statement.args...); err != nil {
				_ = tx.Rollback()
				s.mu.Unlock()
				lease.Release()
				return nil, err
			}
		}
		if err := tx.Commit(); err != nil {
			s.mu.Unlock()
			lease.Release()
			return nil, err
		}
		s.mu.Unlock()
		return &SourceCleanupBatch{Manifests: manifests, Lease: lease}, nil
	}
}

func sourceListCleanupPathsEqual(left, right []Source) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i].ID != right[i].ID || !sourceCleanupPathsEqual(sourceCleanupPaths(left[i]), sourceCleanupPaths(right[i])) {
			return false
		}
	}
	return true
}

func cleanupRowsAffectedError(result sql.Result, id int64) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows != 1 {
		return fmt.Errorf("source cleanup manifest %d not found", id)
	}
	return nil
}

func scanSourceCleanupManifest(scanner interface{ Scan(...any) error }) (*SourceCleanupManifest, error) {
	var manifest SourceCleanupManifest
	var pathsJSON string
	if err := scanner.Scan(&manifest.ID, &manifest.SourceID, &pathsJSON, &manifest.Status, &manifest.Attempts,
		&manifest.LastError, &manifest.CreatedAt, &manifest.UpdatedAt); err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(pathsJSON), &manifest.Paths); err != nil {
		return nil, fmt.Errorf("decode cleanup manifest %d: %w", manifest.ID, err)
	}
	return &manifest, nil
}

// ExportFileReferenced 检查在删除项目或导出记录后仍存在的受管导出引用。
func (s *Store) ExportFileReferenced(file string) (bool, error) {
	var exists bool
	err := s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM exports WHERE file=?)", file).Scan(&exists)
	return exists, err
}
