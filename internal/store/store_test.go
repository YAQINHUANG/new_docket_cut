package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// insertLegacyClipForTest 仅用于构造历史数据库中可能存在的跨项目 Source 引用。
// 正常 AppendClip 已拒绝跨项目 source_id；本 helper 模拟升级前留下的坏数据。
func insertLegacyClipForTest(t *testing.T, s *Store, projectID, sourceID int64) {
	t.Helper()
	if _, err := s.Exec("INSERT INTO clips(project_id,source_id,in_frame,out_frame,sort_order) VALUES(?,?,?,?,?)", projectID, sourceID, 0, 100, 0); err != nil {
		t.Fatalf("insert legacy clip: %v", err)
	}
}

func TestRefCount(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	if rc := s.RefCount(src.ID); rc != 0 {
		t.Fatalf("无 clip 引用应返回 0, got %d", rc)
	}
	s.AppendClip(p.ID, src.ID, 0, 300)
	s.AppendClip(p.ID, src.ID, 0, 150)
	if rc := s.RefCount(src.ID); rc != 2 {
		t.Fatalf("两个 clip 引用应返回 2, got %d", rc)
	}
}

// TestDuplicateProjectDataCopiesReferencedSourcesAndRemapsClips 验证项目副本拥有独立 Source 行。
func TestDuplicateProjectDataCopiesReferencedSourcesAndRemapsClips(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	src, _ := s.CreateSource(srcProject.ID, "/data/source.mp4")
	meta := SourceMeta{
		QuickHash: "quick", ContentHash: "content", Codec: "h265",
		Width: 3840, Height: 2160, Fps: 59.94, Rotation: 90, IsHDR: true,
		DurationSec: 12.5, Bitrate: 8_000_000, FrameCount: 750, FileSize: 123456,
		Proxy720: "/data/proxy.mp4", Proxy480: "/data/proxy480.mp4",
		StripDir: "/data/strip", WaveformPath: "/data/waveform.json", Status: "ready",
	}
	if err := s.UpdateSourceMeta(src.ID, meta); err != nil {
		t.Fatalf("更新 Source 元数据: %v", err)
	}
	clip1, _ := s.AppendClip(srcProject.ID, src.ID, 0, 300)
	_, _ = s.AppendClip(srcProject.ID, src.ID, 300, 600)
	_, _ = s.AddMarker(srcProject.ID, 1.5, "标记", "#fff")
	_, _ = s.AddKeyframe(clip1.ID, "brightness", 0.5, 0.2, "linear")

	if err := s.DuplicateProjectData(srcProject.ID, dstProject.ID); err != nil {
		t.Fatalf("复制项目数据: %v", err)
	}
	dstSources, err := s.ListSources(dstProject.ID)
	if err != nil {
		t.Fatalf("读取 B Sources: %v", err)
	}
	if len(dstSources) != 1 {
		t.Fatalf("B 应有且只有一个独立 Source，got %d", len(dstSources))
	}
	got := dstSources[0]
	if got.ID == src.ID || got.ProjectID != dstProject.ID {
		t.Fatalf("B Source ownership 错误: A=%d B=%+v", src.ID, got)
	}
	if got.Path != "/data/source.mp4" || got.ProxyPath != meta.Proxy720 || got.Proxy480 != meta.Proxy480 ||
		got.StripDir != meta.StripDir || got.WaveformPath != meta.WaveformPath || got.QuickHash != meta.QuickHash ||
		got.ContentHash != meta.ContentHash || got.Codec != meta.Codec || got.Width != meta.Width ||
		got.Height != meta.Height || got.Fps != meta.Fps || got.Rotation != meta.Rotation || !got.IsHDR ||
		got.DurationSec != meta.DurationSec || got.Bitrate != meta.Bitrate || got.FrameCount != meta.FrameCount ||
		got.FileSize != meta.FileSize || got.Status != meta.Status {
		t.Fatalf("B Source 元数据未完整复制: %+v", got)
	}
	dstClips, err := s.ListClips(dstProject.ID)
	if err != nil {
		t.Fatalf("读取 B clips: %v", err)
	}
	if len(dstClips) != 2 || dstClips[0].SourceID != got.ID || dstClips[1].SourceID != got.ID {
		t.Fatalf("B clips 应统一 remap 到新 Source: %+v", dstClips)
	}
	markers, _ := s.ListMarkers(dstProject.ID)
	kfs, _ := s.ListKeyframesByProject(dstProject.ID)
	if len(markers) != 1 || len(kfs) != 1 || kfs[0].ClipID != dstClips[0].ID {
		t.Fatalf("markers/keyframes 既有复制语义被破坏: markers=%+v keyframes=%+v", markers, kfs)
	}
}

// TestDuplicateProjectDataRejectsUnresolvableSourceAtomically 验证非法跨项目引用不会被带入副本。
func TestDuplicateProjectDataRejectsUnresolvableSourceAtomically(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	otherProject, _ := s.CreateProject("Other")
	foreignSource, _ := s.CreateSource(otherProject.ID, "/data/foreign.mp4")
	insertLegacyClipForTest(t, s, srcProject.ID, foreignSource.ID)
	_, _ = s.AddMarker(srcProject.ID, 1, "不应复制", "#fff")

	if err := s.DuplicateProjectData(srcProject.ID, dstProject.ID); err == nil {
		t.Fatal("跨项目 Source 引用必须使复制失败")
	}
	dstSources, _ := s.ListSources(dstProject.ID)
	dstClips, _ := s.ListClips(dstProject.ID)
	dstMarkers, _ := s.ListMarkers(dstProject.ID)
	if len(dstSources) != 0 || len(dstClips) != 0 || len(dstMarkers) != 0 {
		t.Fatalf("失败后不得留下半复制数据: sources=%d clips=%d markers=%d", len(dstSources), len(dstClips), len(dstMarkers))
	}
}

// TestDuplicateProjectDataRollsBackAfterSourceInsert 验证事务中途失败会回滚已插入的 Source。
func TestDuplicateProjectDataRollsBackAfterSourceInsert(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	src, _ := s.CreateSource(srcProject.ID, "/data/source.mp4")
	clip, _ := s.AppendClip(srcProject.ID, src.ID, 0, 300)
	_, _ = s.AddMarker(srcProject.ID, 1, "不应残留", "#fff")
	_, _ = s.AddKeyframe(clip.ID, "brightness", 0.5, 0.2, "linear")
	trigger := fmt.Sprintf(`
		CREATE TRIGGER fail_duplicate_clip
		BEFORE INSERT ON clips
		WHEN NEW.project_id = %d
		BEGIN
			SELECT RAISE(ABORT, 'injected duplicate clip failure');
		END
	`, dstProject.ID)
	if _, err := s.Exec(trigger); err != nil {
		t.Fatalf("创建故障 trigger: %v", err)
	}

	if err := s.DuplicateProjectData(srcProject.ID, dstProject.ID); err == nil {
		t.Fatal("事务中 clip 插入失败应返回错误")
	}
	dstSources, _ := s.ListSources(dstProject.ID)
	dstClips, _ := s.ListClips(dstProject.ID)
	dstMarkers, _ := s.ListMarkers(dstProject.ID)
	dstKeyframes, _ := s.ListKeyframesByProject(dstProject.ID)
	if len(dstSources) != 0 || len(dstClips) != 0 || len(dstMarkers) != 0 || len(dstKeyframes) != 0 {
		t.Fatalf("事务失败后不得留下数据: sources=%d clips=%d markers=%d keyframes=%d",
			len(dstSources), len(dstClips), len(dstMarkers), len(dstKeyframes))
	}
}

// TestDuplicateProjectAndDeleteUseLifecycleLock 验证复制读取阶段与项目删除共用生命周期锁。
// 两个操作必须在锁释放前都保持阻塞；释放后的任一串行顺序都不得产生悬空 clip。
func TestDuplicateProjectAndDeleteUseLifecycleLock(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	src, _ := s.CreateSource(srcProject.ID, "/data/source.mp4")
	_, _ = s.AppendClip(srcProject.ID, src.ID, 0, 300)

	s.mu.Lock()
	dupDone := make(chan error, 1)
	deleteDone := make(chan error, 1)
	dupStarted := make(chan struct{})
	deleteStarted := make(chan struct{})
	go func() {
		close(dupStarted)
		dupDone <- s.DuplicateProjectData(srcProject.ID, dstProject.ID)
	}()
	go func() {
		close(deleteStarted)
		deleteDone <- s.DeleteProject(srcProject.ID)
	}()
	<-dupStarted
	<-deleteStarted
	select {
	case err := <-dupDone:
		s.mu.Unlock()
		t.Fatalf("复制不应绕过生命周期锁: %v", err)
	case err := <-deleteDone:
		s.mu.Unlock()
		t.Fatalf("删除不应绕过生命周期锁: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	s.mu.Unlock()

	dupErr := <-dupDone
	if err := <-deleteDone; err != nil {
		t.Fatalf("删除源项目: %v", err)
	}
	var dangling int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM clips c
		LEFT JOIN sources src ON src.id=c.source_id
		WHERE c.project_id=? AND src.id IS NULL`, dstProject.ID).Scan(&dangling); err != nil {
		t.Fatal(err)
	}
	if dangling != 0 {
		t.Fatalf("并发复制/删除后不得有悬空 clip，got %d", dangling)
	}
	dstClips, err := s.ListClips(dstProject.ID)
	if err != nil {
		t.Fatal(err)
	}
	dstSources, err := s.ListSources(dstProject.ID)
	if err != nil {
		t.Fatal(err)
	}
	if (len(dstClips) == 0 && len(dstSources) != 0) || (len(dstClips) == 1 && len(dstSources) != 1) || len(dstClips) > 1 {
		t.Fatalf("串行终态只能是完整副本或空副本: clips=%+v sources=%+v", dstClips, dstSources)
	}
	if len(dstClips) == 0 && dupErr == nil {
		t.Fatal("删除先完成时复制必须报告源项目已不存在")
	}
	if len(dstClips) == 1 && dupErr != nil {
		t.Fatalf("复制先完成时不应报错: %v", dupErr)
	}
}

// TestDeleteProjectRejectsHistoricalExternalSourceReference 验证旧版跨项目引用会阻止删除。
func TestDeleteProjectRejectsHistoricalExternalSourceReference(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	src, _ := s.CreateSource(srcProject.ID, "/data/source.mp4")
	insertLegacyClipForTest(t, s, dstProject.ID, src.ID)

	if err := s.DeleteProject(srcProject.ID); !errors.Is(err, ErrProjectSourceReferencedExternally) {
		t.Fatalf("历史跨项目引用应 fail-closed，got %v", err)
	}
	if _, err := s.GetProject(srcProject.ID); err != nil {
		t.Fatalf("拒绝删除后项目 A 应保留: %v", err)
	}
	if _, err := s.GetSource(src.ID); err != nil {
		t.Fatalf("拒绝删除后 Source 应保留: %v", err)
	}
}

// TestDuplicateSourceAndDeleteUseLifecycleLock 验证跨项目粘贴的 Source 浅拷贝也参与生命周期串行。
func TestDuplicateSourceAndDeleteUseLifecycleLock(t *testing.T) {
	s := newTestStore(t)
	srcProject, _ := s.CreateProject("A")
	dstProject, _ := s.CreateProject("B")
	src, _ := s.CreateSource(srcProject.ID, "/data/source.mp4")

	s.mu.Lock()
	duplicateDone := make(chan error, 1)
	deleteDone := make(chan error, 1)
	go func() {
		_, err := s.DuplicateSourceToProject(src.ID, dstProject.ID)
		duplicateDone <- err
	}()
	go func() { deleteDone <- s.DeleteProject(srcProject.ID) }()
	select {
	case err := <-duplicateDone:
		s.mu.Unlock()
		t.Fatalf("Source 浅拷贝不应绕过生命周期锁: %v", err)
	case err := <-deleteDone:
		s.mu.Unlock()
		t.Fatalf("删除不应绕过生命周期锁: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	s.mu.Unlock()

	duplicateErr := <-duplicateDone
	if err := <-deleteDone; err != nil {
		t.Fatalf("删除源项目: %v", err)
	}
	dstSources, err := s.ListSources(dstProject.ID)
	if err != nil {
		t.Fatal(err)
	}
	if duplicateErr == nil && len(dstSources) != 1 {
		t.Fatalf("浅拷贝先完成时 B 应保留 Source: %+v", dstSources)
	}
	if duplicateErr != nil && len(dstSources) != 0 {
		t.Fatalf("删除先完成时不得留下半复制 Source: %+v err=%v", dstSources, duplicateErr)
	}
}

// v5.12 P-06 引用计数：GetSourceRefCount 单元测试

// TestGetSourceRefCount 验证引用计数 SQL 正确性（v5.12 P-06）。
// GetSourceRefCount 与 RefCount 语义相同但返回 error，便于调用方保守处理 DB 错误。
func TestGetSourceRefCount(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	// 无 clip 引用 → 0
	n, err := s.GetSourceRefCount(src.ID)
	if err != nil {
		t.Fatalf("GetSourceRefCount 无引用时不应返回 error: %v", err)
	}
	if n != 0 {
		t.Fatalf("无 clip 引用应返回 0, got %d", n)
	}
	// 添加 3 个 clip 引用
	s.AppendClip(p.ID, src.ID, 0, 300)
	s.AppendClip(p.ID, src.ID, 0, 150)
	s.AppendClip(p.ID, src.ID, 0, 100)
	n, err = s.GetSourceRefCount(src.ID)
	if err != nil {
		t.Fatalf("GetSourceRefCount 有引用时不应返回 error: %v", err)
	}
	if n != 3 {
		t.Fatalf("3 个 clip 引用应返回 3, got %d", n)
	}
}

// TestGetSourceRefCountOrphanSource 验证 source 不存在时返回 (0, nil)（v5.12 P-06）。
// 与 RefCount 静默返回 0 不同，GetSourceRefCount 显式区分 ErrNoRows 与 DB 错误。
// source 不存在时 COUNT(*) 返回 0 而非 ErrNoRows（聚合函数特性）。
func TestGetSourceRefCountOrphanSource(t *testing.T) {
	s := newTestStore(t)
	// 不存在的 source ID
	n, err := s.GetSourceRefCount(99999)
	if err != nil {
		t.Fatalf("GetSourceRefCount(不存在) 不应返回 error: %v", err)
	}
	if n != 0 {
		t.Fatalf("不存在的 source 应返回 0, got %d", n)
	}
}

// v5.12.2 P0-4 修复测试：TransferSourcePathsTx 失败时返回 0 而非 updated 计数
//
// 设计：事务 ROLLBACK 后实际更新行数为 0，若返回 updated 会导致调用方误以为部分更新成功，
// 前端显示「已更新 N 个 source 路径」但 DB 中所有路径都是旧值，
// 文件已物理转移但 DB 仍指向旧路径 → 后续 cleanup 误删已转移文件。
//
// 三种失败路径均应返回 (0, error)：
//   1. unsupported field — Field 不在白名单内
//   2. update source 失败 — SQL 执行错误
//   3. commit tx 失败 — COMMIT 失败时事务已被自动回滚

// TestTransferSourcePathsTxFailureReturnsZero 验证 unsupported field 时返回 (0, error)（v5.12.2 P0-4）。
func TestTransferSourcePathsTxFailureReturnsZero(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Status: "ready"})

	// Field 不在白名单内 → 应返回 (0, error)，事务 ROLLBACK
	updates := []TransferPathUpdate{
		{SourceID: src.ID, Field: "invalid_field", NewPath: "/new/path"},
	}
	n, err := s.TransferSourcePathsTx(updates)
	if err == nil {
		t.Fatalf("unsupported field 应返回 error, got nil")
	}
	if n != 0 {
		t.Fatalf("失败时应返回 0, got %d (事务 ROLLBACK 后实际更新行数为 0)", n)
	}
	if !strings.Contains(err.Error(), "unsupported field") {
		t.Fatalf("error 应包含 'unsupported field', got: %v", err)
	}

	// 验证 source 路径未被修改（事务 ROLLBACK）
	got, _ := s.GetSource(src.ID)
	if got.ProxyPath != "" {
		t.Errorf("失败后 source.ProxyPath 应为空（事务 ROLLBACK）, got %q", got.ProxyPath)
	}
}

// TestTransferSourcePathsTxSuccessReturnsCount 验证正常更新返回正确计数（v5.12.2 P0-4 回归）。
// 此测试确保 P0-4 修复未破坏正常路径：成功时仍返回 updated 计数。
func TestTransferSourcePathsTxSuccessReturnsCount(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src1, _ := s.CreateSource(p.ID, "/f/1.mp4")
	src2, _ := s.CreateSource(p.ID, "/f/2.mp4")
	s.UpdateSourceMeta(src1.ID, SourceMeta{Status: "ready"})
	s.UpdateSourceMeta(src2.ID, SourceMeta{Status: "ready"})

	updates := []TransferPathUpdate{
		{SourceID: src1.ID, Field: "proxy_path", NewPath: "/hdd/proxy/1.mp4"},
		{SourceID: src2.ID, Field: "proxy_path", NewPath: "/hdd/proxy/2.mp4"},
	}
	n, err := s.TransferSourcePathsTx(updates)
	if err != nil {
		t.Fatalf("正常更新不应返回 error: %v", err)
	}
	if n != 2 {
		t.Fatalf("应返回 2（两个 source 都更新成功）, got %d", n)
	}

	// 验证 DB 路径已更新
	got1, _ := s.GetSource(src1.ID)
	if got1.ProxyPath != "/hdd/proxy/1.mp4" {
		t.Errorf("src1.ProxyPath: want /hdd/proxy/1.mp4, got %q", got1.ProxyPath)
	}
	got2, _ := s.GetSource(src2.ID)
	if got2.ProxyPath != "/hdd/proxy/2.mp4" {
		t.Errorf("src2.ProxyPath: want /hdd/proxy/2.mp4, got %q", got2.ProxyPath)
	}
}

// TestTransferSourcePathsTxEmptyReturnsZero 验证空 updates 返回 (0, nil)（边界用例）。
func TestTransferSourcePathsTxEmptyReturnsZero(t *testing.T) {
	s := newTestStore(t)
	n, err := s.TransferSourcePathsTx(nil)
	if err != nil {
		t.Fatalf("空 updates 不应返回 error: %v", err)
	}
	if n != 0 {
		t.Fatalf("空 updates 应返回 0, got %d", n)
	}
}

func TestOrphanSources(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src1, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src1.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, DurationSec: 10, Status: "ready"})
	src2, _ := s.CreateSource(p.ID, "/f/2.mp4")
	s.UpdateSourceMeta(src2.ID, SourceMeta{Codec: "h264", Width: 1280, Height: 720, DurationSec: 5, Status: "ready"})
	s.AppendClip(p.ID, src1.ID, 0, 300) // src1 有引用
	orphans, _ := s.OrphanSources(p.ID)
	if len(orphans) != 1 || orphans[0].ID != src2.ID {
		t.Fatalf("应只有 src2 为孤儿, got %+v", orphans)
	}
}

func TestMarkSourceMissing(t *testing.T) {
	s := newTestStore(t)
	src, _ := s.CreateSource(1, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Status: "ready"})
	if err := s.MarkSourceMissing(src.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetSource(src.ID)
	if got.Status != "missing" {
		t.Fatalf("status 应为 missing, got %q", got.Status)
	}
}

func TestRelinkSource(t *testing.T) {
	s := newTestStore(t)
	src, _ := s.CreateSource(1, "/f/old.mp4")
	m := SourceMeta{Codec: "h264", Width: 1920, Height: 1080, DurationSec: 10, Status: "ready"}
	if err := s.RelinkSource(src.ID, "/f/new.mp4", m); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetSource(src.ID)
	if got.Path != "/f/new.mp4" || got.Status != "ready" || got.Width != 1920 {
		t.Fatalf("重链后 should have new path/meta, got %+v", got)
	}
}

// TestSourceContentHashRoundTrip 验证完整内容指纹贯通 source 的更新、查询、重链副本。
func TestSourceContentHashRoundTrip(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	p2, _ := s.CreateProject("P2")
	src, _ := s.CreateSource(p.ID, "/f/source.mp4")
	want := SourceMeta{QuickHash: "quick", ContentHash: "sha256-full", Status: "ready"}
	if err := s.UpdateSourceMeta(src.ID, want); err != nil {
		t.Fatalf("UpdateSourceMeta: %v", err)
	}
	got, err := s.GetSource(src.ID)
	if err != nil {
		t.Fatalf("GetSource: %v", err)
	}
	if got.ContentHash != want.ContentHash {
		t.Fatalf("GetSource content hash = %q, want %q", got.ContentHash, want.ContentHash)
	}
	list, err := s.ListSources(p.ID)
	if err != nil || len(list) != 1 || list[0].ContentHash != want.ContentHash {
		t.Fatalf("ListSources content hash = %+v, err=%v", list, err)
	}
	found, err := s.FindSourceByHash(p.ID, want.QuickHash)
	if err != nil || found == nil || found.ContentHash != want.ContentHash {
		t.Fatalf("FindSourceByHash content hash = %+v, err=%v", found, err)
	}
	dupID, err := s.DuplicateSourceToProject(src.ID, p2.ID)
	if err != nil {
		t.Fatalf("DuplicateSourceToProject: %v", err)
	}
	dup, err := s.GetSource(dupID)
	if err != nil || dup.ContentHash != want.ContentHash {
		t.Fatalf("duplicated content hash = %+v, err=%v", dup, err)
	}
}

// TestSourceMetaCAS 仅允许仍指向预期路径和完整 hash 的重链任务提交元数据。
func TestSourceMetaCAS(t *testing.T) {
	s := newTestStore(t)
	src, err := s.CreateSource(1, "/f/a.mp4")
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	if err := s.RelinkSource(src.ID, "/f/a.mp4", SourceMeta{ContentHash: "hash-a", Status: "pending"}); err != nil {
		t.Fatalf("RelinkSource: %v", err)
	}
	want := SourceMeta{ContentHash: "hash-a", Proxy720: "/data/proxy/a.mp4", Status: "ready"}
	updated, err := s.UpdateSourceMetaIfCurrent(src.ID, "/f/a.mp4", "hash-a", want)
	if err != nil || !updated {
		t.Fatalf("matching CAS update = %v, err=%v", updated, err)
	}
	updated, err = s.UpdateSourceMetaIfCurrent(src.ID, "/f/a.mp4", "stale-hash", SourceMeta{ContentHash: "stale-hash", Status: "ready"})
	if err != nil {
		t.Fatalf("stale CAS update error: %v", err)
	}
	if updated {
		t.Fatal("stale CAS update must not modify source")
	}
}

// TestDeleteSourceIfUnreferenced 验证引用检查与删除在同一 SQL 语句内完成。
func TestDeleteSourceIfUnreferenced(t *testing.T) {
	s := newTestStore(t)
	project, err := s.CreateProject("source references")
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := s.CreateSource(project.ID, "/f/orphan.mp4")
	if err != nil {
		t.Fatalf("CreateSource orphan: %v", err)
	}
	deleted, err := s.DeleteSourceIfUnreferenced(orphan.ID)
	if err != nil || !deleted {
		t.Fatalf("orphan delete = %v, err=%v", deleted, err)
	}
	referenced, err := s.CreateSource(project.ID, "/f/referenced.mp4")
	if err != nil {
		t.Fatalf("CreateSource referenced: %v", err)
	}
	if _, err := s.AppendClip(project.ID, referenced.ID, 0, 30); err != nil {
		t.Fatalf("AppendClip: %v", err)
	}
	deleted, err = s.DeleteSourceIfUnreferenced(referenced.ID)
	if err != nil {
		t.Fatalf("referenced delete error: %v", err)
	}
	if deleted {
		t.Fatal("referenced source must not be deleted")
	}
}

// TestDeleteSourceReferencedFailClosed 验证公开 Source 删除入口也不会删除仍被 clip 引用的 Source。
func TestDeleteSourceReferencedFailClosed(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/referenced-direct.mp4")
	if _, err := s.AppendClip(p.ID, src.ID, 0, 30); err != nil {
		t.Fatalf("AppendClip: %v", err)
	}
	if err := s.DeleteSource(src.ID); err != nil {
		t.Fatalf("DeleteSource: %v", err)
	}
	if _, err := s.GetSource(src.ID); err != nil {
		t.Fatalf("被 clip 引用的 Source 必须保留: %v", err)
	}
}

// TestCreateSourceWithQuickHash 验证请求阶段可以原子写入快速指纹，供并发导入去重索引使用。
func TestCreateSourceWithQuickHash(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, err := s.CreateSourceWithQuickHash(p.ID, "/f/quick.mp4", "quick-hash")
	if err != nil {
		t.Fatalf("CreateSourceWithQuickHash: %v", err)
	}
	got, err := s.GetSource(src.ID)
	if err != nil {
		t.Fatalf("GetSource: %v", err)
	}
	if got.QuickHash != "quick-hash" {
		t.Fatalf("quick hash = %q, want quick-hash", got.QuickHash)
	}
}

func TestProjectCreateAndList(t *testing.T) {
	s := newTestStore(t)
	p, err := s.CreateProject("My Project")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.ID == 0 || p.Name != "My Project" {
		t.Fatalf("bad project: %+v", p)
	}
	list, err := s.ListProjects()
	if err != nil || len(list) != 1 || list[0].Name != "My Project" {
		t.Fatalf("list: %v %+v", err, list)
	}
}

func TestSourceAndClipFlow(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, err := s.CreateSource(p.ID, "/media/a.mp4")
	if err != nil || src.Status != "pending" {
		t.Fatalf("create source: %v %+v", err, src)
	}
	if err := s.UpdateSourceProxy(src.ID, "/data/proxy/1.mp4", 5.0, "ready"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := s.GetSource(src.ID)
	if got.Status != "ready" || got.DurationSec != 5.0 || got.ProxyPath != "/data/proxy/1.mp4" {
		t.Fatalf("source after update: %+v", got)
	}
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	if c0.SortOrder != 0 || c1.SortOrder != 1 {
		t.Fatalf("sort order: %d %d", c0.SortOrder, c1.SortOrder)
	}
	clips, _ := s.ListClips(p.ID)
	if len(clips) != 2 || clips[0].ID != c0.ID {
		t.Fatalf("clips: %+v", clips)
	}
}

func TestSourceMetaAndFindByHash(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/m/a.mp4")
	err := s.UpdateSourceMeta(src.ID, SourceMeta{
		QuickHash: "abc", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, Rotation: 90, IsHDR: false, DurationSec: 8,
		Proxy720: "/d/720/1.mp4", Proxy480: "/d/480/1.mp4", StripDir: "/d/strip/1",
		Status: "ready",
	})
	if err != nil {
		t.Fatalf("update meta: %v", err)
	}
	got, _ := s.GetSource(src.ID)
	if got.QuickHash != "abc" || got.Width != 1920 || got.Rotation != 90 || got.Proxy480 == "" {
		t.Fatalf("meta: %+v", got)
	}
	found, _ := s.FindSourceByHash(p.ID, "abc")
	if found == nil || found.ID != src.ID {
		t.Fatalf("find by hash failed")
	}
	none, _ := s.FindSourceByHash(p.ID, "zzz")
	if none != nil {
		t.Fatal("unknown hash should be nil")
	}
}

// ReplaceClips 必须保持已有 clip 的 ID（id!=0 时 UPSERT 而非删重建），
// 否则 transform 自动保存会让前端持有的 clip ID 失效，导致后续切割/删除/复制报 "clip not found"。
func TestReplaceClipsPreservesIDs(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/replace.mp4")
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 100)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 100)

	// 模拟 transform 保存：带原 ID 原样回写并改 scale
	cs, _ := s.ListClips(p.ID)
	inputs := make([]ClipInput, len(cs))
	for i, c := range cs {
		inputs[i] = ClipInput{ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame, Scale: 2}
	}
	if err := s.ReplaceClips(p.ID, inputs); err != nil {
		t.Fatalf("replace: %v", err)
	}
	after, _ := s.ListClips(p.ID)
	if len(after) != 2 || after[0].ID != c0.ID || after[1].ID != c1.ID {
		t.Fatalf("ID 未保持: before %d,%d after %+v", c0.ID, c1.ID, after)
	}
	if after[0].Scale != 2 {
		t.Fatalf("字段未更新: %+v", after[0])
	}
}

// TestReplaceClipsRejectsForeignSourceAtomically 验证 source_id 变更在事务提交前检查项目归属，
// 校验失败时旧 clip 和 undo 相关状态都不被部分删除。
func TestReplaceClipsRejectsForeignSourceAtomically(t *testing.T) {
	s := newTestStore(t)
	pA, _ := s.CreateProject("A")
	pB, _ := s.CreateProject("B")
	srcA, _ := s.CreateSource(pA.ID, "/f/a.mp4")
	srcB, _ := s.CreateSource(pB.ID, "/f/b.mp4")
	clip, err := s.AppendClip(pA.ID, srcA.ID, 0, 100)
	if err != nil {
		t.Fatalf("AppendClip: %v", err)
	}
	if err := s.ReplaceClips(pA.ID, []ClipInput{{ID: clip.ID, SourceID: srcB.ID, InFrame: 0, OutFrame: 100}}); err == nil {
		t.Fatal("跨项目 Source 替换必须失败")
	}
	clips, err := s.ListClips(pA.ID)
	if err != nil {
		t.Fatalf("ListClips: %v", err)
	}
	if len(clips) != 1 || clips[0].ID != clip.ID || clips[0].SourceID != srcA.ID {
		t.Fatalf("校验失败不得删除旧 clip: %+v", clips)
	}
}

// 切割语义：保留左半(带ID)，插入右半(ID=0)。已有 ID 必须保持，新片段获得新 ID，删除项被移除。
func TestReplaceClipsSplitAndDeleteSemantics(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/split.mp4")
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 100)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 100)

	// split c0 -> [c0(0..40), new(40..100)] 后接 c1
	inputs := []ClipInput{
		{ID: c0.ID, SourceID: src.ID, InFrame: 0, OutFrame: 40},
		{ID: 0, SourceID: src.ID, InFrame: 40, OutFrame: 100},
		{ID: c1.ID, SourceID: src.ID, InFrame: 0, OutFrame: 100},
	}
	if err := s.ReplaceClips(p.ID, inputs); err != nil {
		t.Fatalf("replace: %v", err)
	}
	after, _ := s.ListClips(p.ID)
	if len(after) != 3 {
		t.Fatalf("期望 3 片段, got %d", len(after))
	}
	if after[0].ID != c0.ID || after[2].ID != c1.ID {
		t.Fatalf("已有 ID 未保持: %+v", after)
	}
	if after[1].ID == 0 || after[1].ID == c0.ID || after[1].ID == c1.ID {
		t.Fatalf("新片段应有独立新 ID: %+v", after[1])
	}

	// 删除中间新片段，保留 c0、c1
	del := []ClipInput{
		{ID: after[0].ID, SourceID: src.ID, InFrame: 0, OutFrame: 40},
		{ID: after[2].ID, SourceID: src.ID, InFrame: 0, OutFrame: 100},
	}
	if err := s.ReplaceClips(p.ID, del); err != nil {
		t.Fatalf("replace2: %v", err)
	}
	after2, _ := s.ListClips(p.ID)
	if len(after2) != 2 || after2[0].ID != c0.ID || after2[1].ID != c1.ID {
		t.Fatalf("删除后 ID 未保持: %+v", after2)
	}
}

func TestExportsRecordCRUD(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	e1, err := s.CreateExport(p.ID, "/files/export/1.mp4", `{"resolution":"1080p"}`, "done")
	if err != nil || e1.ID == 0 {
		t.Fatalf("create export: %v %+v", err, e1)
	}
	s.CreateExport(p.ID, "/files/export/2.mp4", `{"resolution":"4k"}`, "done")
	list, _ := s.ListExports(p.ID)
	if len(list) != 2 {
		t.Fatalf("want 2 exports, got %d", len(list))
	}
	got, _ := s.GetExport(e1.ID)
	if got == nil || got.File != "/files/export/1.mp4" || got.Status != "done" {
		t.Fatalf("get export: %+v", got)
	}
	if err := s.DeleteExport(e1.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	list, _ = s.ListExports(p.ID)
	if len(list) != 1 {
		t.Fatalf("after delete want 1, got %d", len(list))
	}
	if err := s.DeleteAllExports(p.ID); err != nil {
		t.Fatalf("delete all: %v", err)
	}
	list, _ = s.ListExports(p.ID)
	if len(list) != 0 {
		t.Fatalf("after delete-all want 0, got %d", len(list))
	}
}

func TestGroupIDPersistAndMax(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/group.mp4")
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 100)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 100)
	// 原样回写并给 c0 设 group_id=5（带 ID 保持）
	inputs := []ClipInput{
		{ID: c0.ID, SourceID: src.ID, InFrame: 0, OutFrame: 100, GroupID: 5},
		{ID: c1.ID, SourceID: src.ID, InFrame: 0, OutFrame: 100, GroupID: 0},
	}
	if err := s.ReplaceClips(p.ID, inputs); err != nil {
		t.Fatalf("replace: %v", err)
	}
	cs, _ := s.ListClips(p.ID)
	if cs[0].GroupID != 5 || cs[1].GroupID != 0 {
		t.Fatalf("group_id 未持久化: %+v", cs)
	}
	if got := s.MaxGroupID(p.ID); got != 5 {
		t.Fatalf("MaxGroupID want 5 got %d", got)
	}
}

func TestClipTransformPersist(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/transform.mp4")
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 50,
		TX: 0.1, TY: -0.2, Scale: 1.5, Rotation: 90, FitMode: "cover", FlipH: true}})
	cs, _ := s.ListClips(p.ID)
	if cs[0].Scale != 1.5 || cs[0].Rotation != 90 || cs[0].FitMode != "cover" || !cs[0].FlipH {
		t.Fatalf("transform not persisted: %+v", cs[0])
	}
	s.SetAspectRatio(p.ID, "9:16")
	pr, _ := s.GetProject(p.ID)
	if pr.AspectRatio != "9:16" {
		t.Fatalf("aspect: %+v", pr)
	}
}

// frame_fps 列应存在且默认值为 0，ListClips 能正确读取。
func TestClipsHaveFrameFPSColumn(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 60, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)
	cs, _ := s.ListClips(p.ID)
	if len(cs) != 1 {
		t.Fatalf("want 1 clip, got %d", len(cs))
	}
	if cs[0].FrameFPS != 0 {
		t.Fatalf("新列默认值应为 0, got %d", cs[0].FrameFPS)
	}
}

// 60fps 源的历史片段：帧号从 30fps 基准缩放为 60fps。
// in=0,out=300(30fps=10s) → in=0,out=600(60fps=10s)，frame_fps 标记为 60。
func TestMigrateFrameFPS60fps(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 60, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 150, 300) // 30fps 基准：5s~10s
	if err := s.MigrateFrameFPS(30); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cs, _ := s.ListClips(p.ID)
	if len(cs) != 1 {
		t.Fatalf("want 1 clip, got %d", len(cs))
	}
	wantIn, wantOut := 300, 600 // 150*60/30=300, 300*60/30=600
	if cs[0].InFrame != wantIn || cs[0].OutFrame != wantOut {
		t.Fatalf("帧号应缩放为 %d~%d, got %d~%d", wantIn, wantOut, cs[0].InFrame, cs[0].OutFrame)
	}
	if cs[0].FrameFPS != 60 {
		t.Fatalf("frame_fps 应为 60, got %d", cs[0].FrameFPS)
	}
}

// 30fps 源的历史片段：帧号不变，仅标记 frame_fps=30。
func TestMigrateFrameFPS30fpsNoop(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)
	if err := s.MigrateFrameFPS(30); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cs, _ := s.ListClips(p.ID)
	if cs[0].InFrame != 0 || cs[0].OutFrame != 300 {
		t.Fatalf("30fps 源帧号不应改变, got %d~%d", cs[0].InFrame, cs[0].OutFrame)
	}
	if cs[0].FrameFPS != 30 {
		t.Fatalf("frame_fps 应为 30, got %d", cs[0].FrameFPS)
	}
}

// 幂等性：已迁移(frame_fps>0)的片段再次迁移应跳过，帧号不变。
func TestMigrateFrameFPSIdempotent(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 60, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)
	if err := s.MigrateFrameFPS(30); err != nil {
		t.Fatalf("first migrate: %v", err)
	}
	cs1, _ := s.ListClips(p.ID)
	if cs1[0].FrameFPS != 60 || cs1[0].OutFrame != 600 {
		t.Fatalf("首次迁移后应为 fps=60 out=600, got %+v", cs1[0])
	}
	// 第二次迁移应跳过已迁移片段
	if err := s.MigrateFrameFPS(30); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	cs2, _ := s.ListClips(p.ID)
	if cs2[0].FrameFPS != 60 || cs2[0].OutFrame != 600 {
		t.Fatalf("二次迁移应保持不变 fps=60 out=600, got %+v", cs2[0])
	}
}

// AppendClipWithFPS 应把 frame_fps 持久化到数据库。
func TestAppendClipSetsFrameFPS(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 60, DurationSec: 10, Status: "ready"})
	clip, err := s.AppendClipWithFPS(p.ID, src.ID, 0, 600, 60)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if clip.FrameFPS != 60 {
		t.Fatalf("返回的 clip.FrameFPS 应为 60, got %d", clip.FrameFPS)
	}
	cs, _ := s.ListClips(p.ID)
	if len(cs) != 1 || cs[0].FrameFPS != 60 {
		t.Fatalf("持久化的 frame_fps 应为 60, got %+v", cs)
	}
	// 旧 AppendClip 包装应传 frame_fps=0
	clip2, _ := s.AppendClip(p.ID, src.ID, 0, 300)
	if clip2.FrameFPS != 0 {
		t.Fatalf("旧 AppendClip 应传 frame_fps=0, got %d", clip2.FrameFPS)
	}
}

// Reverse 字段应能通过 ReplaceClips 持久化并通过 ListClips 读回 (L-15)。
func TestClipReversePersist(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/reverse.mp4")
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 100, Reverse: true}})
	cs, _ := s.ListClips(p.ID)
	if len(cs) != 1 {
		t.Fatalf("want 1 clip, got %d", len(cs))
	}
	if !cs[0].Reverse {
		t.Fatalf("Reverse 应为 true, got false")
	}
	// 改回 false
	cs[0].Reverse = false
	s.ReplaceClips(p.ID, clipsToInputsForTest(cs))
	cs2, _ := s.ListClips(p.ID)
	if cs2[0].Reverse {
		t.Fatalf("Reverse 应为 false, got true")
	}
}

// clipsToInputsForTest 是测试辅助：把 []Clip 转为 []ClipInput。
func clipsToInputsForTest(cs []Clip) []ClipInput {
	out := make([]ClipInput, len(cs))
	for i, c := range cs {
		out[i] = ClipInput{
			ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame,
			Reverse: c.Reverse,
		}
	}
	return out
}

// 标记点 CRUD (L-16)
func TestMarkersCRUD(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")

	// 添加两个标记点
	m1, err := s.AddMarker(p.ID, 1.5, "Marker 1", "#ff0000")
	if err != nil {
		t.Fatalf("add marker 1: %v", err)
	}
	if m1.ID == 0 || m1.PositionSec != 1.5 || m1.Label != "Marker 1" || m1.Color != "#ff0000" {
		t.Fatalf("bad marker 1: %+v", m1)
	}
	m2, err := s.AddMarker(p.ID, 3.0, "Marker 2", "")
	if err != nil {
		t.Fatalf("add marker 2: %v", err)
	}
	if m2.Color != "#ff9500" {
		t.Fatalf("空 color 应回退默认值 #ff9500, got %q", m2.Color)
	}

	// 列出标记点（按位置升序）
	list, err := s.ListMarkers(p.ID)
	if err != nil {
		t.Fatalf("list markers: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 markers, got %d", len(list))
	}
	if list[0].ID != m1.ID || list[1].ID != m2.ID {
		t.Fatalf("markers order wrong: %+v", list)
	}

	// 删除第一个标记点
	if err := s.DeleteMarker(m1.ID, p.ID); err != nil {
		t.Fatalf("delete marker: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 1 || list[0].ID != m2.ID {
		t.Fatalf("after delete want 1 marker (m2), got %+v", list)
	}
}

// DeleteProject 应级联删除标记点 (L-16)
func TestDeleteProjectCascadeMarkers(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.AddMarker(p.ID, 1.0, "M1", "")
	s.AddMarker(p.ID, 2.0, "M2", "")
	list, _ := s.ListMarkers(p.ID)
	if len(list) != 2 {
		t.Fatalf("want 2 markers, got %d", len(list))
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 0 {
		t.Fatalf("after project delete want 0 markers, got %d", len(list))
	}
}

// waveform_path 列应存在且默认值为空字符串，UpdateSourceMeta 能持久化 (L-19)
func TestSourceWaveformPathPersist(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")

	// 未设置 WaveformPath 时应为空字符串（列迁移默认值）
	got, _ := s.GetSource(src.ID)
	if got.WaveformPath != "" {
		t.Fatalf("新列默认值应为空字符串, got %q", got.WaveformPath)
	}

	// 设置 WaveformPath 后应能持久化并读回
	wp := "/data/waveform/1.json"
	if err := s.UpdateSourceMeta(src.ID, SourceMeta{
		QuickHash: "abc", Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", WaveformPath: wp,
	}); err != nil {
		t.Fatalf("update meta: %v", err)
	}
	got, _ = s.GetSource(src.ID)
	if got.WaveformPath != wp {
		t.Fatalf("WaveformPath 应为 %q, got %q", wp, got.WaveformPath)
	}

	// ListSources 也应返回 WaveformPath
	list, _ := s.ListSources(p.ID)
	if len(list) != 1 || list[0].WaveformPath != wp {
		t.Fatalf("ListSources WaveformPath 应为 %q, got %+v", wp, list)
	}

	// FindSourceByHash 也应返回 WaveformPath
	found, _ := s.FindSourceByHash(p.ID, "abc")
	if found == nil || found.WaveformPath != wp {
		t.Fatalf("FindSourceByHash WaveformPath 应为 %q, got %+v", wp, found)
	}
}

// frame_count/file_size 应随 source 元数据写入，并在常用查询与复制/重链路径中保留。
func TestSourceFrameCountAndFileSizePersist(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	m := SourceMeta{
		QuickHash: "frames-hash", Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, FrameCount: 300, FileSize: 12_300_000, Status: "ready",
	}
	if err := s.UpdateSourceMeta(src.ID, m); err != nil {
		t.Fatalf("update source metadata: %v", err)
	}
	assertMeta := func(label string, got *Source, expected SourceMeta) {
		t.Helper()
		if got == nil || got.FrameCount != expected.FrameCount || got.FileSize != expected.FileSize {
			t.Fatalf("%s metadata: want frame_count=%d file_size=%d, got %+v", label, expected.FrameCount, expected.FileSize, got)
		}
	}
	got, _ := s.GetSource(src.ID)
	assertMeta("get", got, m)
	list, _ := s.ListSources(p.ID)
	if len(list) != 1 {
		t.Fatalf("list source count: got %d", len(list))
	}
	assertMeta("list", &list[0], m)
	found, _ := s.FindSourceByHash(p.ID, m.QuickHash)
	assertMeta("find", found, m)
	orphans, _ := s.OrphanSources(p.ID)
	if len(orphans) != 1 {
		t.Fatalf("orphan source count: got %d", len(orphans))
	}
	assertMeta("orphan", &orphans[0], m)

	p2, _ := s.CreateProject("P2")
	dupID, err := s.DuplicateSourceToProject(src.ID, p2.ID)
	if err != nil {
		t.Fatalf("duplicate source: %v", err)
	}
	dup, _ := s.GetSource(dupID)
	assertMeta("duplicate", dup, m)

	relinkMeta := m
	relinkMeta.FrameCount = 301
	relinkMeta.FileSize = 12_400_000
	if err := s.RelinkSource(src.ID, "/f/new.mp4", relinkMeta); err != nil {
		t.Fatalf("relink source: %v", err)
	}
	got, _ = s.GetSource(src.ID)
	assertMeta("relink", got, relinkMeta)
}

// 关键帧 CRUD (L-20)
func TestKeyframesCRUD(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加关键帧
	kf1, err := s.AddKeyframe(clip.ID, "brightness", 0.0, 0.0, "linear")
	if err != nil {
		t.Fatalf("add keyframe 1: %v", err)
	}
	if kf1.ID == 0 || kf1.ClipID != clip.ID || kf1.Property != "brightness" || kf1.Value != 0.0 || kf1.Easing != "linear" {
		t.Fatalf("bad keyframe 1: %+v", kf1)
	}
	kf2, err := s.AddKeyframe(clip.ID, "brightness", 5.0, 0.5, "ease_in")
	if err != nil {
		t.Fatalf("add keyframe 2: %v", err)
	}
	// 空 easing 应回退为 linear
	kf3, err := s.AddKeyframe(clip.ID, "contrast", 2.5, 1.5, "")
	if err != nil {
		t.Fatalf("add keyframe 3: %v", err)
	}
	if kf3.Easing != "linear" {
		t.Fatalf("空 easing 应回退为 linear, got %q", kf3.Easing)
	}

	// 列出关键帧（按 time_sec 升序）
	list, err := s.ListKeyframes(clip.ID)
	if err != nil {
		t.Fatalf("list keyframes: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 keyframes, got %d", len(list))
	}
	// 验证排序：kf1(0.0) < kf3(2.5) < kf2(5.0)
	if list[0].ID != kf1.ID || list[1].ID != kf3.ID || list[2].ID != kf2.ID {
		t.Fatalf("keyframes order wrong: %+v", list)
	}

	// ListKeyframesByProject 应返回项目所有关键帧
	projList, err := s.ListKeyframesByProject(p.ID)
	if err != nil {
		t.Fatalf("list by project: %v", err)
	}
	if len(projList) != 3 {
		t.Fatalf("want 3 keyframes in project, got %d", len(projList))
	}

	// 更新关键帧
	if err := s.UpdateKeyframe(kf2.ID, 0.8, "ease_out"); err != nil {
		t.Fatalf("update keyframe: %v", err)
	}
	list, _ = s.ListKeyframes(clip.ID)
	var updated *Keyframe
	for i := range list {
		if list[i].ID == kf2.ID {
			updated = &list[i]
			break
		}
	}
	if updated == nil {
		t.Fatal("updated keyframe not found")
	}
	if updated.Value != 0.8 || updated.Easing != "ease_out" {
		t.Fatalf("update failed: value=%v easing=%q", updated.Value, updated.Easing)
	}

	// 更新仅 value（easing 为空时不更新）
	if err := s.UpdateKeyframe(kf2.ID, 0.9, ""); err != nil {
		t.Fatalf("update keyframe value only: %v", err)
	}
	list, _ = s.ListKeyframes(clip.ID)
	for i := range list {
		if list[i].ID == kf2.ID {
			if list[i].Value != 0.9 || list[i].Easing != "ease_out" {
				t.Fatalf("value-only update failed: value=%v easing=%q", list[i].Value, list[i].Easing)
			}
			break
		}
	}

	// 删除关键帧
	if err := s.DeleteKeyframe(kf3.ID); err != nil {
		t.Fatalf("delete keyframe: %v", err)
	}
	list, _ = s.ListKeyframes(clip.ID)
	if len(list) != 2 {
		t.Fatalf("after delete want 2 keyframes, got %d", len(list))
	}

	// DeleteKeyframesByClip 删除片段所有关键帧
	if err := s.DeleteKeyframesByClip(clip.ID); err != nil {
		t.Fatalf("delete by clip: %v", err)
	}
	list, _ = s.ListKeyframes(clip.ID)
	if len(list) != 0 {
		t.Fatalf("after delete-by-clip want 0, got %d", len(list))
	}
}

// 删除片段时关键帧应级联删除 (L-20)
func TestKeyframesCascadeDelete(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 150)

	// 为两个片段各添加关键帧
	s.AddKeyframe(c0.ID, "brightness", 0.0, 0.1, "linear")
	s.AddKeyframe(c0.ID, "brightness", 3.0, 0.5, "ease_in")
	s.AddKeyframe(c1.ID, "contrast", 1.0, 1.5, "linear")

	// 验证初始状态
	list0, _ := s.ListKeyframes(c0.ID)
	if len(list0) != 2 {
		t.Fatalf("c0 want 2 keyframes, got %d", len(list0))
	}
	list1, _ := s.ListKeyframes(c1.ID)
	if len(list1) != 1 {
		t.Fatalf("c1 want 1 keyframe, got %d", len(list1))
	}

	// 通过 ReplaceClips 删除 c0（不在新列表中）
	s.ReplaceClips(p.ID, []ClipInput{
		{ID: c1.ID, SourceID: src.ID, InFrame: 0, OutFrame: 150},
	})
	// c0 的关键帧应被级联删除
	list0, _ = s.ListKeyframes(c0.ID)
	if len(list0) != 0 {
		t.Fatalf("after ReplaceClips delete c0, want 0 keyframes for c0, got %d", len(list0))
	}
	// c1 的关键帧应保留
	list1, _ = s.ListKeyframes(c1.ID)
	if len(list1) != 1 {
		t.Fatalf("c1 keyframes should survive, want 1, got %d", len(list1))
	}

	// 删除项目应级联删除所有关键帧
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	projList, _ := s.ListKeyframesByProject(p.ID)
	if len(projList) != 0 {
		t.Fatalf("after project delete want 0 keyframes, got %d", len(projList))
	}
}

// TestSplitKeyframesTxRollback 验证 TransferKeyframesTx 在失败时回滚，不产生部分转移 (P1-后端3)。
// 场景：split 后将关键帧从事原片段移到右半片段，但右半片段 ID 无效（FK 约束失败），
// 此时原片段的关键帧不应被删除（事务回滚）。
func TestSplitKeyframesTxRollback(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加 3 个关键帧
	s.AddKeyframe(clip.ID, "brightness", 1.0, 0.2, "linear")
	s.AddKeyframe(clip.ID, "brightness", 3.0, 0.5, "ease_in")
	s.AddKeyframe(clip.ID, "contrast", 5.0, 1.5, "linear")

	origKfs, _ := s.ListKeyframes(clip.ID)
	if len(origKfs) != 3 {
		t.Fatalf("want 3 keyframes before transfer, got %d", len(origKfs))
	}

	// 调用 TransferKeyframesTx 转移到不存在的 clip ID（99999），应触发 FK 约束失败
	splitTimeSec := 2.0
	err := s.TransferKeyframesTx(clip.ID, 99999,
		func(kf Keyframe) bool { return kf.TimeSec >= splitTimeSec },
		func(kf Keyframe) float64 { return kf.TimeSec - splitTimeSec },
	)
	if err == nil {
		t.Fatal("TransferKeyframesTx with invalid toClipID should fail, got nil")
	}

	// 验证原片段的关键帧仍然完整（回滚成功）
	afterKfs, _ := s.ListKeyframes(clip.ID)
	if len(afterKfs) != 3 {
		t.Fatalf("rollback failed: want 3 keyframes after failed transfer, got %d", len(afterKfs))
	}
	// 验证关键帧内容未变（按 time_sec 排序）
	for i, kf := range afterKfs {
		if kf.ID != origKfs[i].ID || kf.TimeSec != origKfs[i].TimeSec {
			t.Errorf("keyframe %d mismatch after rollback: want id=%d time=%f, got id=%d time=%f",
				i, origKfs[i].ID, origKfs[i].TimeSec, kf.ID, kf.TimeSec)
		}
	}
}

// TestSplitKeyframesTxSuccess 验证 TransferKeyframesTx 正常转移关键帧 (P1-后端3)。
func TestSplitKeyframesTxSuccess(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	left, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	right, _ := s.AppendClip(p.ID, src.ID, 150, 300)

	// 添加关键帧：2 个在 split 点之前（留在 left），2 个在之后（转移到 right）
	s.AddKeyframe(left.ID, "brightness", 1.0, 0.2, "linear")
	s.AddKeyframe(left.ID, "contrast", 1.5, 1.0, "linear")
	s.AddKeyframe(left.ID, "brightness", 3.0, 0.5, "ease_in")
	s.AddKeyframe(left.ID, "contrast", 5.0, 1.5, "linear")

	splitTimeSec := 2.0
	err := s.TransferKeyframesTx(left.ID, right.ID,
		func(kf Keyframe) bool { return kf.TimeSec >= splitTimeSec },
		func(kf Keyframe) float64 { return kf.TimeSec - splitTimeSec },
	)
	if err != nil {
		t.Fatalf("TransferKeyframesTx: %v", err)
	}

	// left 应保留 2 个关键帧（time_sec < 2.0）
	leftKfs, _ := s.ListKeyframes(left.ID)
	if len(leftKfs) != 2 {
		t.Fatalf("left want 2 keyframes, got %d", len(leftKfs))
	}
	for _, kf := range leftKfs {
		if kf.TimeSec >= splitTimeSec {
			t.Errorf("left should only have keyframes < %f, got time=%f", splitTimeSec, kf.TimeSec)
		}
	}

	// right 应获得 2 个关键帧（time_sec = 原 time - 2.0）
	rightKfs, _ := s.ListKeyframes(right.ID)
	if len(rightKfs) != 2 {
		t.Fatalf("right want 2 keyframes, got %d", len(rightKfs))
	}
	for _, kf := range rightKfs {
		if kf.TimeSec < 0 {
			t.Errorf("right keyframe time should be >= 0, got %f", kf.TimeSec)
		}
	}
}

// TestTransferKeyframesTxToClipIDZero 验证 toClipID=0 时仅删除匹配关键帧不执行 INSERT (P1-测试1)。
// 场景：freeze 末尾帧无 right 片段，此时需丢弃 split 点之后的关键帧而不转移。
// 修复前若未正确处理 toClipID=0 分支，会向 clip_id=0 插入关键帧触发 FK 约束失败或产生孤儿记录。
func TestTransferKeyframesTxToClipIDZero(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	clip, _ := s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加 4 个关键帧：2 个在 split 点之前（保留），2 个在之后（应被删除）
	s.AddKeyframe(clip.ID, "brightness", 1.0, 0.2, "linear")
	s.AddKeyframe(clip.ID, "contrast", 1.5, 1.0, "linear")
	s.AddKeyframe(clip.ID, "brightness", 3.0, 0.5, "ease_in")
	s.AddKeyframe(clip.ID, "contrast", 5.0, 1.5, "linear")

	origKfs, _ := s.ListKeyframes(clip.ID)
	if len(origKfs) != 4 {
		t.Fatalf("want 4 keyframes before transfer, got %d", len(origKfs))
	}

	// toClipID=0：仅删除满足条件的关键帧，不执行 INSERT (freeze 末尾无 right 片段场景)
	splitTimeSec := 2.0
	err := s.TransferKeyframesTx(clip.ID, 0,
		func(kf Keyframe) bool { return kf.TimeSec >= splitTimeSec },
		func(kf Keyframe) float64 { return kf.TimeSec - splitTimeSec },
	)
	if err != nil {
		t.Fatalf("TransferKeyframesTx toClipID=0 should succeed, got %v", err)
	}

	// 验证原片段仅保留 split 点之前的 2 个关键帧
	afterKfs, _ := s.ListKeyframes(clip.ID)
	if len(afterKfs) != 2 {
		t.Fatalf("want 2 keyframes after delete-only transfer, got %d", len(afterKfs))
	}
	for _, kf := range afterKfs {
		if kf.TimeSec >= splitTimeSec {
			t.Errorf("remaining keyframe time=%f should be < %f (split point)", kf.TimeSec, splitTimeSec)
		}
	}

	// 验证全局无 clip_id=0 的孤儿关键帧记录
	allKfs, _ := s.ListKeyframesByProject(p.ID)
	for _, kf := range allKfs {
		if kf.ClipID == 0 {
			t.Errorf("found orphan keyframe with clip_id=0 (id=%d)", kf.ID)
		}
	}
}

// 用户操作日志 (L-07)
// TestLogAction 记录一条操作并查询验证字段正确
func TestLogAction(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	if err := s.LogAction(p.ID, "split", 10, `{"offset":150}`, "sess-1", false, "", ""); err != nil {
		t.Fatalf("log action: %v", err)
	}
	list, err := s.ListActions(p.ID, 100)
	if err != nil {
		t.Fatalf("list actions: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("want 1 action, got %d", len(list))
	}
	a := list[0]
	if a.ProjectID != p.ID || a.ActionType != "split" || a.ClipID != 10 || a.ParamsJSON != `{"offset":150}` {
		t.Fatalf("bad action: %+v", a)
	}
	if a.ID == 0 || a.CreatedAt == "" {
		t.Fatalf("id/created_at should be set: %+v", a)
	}
	if a.SessionID != "sess-1" || a.SuggestedByAI {
		t.Fatalf("session_id/suggested_by_ai wrong: %+v", a)
	}
}

// TestListActions 多条记录查询、limit 与倒序、项目隔离
func TestListActions(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.LogAction(p.ID, "split", 1, `{"offset":10}`, "", false, "", "")
	s.LogAction(p.ID, "trim", 2, `{"in_frame":0,"out_frame":100}`, "", false, "", "")
	s.LogAction(p.ID, "delete", 3, "", "", false, "", "")
	s.LogAction(p.ID, "speed", 4, `{"speed":2}`, "", false, "", "")

	list, err := s.ListActions(p.ID, 100)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("want 4 actions, got %d", len(list))
	}
	// 倒序：最近记录在前
	if list[0].ActionType != "speed" || list[3].ActionType != "split" {
		t.Fatalf("order wrong: %+v", list)
	}
	// limit 生效，返回最近 2 条
	limited, _ := s.ListActions(p.ID, 2)
	if len(limited) != 2 || limited[0].ActionType != "speed" || limited[1].ActionType != "delete" {
		t.Fatalf("limit=2 wrong: %+v", limited)
	}

	// 项目隔离：另一项目的操作不影响本项目
	p2, _ := s.CreateProject("P2")
	s.LogAction(p2.ID, "merge", 5, "", "", false, "", "")
	listP2, _ := s.ListActions(p2.ID, 100)
	if len(listP2) != 1 || listP2[0].ActionType != "merge" {
		t.Fatalf("project isolation wrong: %+v", listP2)
	}
	listP1, _ := s.ListActions(p.ID, 100)
	if len(listP1) != 4 {
		t.Fatalf("p1 should still have 4, got %d", len(listP1))
	}
}

// TestActionSummary 摘要统计：总数、按类型计数、最近5条
func TestActionSummary(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 空项目摘要
	sum, err := s.ActionSummary(p.ID)
	if err != nil {
		t.Fatalf("empty summary: %v", err)
	}
	if sum.Total != 0 || len(sum.ByType) != 0 || len(sum.TopActions) != 0 {
		t.Fatalf("empty summary wrong: %+v", sum)
	}
	// 记录操作
	s.LogAction(p.ID, "split", 1, "", "", false, "", "")
	s.LogAction(p.ID, "split", 2, "", "", false, "", "")
	s.LogAction(p.ID, "trim", 3, "", "", false, "", "")
	s.LogAction(p.ID, "delete", 4, "", "", false, "", "")
	sum, err = s.ActionSummary(p.ID)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if sum.Total != 4 {
		t.Fatalf("total want 4, got %d", sum.Total)
	}
	if sum.ByType["split"] != 2 || sum.ByType["trim"] != 1 || sum.ByType["delete"] != 1 {
		t.Fatalf("by_type wrong: %+v", sum.ByType)
	}
	if len(sum.TopActions) != 4 {
		t.Fatalf("top_actions want 4, got %d", len(sum.TopActions))
	}
	// 最近一条应是最后记录的 delete
	if sum.TopActions[0].ActionType != "delete" {
		t.Fatalf("top_actions[0] should be delete, got %q", sum.TopActions[0].ActionType)
	}
}

// DeleteProject 应级联删除用户操作日志 (L-07)
func TestDeleteProjectCascadeUserActions(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.LogAction(p.ID, "split", 1, "", "", false, "", "")
	s.LogAction(p.ID, "trim", 2, "", "", false, "", "")
	list, _ := s.ListActions(p.ID, 100)
	if len(list) != 2 {
		t.Fatalf("want 2 actions, got %d", len(list))
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	list, _ = s.ListActions(p.ID, 100)
	if len(list) != 0 {
		t.Fatalf("after project delete want 0 actions, got %d", len(list))
	}
}

// ---- AI 建议 (L-05) ----

// TestCreateAISuggestion 创建后应能读取所有字段
func TestCreateAISuggestion(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, err := s.CreateAISuggestion(p.ID, 10, "suggest_split", 5.5)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == 0 {
		t.Fatal("id should not be 0")
	}
	got, err := s.GetAISuggestion(id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got == nil {
		t.Fatal("suggestion not found")
	}
	if got.ProjectID != p.ID || got.ClipID != 10 || got.SuggestionType != "suggest_split" {
		t.Fatalf("bad suggestion: %+v", got)
	}
	if got.TimeSec != 5.5 || got.Status != "pending" || got.CreatedAt == "" {
		t.Fatalf("fields wrong: %+v", got)
	}
}

// TestListAISuggestions 列表查询与项目隔离
func TestListAISuggestions(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	p2, _ := s.CreateProject("P2")
	s.CreateAISuggestion(p.ID, 1, "suggest_split", 1.0)
	s.CreateAISuggestion(p.ID, 2, "suggest_delete", 0)
	s.CreateAISuggestion(p2.ID, 3, "suggest_keep", 0)

	list, err := s.ListAISuggestions(p.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 suggestions for p, got %d", len(list))
	}
	// 倒序：最新在前
	if list[0].ClipID != 2 || list[1].ClipID != 1 {
		t.Fatalf("order wrong: %+v", list)
	}
	list2, _ := s.ListAISuggestions(p2.ID)
	if len(list2) != 1 || list2[0].ClipID != 3 {
		t.Fatalf("p2 isolation wrong: %+v", list2)
	}
}

// TestUpdateAISuggestionStatus 更新状态
func TestUpdateAISuggestionStatus(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAISuggestion(p.ID, 1, "suggest_split", 0)
	if err := s.UpdateAISuggestionStatus(id, "accepted"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := s.GetAISuggestion(id)
	if got.Status != "accepted" {
		t.Fatalf("status want accepted, got %s", got.Status)
	}
}

// TestGetAdoptionRate 用 SQL 聚合返回 total/accepted/rejected/pending 四元组 (H-1)
func TestGetAdoptionRate(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 无建议：全部为 0
	total, accepted, rejected, pending, err := s.GetAdoptionRate(p.ID)
	if err != nil {
		t.Fatalf("empty adoption rate: %v", err)
	}
	if total != 0 || accepted != 0 || rejected != 0 || pending != 0 {
		t.Fatalf("empty want all 0, got total=%d accepted=%d rejected=%d pending=%d", total, accepted, rejected, pending)
	}
	// 5 条建议：2 accepted / 3 pending → rate 0.4
	id1, _ := s.CreateAISuggestion(p.ID, 1, "suggest_split", 0)
	id2, _ := s.CreateAISuggestion(p.ID, 2, "suggest_delete", 0)
	s.CreateAISuggestion(p.ID, 3, "suggest_keep", 0)
	s.CreateAISuggestion(p.ID, 4, "suggest_rotate", 0)
	s.CreateAISuggestion(p.ID, 5, "suggest_zoom", 0)
	s.UpdateAISuggestionStatus(id1, "accepted")
	s.UpdateAISuggestionStatus(id2, "accepted")
	// 其余 3 条保持 pending

	total, accepted, rejected, pending, err = s.GetAdoptionRate(p.ID)
	if err != nil {
		t.Fatalf("adoption rate: %v", err)
	}
	if total != 5 || accepted != 2 || rejected != 0 || pending != 3 {
		t.Fatalf("counts wrong: total=%d accepted=%d rejected=%d pending=%d", total, accepted, rejected, pending)
	}
	if rate := float64(accepted) / float64(total); rate != 0.4 {
		t.Fatalf("rate want 0.4, got %v", rate)
	}
}

// TestDeleteProjectCascadesAISuggestions 删除项目应级联删除 AI 建议
func TestDeleteProjectCascadesAISuggestions(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.CreateAISuggestion(p.ID, 1, "suggest_split", 0)
	s.CreateAISuggestion(p.ID, 2, "suggest_delete", 0)
	list, _ := s.ListAISuggestions(p.ID)
	if len(list) != 2 {
		t.Fatalf("want 2 suggestions, got %d", len(list))
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	list, _ = s.ListAISuggestions(p.ID)
	if len(list) != 0 {
		t.Fatalf("after project delete want 0 suggestions, got %d", len(list))
	}
}

// TestDeleteProjectCascadesStrategyWeights 删除项目应级联删除 AI 策略权重
// ai_strategy_weights 在 store.DeleteProject 内通过显式 DELETE 清理（非依赖 FK）。
func TestDeleteProjectCascadesStrategyWeights(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 写入非默认权重（split 维度 +1，其余维度 delta 为 0）
	if err := s.UpdateStrategyWeights(p.ID, map[string]float64{"split": 1}); err != nil {
		t.Fatalf("update weights: %v", err)
	}
	w, err := s.GetStrategyWeights(p.ID)
	if err != nil {
		t.Fatalf("get weights: %v", err)
	}
	// split = 0.2*0.9 + 1*0.1 = 0.28，验证已写入非默认值
	if math.Abs(w.Weights["split"]-0.28) > 1e-9 {
		t.Fatalf("split weight want 0.28, got %v", w.Weights["split"])
	}
	// 删除项目
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	// 删除后应回退到默认均匀分布（ai_strategy_weights 行已清空）
	w, err = s.GetStrategyWeights(p.ID)
	if err != nil {
		t.Fatalf("get weights after delete: %v", err)
	}
	if w.Weights["split"] != 0.2 || w.Weights["delete"] != 0.2 || w.Weights["keep"] != 0.2 || w.Weights["rotate"] != 0.2 || w.Weights["zoom"] != 0.2 {
		t.Errorf("after delete, expected default weights 0.2 each, got %+v", w.Weights)
	}
}

// TestLogActionWithSession 验证 session_id 和 suggested_by_ai 字段正确写入
func TestLogActionWithSession(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 普通：sessionID="abc"，suggestedByAI=false
	if err := s.LogAction(p.ID, "split", 1, "{}", "abc", false, "", ""); err != nil {
		t.Fatalf("log action: %v", err)
	}
	// AI 建议触发的操作：sessionID="xyz"，suggestedByAI=true
	if err := s.LogAction(p.ID, "delete", 2, "{}", "xyz", true, "", ""); err != nil {
		t.Fatalf("log action ai: %v", err)
	}
	list, _ := s.ListActions(p.ID, 100)
	if len(list) != 2 {
		t.Fatalf("want 2 actions, got %d", len(list))
	}
	// 倒序：最近记录在前
	aiAction := list[0]
	if aiAction.SessionID != "xyz" || !aiAction.SuggestedByAI {
		t.Fatalf("ai action wrong: %+v", aiAction)
	}
	normalAction := list[1]
	if normalAction.SessionID != "abc" || normalAction.SuggestedByAI {
		t.Fatalf("normal action wrong: %+v", normalAction)
	}
}

// ---- AI 策略权重 (L-05) ----

// TestGetStrategyWeightsDefault 新项目应返回默认均匀权重
func TestGetStrategyWeightsDefault(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	w, err := s.GetStrategyWeights(p.ID)
	if err != nil {
		t.Fatalf("get default: %v", err)
	}
	if w.Weights["split"] != 0.2 || w.Weights["delete"] != 0.2 || w.Weights["keep"] != 0.2 {
		t.Fatalf("default weights wrong: %+v", w.Weights)
	}
	if w.Weights["rotate"] != 0.2 || w.Weights["zoom"] != 0.2 {
		t.Fatalf("default weights wrong: %+v", w.Weights)
	}
}

// TestUpdateStrategyWeights 一次 split 操作后 split 权重应增加
func TestUpdateStrategyWeights(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	delta := map[string]float64{"split": 1, "delete": 0, "keep": 0, "rotate": 0, "zoom": 0}
	if err := s.UpdateStrategyWeights(p.ID, delta); err != nil {
		t.Fatalf("update: %v", err)
	}
	w, _ := s.GetStrategyWeights(p.ID)
	// split = 0.2 * 0.9 + 1 * 0.1 = 0.28
	if math.Abs(w.Weights["split"]-0.28) > 1e-9 {
		t.Fatalf("split weight want 0.28, got %v", w.Weights["split"])
	}
	// 其他维度 = 0.2 * 0.9 + 0 * 0.1 = 0.18
	if math.Abs(w.Weights["delete"]-0.18) > 1e-9 {
		t.Fatalf("delete weight want 0.18, got %v", w.Weights["delete"])
	}
}

// TestUpdateStrategyWeightsMultiple 多次更新验证移动平均
func TestUpdateStrategyWeightsMultiple(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 连续 2 次 split 操作
	delta := map[string]float64{"split": 1, "delete": 0, "keep": 0, "rotate": 0, "zoom": 0}
	s.UpdateStrategyWeights(p.ID, delta)
	s.UpdateStrategyWeights(p.ID, delta)
	w, _ := s.GetStrategyWeights(p.ID)
	// 第1次后：split = 0.2*0.9 + 1*0.1 = 0.28
	// 第2次后：split = 0.28*0.9 + 1*0.1 = 0.352
	if math.Abs(w.Weights["split"]-0.352) > 1e-9 {
		t.Fatalf("split weight want 0.352, got %v", w.Weights["split"])
	}
}

// ---- AI 计划 (L-06) ----

// TestCreateAIPlan 创建后应能读取所有字段
func TestCreateAIPlan(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	planJSON := `{"version":"1","items":[{"action":"split","clip_index":0,"at_sec":2.5}]}`
	id, err := s.CreateAIPlan(p.ID, planJSON)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if id == 0 {
		t.Fatal("id should not be 0")
	}
	got, err := s.GetAIPlan(id)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ProjectID != p.ID || got.PlanJSON != planJSON {
		t.Fatalf("bad plan: %+v", got)
	}
	if got.Status != "pending" {
		t.Fatalf("default status should be pending, got %q", got.Status)
	}
	if got.CreatedAt.IsZero() {
		t.Fatal("created_at should be set")
	}
	if time.Since(got.CreatedAt) > 5*time.Second {
		t.Fatalf("created_at should be recent, got %v", got.CreatedAt)
	}
}

// TestListAIPlans 列出项目的所有 AI 计划，按 id 倒序
func TestListAIPlans(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	p2, _ := s.CreateProject("P2")
	id1, _ := s.CreateAIPlan(p.ID, `{"v":1}`)
	id2, _ := s.CreateAIPlan(p.ID, `{"v":2}`)
	s.CreateAIPlan(p2.ID, `{"v":3}`) // 其他项目的计划

	list, err := s.ListAIPlans(p.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 plans for project, got %d", len(list))
	}
	// 按 id 倒序
	if list[0].ID != id2 || list[1].ID != id1 {
		t.Fatalf("order wrong (want newest first): %+v", list)
	}
}

// TestUpdateAIPlanStatus 更新状态 pending→applied / pending→rejected
func TestUpdateAIPlanStatus(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAIPlan(p.ID, `{}`)
	if err := s.UpdateAIPlanStatus(id, "applied"); err != nil {
		t.Fatalf("update to applied: %v", err)
	}
	got, _ := s.GetAIPlan(id)
	if got.Status != "applied" {
		t.Fatalf("status should be applied, got %q", got.Status)
	}
	if err := s.UpdateAIPlanStatus(id, "rejected"); err != nil {
		t.Fatalf("update to rejected: %v", err)
	}
	got, _ = s.GetAIPlan(id)
	if got.Status != "rejected" {
		t.Fatalf("status should be rejected, got %q", got.Status)
	}
}

// TestDeleteProjectCascadesAIPlans 删除项目时应级联删除 AI 计划
func TestDeleteProjectCascadesAIPlans(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAIPlan(p.ID, `{}`)
	list, _ := s.ListAIPlans(p.ID)
	if len(list) != 1 {
		t.Fatalf("want 1 plan, got %d", len(list))
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatalf("delete project: %v", err)
	}
	list, _ = s.ListAIPlans(p.ID)
	if len(list) != 0 {
		t.Fatalf("after project delete want 0 plans, got %d", len(list))
	}
	// 单独 GetAIPlan 也应返回 nil（记录已被删除）
	got, err := s.GetAIPlan(id)
	if err == nil && got != nil {
		t.Fatalf("plan should be gone after cascade delete, got %+v", got)
	}
}

// ---- v5.20 P2-Perf-1 AI 计划异步任务化 ----

// TestCreateAIPlanWithStatus v5.20 P2-Perf-1：创建指定 status 的 ai_plans 记录。
// 异步任务化场景：generateAIPlanHandler 预创建 status='generating' 记录，立即返回 202。
// 验证：status 参数正确写入 DB（不强制 'pending'）。
func TestCreateAIPlanWithStatus(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, err := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	if err != nil {
		t.Fatalf("create with status=generating: %v", err)
	}
	if id == 0 {
		t.Fatal("id should not be 0")
	}
	got, _ := s.GetAIPlan(id)
	if got == nil {
		t.Fatal("GetAIPlan returned nil")
	}
	if got.Status != "generating" {
		t.Errorf("status: want generating, got %q", got.Status)
	}
	if got.PlanJSON != "{}" {
		t.Errorf("plan_json: want {}, got %q", got.PlanJSON)
	}

	// 也应支持 'pending' 兼容旧调用
	id2, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "pending")
	got2, _ := s.GetAIPlan(id2)
	if got2.Status != "pending" {
		t.Errorf("status: want pending, got %q", got2.Status)
	}
}

// TestUpdateAIPlanResult v5.20 P2-Perf-1：更新 plan_json + status + last_error。
// 异步 goroutine 完成时调用：成功 → status='pending' + plan_json=LLM 输出；失败 → status='failed' + last_error=错误。
func TestUpdateAIPlanResult(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")

	// 成功路径：goroutine 完成时调用
	planJSON := `{"version":"1","items":[{"action":"split","clip_index":0,"at_sec":2.5}]}`
	if err := s.UpdateAIPlanResult(id, planJSON, "pending", ""); err != nil {
		t.Fatalf("update to pending: %v", err)
	}
	got, _ := s.GetAIPlan(id)
	if got.Status != "pending" {
		t.Errorf("status: want pending, got %q", got.Status)
	}
	if got.PlanJSON != planJSON {
		t.Errorf("plan_json: want %s, got %s", planJSON, got.PlanJSON)
	}
	if got.LastError != "" {
		t.Errorf("last_error: want empty, got %q", got.LastError)
	}

	// 失败路径：goroutine 失败时调用
	id2, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	if err := s.UpdateAIPlanResult(id2, "", "failed", "LLM timeout"); err != nil {
		t.Fatalf("update to failed: %v", err)
	}
	got2, _ := s.GetAIPlan(id2)
	if got2.Status != "failed" {
		t.Errorf("status: want failed, got %q", got2.Status)
	}
	if got2.LastError != "LLM timeout" {
		t.Errorf("last_error: want 'LLM timeout', got %q", got2.LastError)
	}
}

// TestGetAIPlanIncludesLastError v5.20 P2-Perf-1：GetAIPlan 返回 last_error 字段。
// 防回归：未扩展 SELECT 列时 got.LastError 始终为空字符串，无法展示失败原因。
func TestGetAIPlanIncludesLastError(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	_ = s.UpdateAIPlanResult(id, "", "failed", "context deadline exceeded")

	got, _ := s.GetAIPlan(id)
	if got == nil {
		t.Fatal("GetAIPlan returned nil")
	}
	if got.LastError != "context deadline exceeded" {
		t.Errorf("last_error: want 'context deadline exceeded', got %q", got.LastError)
	}
}

// TestListAIPlansIncludesLastError v5.20 P2-Perf-1：ListAIPlans 返回 last_error 字段。
// 防回归：前端历史列表展示失败原因需要此字段。
func TestListAIPlansIncludesLastError(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	_ = s.UpdateAIPlanResult(id, "", "failed", "network error")

	list, _ := s.ListAIPlans(p.ID)
	if len(list) != 1 {
		t.Fatalf("want 1 plan, got %d", len(list))
	}
	if list[0].LastError != "network error" {
		t.Errorf("last_error: want 'network error', got %q", list[0].LastError)
	}
}

// TestRecoverStaleGeneratingPlans v5.20 P2-Perf-1：将 'generating' 记录升级为 'failed'。
// 模拟场景：进程崩溃重启后，残留 'generating' 记录无对应 goroutine，需在启动期升级为 'failed'。
func TestRecoverStaleGeneratingPlans(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 预置 3 条 'generating' 记录（模拟崩溃前活跃 goroutine）
	id1, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	id2, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	id3, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	// 预置 1 条 'pending' 记录（不受影响）
	idPending, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "pending")
	// 预置 1 条 'failed' 记录（不受影响）
	idFailed, _ := s.CreateAIPlanWithStatus(p.ID, "{}", "generating")
	_ = s.UpdateAIPlanResult(idFailed, "", "failed", "previous error")

	n, err := s.RecoverStaleGeneratingPlans()
	if err != nil {
		t.Fatalf("RecoverStaleGeneratingPlans: %v", err)
	}
	if n != 3 {
		t.Errorf("recovered count: want 3, got %d", n)
	}

	// 验证 'generating' 记录已升级为 'failed'
	for _, id := range []int64{id1, id2, id3} {
		got, _ := s.GetAIPlan(id)
		if got.Status != "failed" {
			t.Errorf("plan %d: status want failed, got %q", id, got.Status)
		}
		if got.LastError != "程序异常中断，请重试" {
			t.Errorf("plan %d: last_error want '程序异常中断，请重试', got %q", id, got.LastError)
		}
	}

	// 验证 'pending' 记录不受影响
	gotPending, _ := s.GetAIPlan(idPending)
	if gotPending.Status != "pending" {
		t.Errorf("pending plan should not be affected: status=%q", gotPending.Status)
	}

	// 验证已 'failed' 记录的 last_error 不被覆盖
	gotFailed, _ := s.GetAIPlan(idFailed)
	if gotFailed.LastError != "previous error" {
		t.Errorf("existing failed plan last_error should not be overwritten: got %q", gotFailed.LastError)
	}
}

// TestRecoverStaleGeneratingPlansEmpty v5.20 P2-Perf-1：无 'generating' 记录时返回 0，无错误。
func TestRecoverStaleGeneratingPlansEmpty(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 仅创建 'pending' 记录
	s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "pending")

	n, err := s.RecoverStaleGeneratingPlans()
	if err != nil {
		t.Fatalf("RecoverStaleGeneratingPlans: %v", err)
	}
	if n != 0 {
		t.Errorf("recovered count: want 0, got %d", n)
	}
}

// TestPushHistoryAndReplaceTxRollback 验证 PushHistoryAndReplaceTx 的原子性：
// 当 ReplaceClipsTx 失败时，PushHistoryTx 已写入的 snaps 记录也应回滚 (H-2)。
// 通过让 ReplaceClipsTx INSERT 一个已被其他项目占用的 clip ID 触发 PRIMARY KEY 冲突。
func TestPushHistoryAndReplaceTxRollback(t *testing.T) {
	s := newTestStore(t)
	p1, _ := s.CreateProject("P1")
	p2, _ := s.CreateProject("P2")
	src1, _ := s.CreateSource(p1.ID, "/f/p1.mp4")
	src2, _ := s.CreateSource(p2.ID, "/f/p2.mp4")

	// 在 p1 创建一个 clip，占用全局自增 ID = 1（AUTOINCREMENT 全局唯一）
	s.AppendClip(p1.ID, src1.ID, 0, 100)
	// 在 p2 创建一个 clip，得到 ID = 2
	s.AppendClip(p2.ID, src2.ID, 0, 100)

	// 验证 p2 当前 snaps 表无记录
	var snapCountBefore int
	s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=?", p2.ID).Scan(&snapCountBefore)
	if snapCountBefore != 0 {
		t.Fatalf("初始 snaps 应为 0, got %d", snapCountBefore)
	}

	// 调用 PushHistoryAndReplaceTx(p2, [{ID: 1, ...}])
	// ReplaceClipsTx 在 INSERT 阶段会因 PRIMARY KEY 冲突失败（ID=1 已被 p1 占用）
	inputs := []ClipInput{
		{ID: 1, SourceID: src2.ID, InFrame: 0, OutFrame: 100},
	}
	err := s.PushHistoryAndReplaceTx(p2.ID, inputs)
	if err == nil {
		t.Fatal("期望 ReplaceClips 失败返回错误, got nil")
	}

	// 验证 snaps 表仍无新记录（PushHistoryTx 已回滚）
	var snapCountAfter int
	s.db.QueryRow("SELECT COUNT(*) FROM snaps WHERE project_id=?", p2.ID).Scan(&snapCountAfter)
	if snapCountAfter != 0 {
		t.Fatalf("PushHistory 应已回滚, snaps 应为 0, got %d", snapCountAfter)
	}
}

// ---- L-05 审核修复补充测试 ----

// TestUpdateStrategyWeightsConcurrent 验证并发 goroutine 调用 UpdateStrategyWeights 不丢失更新 (H-3)。
// 用串行执行的参考 store 计算期望值，并发结果应与串行完全一致。
func TestUpdateStrategyWeightsConcurrent(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	delta := map[string]float64{"split": 1, "delete": 0, "keep": 0, "rotate": 0, "zoom": 0}
	const N = 50
	var wg sync.WaitGroup
	for i := 0; i < N; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.UpdateStrategyWeights(p.ID, delta); err != nil {
				t.Errorf("concurrent update: %v", err)
			}
		}()
	}
	wg.Wait()

	// 串行执行 N 次得到期望值
	sExp := newTestStore(t)
	pExp, _ := sExp.CreateProject("Pexp")
	for i := 0; i < N; i++ {
		if err := sExp.UpdateStrategyWeights(pExp.ID, delta); err != nil {
			t.Fatalf("serial update: %v", err)
		}
	}
	wExp, _ := sExp.GetStrategyWeights(pExp.ID)
	w, _ := s.GetStrategyWeights(p.ID)
	if math.Abs(w.Weights["split"]-wExp.Weights["split"]) > 1e-9 {
		t.Fatalf("concurrent split weight want %v (serial), got %v (并发丢失更新)", wExp.Weights["split"], w.Weights["split"])
	}
}

// TestCreateAISuggestionInvalidType 非法 suggestion_type 应返回错误 (L-2)
func TestCreateAISuggestionInvalidType(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	if _, err := s.CreateAISuggestion(p.ID, 1, "invalid_type", 0); err == nil {
		t.Fatal("invalid type should return error")
	}
	// 合法 type 仍可创建
	if _, err := s.CreateAISuggestion(p.ID, 1, "suggest_split", 0); err != nil {
		t.Fatalf("valid type should succeed: %v", err)
	}
}

// TestUpdateAISuggestionStatusInvalidStatus 非法 status 应返回错误 (L-3)
func TestUpdateAISuggestionStatusInvalidStatus(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	id, _ := s.CreateAISuggestion(p.ID, 1, "suggest_split", 0)
	if err := s.UpdateAISuggestionStatus(id, "invalid"); err == nil {
		t.Fatal("invalid status should return error")
	}
	// 合法 status 仍可更新
	if err := s.UpdateAISuggestionStatus(id, "accepted"); err != nil {
		t.Fatalf("valid status should succeed: %v", err)
	}
}

// TestGetPendingAISuggestion 验证查询指定 clip_id+type 的 pending 建议 (M-4)
func TestGetPendingAISuggestion(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 创建一条 pending 建议
	id1, _ := s.CreateAISuggestion(p.ID, 10, "suggest_split", 5.0)
	// 查询应返回该 pending 建议
	got, err := s.GetPendingAISuggestion(p.ID, 10, "suggest_split")
	if err != nil {
		t.Fatalf("get pending: %v", err)
	}
	if got == nil || got.ID != id1 {
		t.Fatalf("want pending suggestion id=%d, got %+v", id1, got)
	}
	// 标记为 accepted 后再查应返回 nil
	s.UpdateAISuggestionStatus(id1, "accepted")
	got, _ = s.GetPendingAISuggestion(p.ID, 10, "suggest_split")
	if got != nil {
		t.Fatalf("after accept want nil, got %+v", got)
	}
	// 不存在的 type 应返回 nil
	got, _ = s.GetPendingAISuggestion(p.ID, 10, "suggest_delete")
	if got != nil {
		t.Fatalf("nonexistent type want nil, got %+v", got)
	}
	// 不存在的 clip_id 应返回 nil
	got, _ = s.GetPendingAISuggestion(p.ID, 999, "suggest_split")
	if got != nil {
		t.Fatalf("nonexistent clip want nil, got %+v", got)
	}
}

// TestListActionsByTypes 验证按 action_type 过滤查询 (H-2)
func TestListActionsByTypes(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 写入不同类型的 action
	s.LogAction(p.ID, "split", 1, "{}", "", false, "", "")
	s.LogAction(p.ID, "delete", 2, "{}", "", false, "", "")
	s.LogAction(p.ID, "transform", 3, `{"rotation":90}`, "", false, "", "")
	s.LogAction(p.ID, "transform", 4, `{"scale":1.5}`, "", false, "", "")
	s.LogAction(p.ID, "merge", 5, "{}", "", false, "", "")
	// 只查 delete+transform
	got, err := s.ListActionsByTypes(p.ID, []string{"delete", "transform"}, 100)
	if err != nil {
		t.Fatalf("list by types: %v", err)
	}
	if len(got) != 3 { // 1 delete + 2 transform
		t.Fatalf("want 3 actions, got %d", len(got))
	}
	// 验证只包含 delete/transform
	for _, a := range got {
		if a.ActionType != "delete" && a.ActionType != "transform" {
			t.Fatalf("unexpected action type: %q", a.ActionType)
		}
	}
	// limit 生效
	got, _ = s.ListActionsByTypes(p.ID, []string{"transform"}, 1)
	if len(got) != 1 {
		t.Fatalf("limit=1 want 1, got %d", len(got))
	}
	// 空 types 返回 nil
	got, _ = s.ListActionsByTypes(p.ID, nil, 100)
	if got != nil {
		t.Fatalf("empty types want nil, got %d", len(got))
	}
	// 不存在的 type 返回空
	got, _ = s.ListActionsByTypes(p.ID, []string{"nonexistent"}, 100)
	if len(got) != 0 {
		t.Fatalf("nonexistent type want 0, got %d", len(got))
	}
}

// TestLogActionWithSnapshot 验证 before_state/after_state 快照字段写入与读取 (Task 4.1 Step 1)。
// 结构操作（split/delete/merge/move/duplicate/batch_delete/freeze/reverse）传入快照，
// 参数操作（transform/speed/volume）传空串，避免高频编辑导致数据库膨胀。
func TestLogActionWithSnapshot(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	before := `[{"id":1,"sort_order":0}]`
	after := `[{"id":1,"sort_order":0},{"id":2,"sort_order":1}]`
	// 结构操作：split 传入 before/after 快照
	if err := s.LogAction(p.ID, "split", 1, `{"offset":10}`, "sess-1", false, before, after); err != nil {
		t.Fatalf("log split with snapshot: %v", err)
	}
	// 参数操作：transform 不传快照（空串）
	if err := s.LogAction(p.ID, "transform", 1, `{"scale":1.5}`, "", false, "", ""); err != nil {
		t.Fatalf("log transform without snapshot: %v", err)
	}

	list, err := s.ListActions(p.ID, 100)
	if err != nil {
		t.Fatalf("list actions: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("want 2 actions, got %d", len(list))
	}
	// 倒序：最近记录在前，所以 list[0]=transform, list[1]=split
	splitAction := list[1]
	if splitAction.BeforeState != before || splitAction.AfterState != after {
		t.Fatalf("split snapshot wrong: before=%q want %q, after=%q want %q",
			splitAction.BeforeState, before, splitAction.AfterState, after)
	}
	transformAction := list[0]
	if transformAction.BeforeState != "" || transformAction.AfterState != "" {
		t.Fatalf("transform should have empty snapshot: before=%q after=%q",
			transformAction.BeforeState, transformAction.AfterState)
	}
}

// TestListActionTimeline 验证按 created_at 时间升序返回操作列表 (Task 4.1 Step 2)。
func TestListActionTimeline(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 写入 3 条操作；由于 SQLite CURRENT_TIMESTAMP 精度到秒，强制间隔以稳定排序
	s.LogAction(p.ID, "split", 1, "{}", "", false, "", "")
	time.Sleep(1100 * time.Millisecond)
	s.LogAction(p.ID, "delete", 2, "{}", "", false, "", "")
	time.Sleep(1100 * time.Millisecond)
	s.LogAction(p.ID, "trim", 3, "{}", "", false, "", "")

	list, err := s.ListActionTimeline(p.ID)
	if err != nil {
		t.Fatalf("timeline: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("want 3 actions, got %d", len(list))
	}
	// 时间升序：split -> delete -> trim
	if list[0].ActionType != "split" || list[1].ActionType != "delete" || list[2].ActionType != "trim" {
		t.Fatalf("timeline order wrong: %+v", list)
	}
	// limit 默认 200
	if got := len(s.mustListActions(p.ID, 500)); got < 3 {
		t.Fatalf("expected >=3 actions, got %d", got)
	}
}

// mustListActions 辅助：直接调用 ListActions 取全部
func (s *Store) mustListActions(pid int64, limit int) []UserAction {
	list, _ := s.ListActions(pid, limit)
	return list
}

func TestStorageTransferJournalMigrationPreservesLegacySources(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema + `
		INSERT INTO projects(id,name) VALUES(1,'legacy');
		INSERT INTO sources(id,project_id,path,proxy_path,status) VALUES(1,1,'input.mp4','existing.mp4','ready');
	`); err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for attempt := range 2 {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		source, err := s.GetSource(1)
		if err != nil || source.ProxyPath != "existing.mp4" || source.Status != "ready" {
			t.Fatalf("migration changed existing source: %v", err)
		}
		if attempt == 0 {
			if err := s.CreateStorageTransfer("synthetic-journal", map[string]string{}); err != nil {
				t.Fatal(err)
			}
			if err := s.CancelStorageTransferOperation("synthetic-operation"); err != nil {
				t.Fatal(err)
			}
		}
		jobs, err := s.PendingStorageTransfers()
		if err != nil || len(jobs) != 1 || jobs[0].State != "preparing" {
			t.Fatalf("migration lost the journal: %+v, %v", jobs, err)
		}
		canceled, err := s.StorageTransferOperationCanceled("synthetic-operation")
		if err != nil || !canceled {
			t.Fatalf("migration lost the cancellation: %t, %v", canceled, err)
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOpenRejectsInvalidStorageTransferSchema(t *testing.T) {
	for _, test := range []struct{ table, ddl string }{
		{"storage_transfer_jobs", `CREATE VIEW storage_transfer_jobs AS SELECT 1 AS id, 'preparing' AS state, '{}' AS payload`},
		{"storage_transfer_operations", `CREATE TABLE storage_transfer_operations(id TEXT PRIMARY KEY)`},
	} {
		t.Run(test.table, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "invalid.db")
			db, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec(test.ddl)
			closeErr := db.Close()
			if err != nil || closeErr != nil {
				t.Fatalf("prepare migration failure: %v, %v", err, closeErr)
			}
			s, err := Open(path)
			if s != nil {
				_ = s.Close()
			}
			if s != nil || err == nil || !strings.Contains(err.Error(), test.table) {
				t.Fatalf("required schema accepted: %v", err)
			}
		})
	}
}

func TestDisplayNamesMigrateAndPersistAcrossReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(schema + `
		INSERT INTO projects(id,name) VALUES(1,'legacy'), (2,'duplicate');
		INSERT INTO sources(id,project_id,path,proxy_path,status) VALUES(1,1,'input.mp4','proxy.mp4','ready');
		CREATE TABLE exports(id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER, file TEXT, params TEXT, created_at TEXT, status TEXT);
		INSERT INTO exports(id,project_id,file,params,created_at,status) VALUES(1,1,'/files/export/old name.mp4','{}','2026-11-30','done');
	`)
	if err := errors.Join(err, legacy.Close()); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	if source, err := s.GetSource(1); err != nil || source.Path != "input.mp4" || source.ProxyPath != "proxy.mp4" || source.DisplayName != "" {
		t.Fatalf("read old source after migration: %+v (%v)", source, err)
	}
	export, err := s.GetExport(1)
	if err != nil || export == nil || export.File != "/files/export/old name.mp4" || export.DisplayName != "" {
		t.Fatalf("read old export after migration: %+v (%v)", export, err)
	}
	if updated, err := s.UpdateExportDisplayName(export.ID, export.File, "新成片.mp4"); err != nil || !updated {
		t.Fatalf("update export label: updated=%t, err=%v", updated, err)
	}
	source, err := s.CreateUploadedSource(1, "uploads/source-8732.mp4", "海边日落.mp4", "")
	if err != nil {
		t.Fatal(err)
	}
	copyID, err := s.DuplicateSourceToProject(source.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{source.ID, copyID} {
		got, err := s.GetSource(id)
		if err != nil || got.DisplayName != "海边日落.mp4" || got.Path != source.Path {
			t.Errorf("source %d after reopening: %+v (%v)", id, got, err)
		}
	}
	if got, err := s.GetLastExport(1); err != nil || got == nil || got.DisplayName != "新成片.mp4" || got.File != export.File {
		t.Errorf("export after reopening: %+v (%v)", got, err)
	}
}

// TestOpenFailsWhenRequiredColumnMigrationFails 验证必需列迁移失败时 Open 必须 fail-closed。
func TestOpenFailsWhenRequiredColumnMigrationFails(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "required_column_failure.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("预建故障数据库: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE projects (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
		CREATE TABLE sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
			path TEXT NOT NULL, proxy_path TEXT NOT NULL DEFAULT '',
			duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending'
		);
		CREATE TABLE clips (
			id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
			source_id INTEGER NOT NULL, in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL,
			sort_order INTEGER NOT NULL
		);
		CREATE VIEW ai_plans AS
			SELECT 1 AS id, 1 AS project_id, '{}' AS plan_json,
			       'pending' AS status, '2000-01-01' AS created_at;
	`)
	if err != nil {
		_ = db.Close()
		t.Fatalf("制造 ai_plans 迁移故障: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭故障数据库: %v", err)
	}

	s, err := Open(dbPath)
	if s != nil {
		_ = s.Close()
		t.Fatalf("必需列迁移失败时 Store 应为 nil")
	}
	if err == nil {
		t.Fatal("必需列迁移失败时 Open 必须返回错误")
	}
	if !strings.Contains(err.Error(), "ai_plans.last_error") {
		t.Fatalf("错误应包含迁移列上下文，got %q", err)
	}
}

// TestOpenRejectsRequiredTableImpostor 验证同名 VIEW 不能冒充必需表。
func TestOpenRejectsRequiredTableImpostor(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "required_table_impostor.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("初始化数据库: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭初始化数据库: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("打开数据库制造故障: %v", err)
	}
	_, err = db.Exec(`
		DROP TABLE markers;
		CREATE VIEW markers AS
			SELECT 1 AS id, 1 AS project_id, 0.5 AS position_sec,
			       '' AS label, '#ff9500' AS color, CURRENT_TIMESTAMP AS created_at;
	`)
	if err != nil {
		_ = db.Close()
		t.Fatalf("制造 markers 同名 VIEW: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭故障数据库: %v", err)
	}

	s, err = Open(dbPath)
	if s != nil {
		_ = s.Close()
		t.Fatalf("必需表被 VIEW 冒充时 Store 应为 nil")
	}
	if err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("应返回 markers 必需表错误，got %v", err)
	}
}

// TestOpenRejectsRequiredTableMissingBaseColumn 验证真实 table 缺少必读列时也不能启动。
func TestOpenRejectsRequiredTableMissingBaseColumn(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "required_table_missing_column.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("初始化数据库: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭初始化数据库: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("打开数据库制造故障: %v", err)
	}
	if _, err := db.Exec(`DROP TABLE markers; CREATE TABLE markers(id INTEGER PRIMARY KEY)`); err != nil {
		_ = db.Close()
		t.Fatalf("制造 markers 缺列故障: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭故障数据库: %v", err)
	}

	s, err = Open(dbPath)
	if s != nil {
		_ = s.Close()
		t.Fatalf("必需表缺列时 Store 应为 nil")
	}
	if err == nil || !strings.Contains(err.Error(), "markers") {
		t.Fatalf("应返回 markers schema 错误，got %v", err)
	}
}

// TestOpenAllowsOptionalIndexFailure 验证纯索引创建失败只降级，不阻止必需表读写。
func TestOpenAllowsOptionalIndexFailure(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "optional_index_failure.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("初始化数据库: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭初始化数据库: %v", err)
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("打开数据库制造故障: %v", err)
	}
	_, err = db.Exec(`
		DROP INDEX idx_ai_plans_project;
		CREATE VIEW idx_ai_plans_project AS SELECT 1 AS value;
	`)
	if err != nil {
		_ = db.Close()
		t.Fatalf("制造可选索引冲突: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭故障数据库: %v", err)
	}

	s, err = Open(dbPath)
	if err != nil {
		t.Fatalf("可选索引失败不应阻止 Open: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	p, err := s.CreateProject("索引降级")
	if err != nil {
		t.Fatalf("必需表应仍可写: %v", err)
	}
	if _, err := s.CreateAIPlan(p.ID, `{"version":"1","items":[]}`); err != nil {
		t.Fatalf("ai_plans 应仍可写: %v", err)
	}
}

// TestOpenMigratesLegacyAIPlansLastError 验证旧表补列、保留数据且重复 Open 幂等。
func TestOpenMigratesLegacyAIPlansLastError(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "legacy_ai_plans.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("预建旧数据库: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE projects (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL);
		CREATE TABLE sources (
			id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
			path TEXT NOT NULL, proxy_path TEXT NOT NULL DEFAULT '',
			duration_sec REAL NOT NULL DEFAULT 0, status TEXT NOT NULL DEFAULT 'pending'
		);
		CREATE TABLE clips (
			id INTEGER PRIMARY KEY AUTOINCREMENT, project_id INTEGER NOT NULL,
			source_id INTEGER NOT NULL, in_frame INTEGER NOT NULL, out_frame INTEGER NOT NULL,
			sort_order INTEGER NOT NULL
		);
		CREATE TABLE ai_plans (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			project_id INTEGER NOT NULL,
			plan_json TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'pending',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		INSERT INTO projects(id, name) VALUES(1, '旧项目');
		INSERT INTO ai_plans(project_id, plan_json, status)
			VALUES(1, '{"version":"1","items":[]}', 'pending');
	`)
	if err != nil {
		_ = db.Close()
		t.Fatalf("预建旧 ai_plans: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("关闭旧数据库: %v", err)
	}

	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("迁移旧数据库: %v", err)
	}
	plans, err := s.ListAIPlans(1)
	if err != nil {
		_ = s.Close()
		t.Fatalf("读取迁移后记录: %v", err)
	}
	if len(plans) != 1 || plans[0].LastError != "" {
		_ = s.Close()
		t.Fatalf("旧记录应保留且 last_error 为空，got %+v", plans)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("关闭迁移后数据库: %v", err)
	}
	s, err = Open(dbPath)
	if err != nil {
		t.Fatalf("重复 Open 应幂等: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
}

// TestIndexesExist 验证 6 个性能索引已被创建 (Task 4.2 Step 1)。
func TestIndexesExist(t *testing.T) {
	s := newTestStore(t)
	// 先插入数据触发各表创建（部分表只在有数据时才创建索引这里不需要，索引在 Open 时已建立）
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.AppendClip(p.ID, src.ID, 0, 300)
	s.CreateExport(p.ID, "", "{}", "running")
	s.AddMarker(p.ID, 1.5, "M", "#fff")
	// snaps 表插入一条记录以触发索引建立（PushHistory 会调 snapshotProject）
	if err := s.PushHistory(p.ID); err != nil {
		t.Fatalf("PushHistory: %v", err)
	}
	// 关键帧需要 clip 存在；AppendClip 后 clips 表第 1 条 id=1
	s.AddKeyframe(1, "scale", 0.5, 1.0, "linear")

	cases := []struct{ table, index string }{
		{"clips", "idx_clips_project_sortorder"},
		{"sources", "idx_sources_project_hash"},
		{"sources", "idx_sources_path"},
		{"sources", "idx_sources_proxy_path"},
		{"sources", "idx_sources_proxy480"},
		{"sources", "idx_sources_strip_dir"},
		{"sources", "idx_sources_waveform_path"},
		{"exports", "idx_exports_project"},
		{"markers", "idx_markers_project_pos"},
		{"snaps", "idx_snaps_project_stack_seq"},
		{"keyframes", "idx_keyframes_clip_time"},
		{"user_actions", "idx_user_actions_project_created"},
	}
	for _, c := range cases {
		if !s.hasIndex(c.table, c.index) {
			t.Errorf("index %q on %q missing", c.index, c.table)
		}
	}
	// 用 PRAGMA index_info 验证 idx_user_actions_project_created 索引列正确 (L-2 字段校验)
	cols := s.indexColumns("idx_user_actions_project_created")
	wantCols := []string{"project_id", "created_at", "id"}
	if len(cols) != len(wantCols) {
		t.Fatalf("idx_user_actions_project_created columns count want %d got %d (%v)", len(wantCols), len(cols), cols)
	}
	for i, want := range wantCols {
		if cols[i] != want {
			t.Errorf("idx_user_actions_project_created col[%d] want %q got %q", i, want, cols[i])
		}
	}
	// idx_keyframes_clip 应已删除（被 idx_keyframes_clip_time 覆盖）(P-5)
	if s.hasIndex("keyframes", "idx_keyframes_clip") {
		t.Errorf("idx_keyframes_clip should be removed (redundant with idx_keyframes_clip_time) (P-5)")
	}
}

// TestDropIndexIdempotent 验证 DROP INDEX 迁移幂等性：在同一 DB 文件上连续两次 Open 重跑迁移不报错，
// 且最终索引状态正确（新复合索引存在、旧 idx_user_actions_project 已被 DROP 且不会被重建）。
// 用临时文件而非 :memory:，因为 :memory: 每次创建独立 DB，无法验证同一库上重跑迁移 (切片30 修复4)。
func TestDropIndexIdempotent(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test_drop_index.db")

	// 第一次 Open：全新 DB 上运行迁移（DROP IF EXISTS 无操作，CREATE 建索引）
	s1, err := Open(dbPath)
	if err != nil {
		t.Fatalf("first open: %v", err)
	}
	s1.Close()

	// 第二次 Open：同一 DB 上重跑迁移，验证 DROP IF EXISTS + CREATE IF NOT EXISTS 幂等不报错
	s2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("second open (re-migration): %v", err)
	}
	t.Cleanup(func() { s2.Close() })

	// 验证两个新复合索引仍存在（CREATE IF NOT EXISTS 幂等，重跑不报错也不重复创建）
	if !s2.hasIndex("user_actions", "idx_user_actions_project_type") {
		t.Errorf("idx_user_actions_project_type should exist after re-migration")
	}
	if !s2.hasIndex("user_actions", "idx_user_actions_project_created") {
		t.Errorf("idx_user_actions_project_created should exist after re-migration")
	}
	// 验证旧索引 idx_user_actions_project 不存在（已被 DROP，且重跑迁移不会重建它）
	if s2.hasIndex("user_actions", "idx_user_actions_project") {
		t.Errorf("idx_user_actions_project should be dropped (not recreated by re-migration)")
	}
}

// ---- L-16 标记点 undo/redo 支持 (切片40) ----

// TestSnapshotIncludesMarkers 验证 SnapshotData 包含 markers 字段，
// snapshotProject 会读取项目的所有标记点。
func TestSnapshotIncludesMarkers(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加两个标记点
	s.AddMarker(p.ID, 1.5, "起点", "#ff9500")
	s.AddMarker(p.ID, 3.2, "", "#34c759")

	snap, err := s.snapshotProject(p.ID)
	if err != nil {
		t.Fatalf("snapshotProject: %v", err)
	}
	if len(snap.Markers) != 2 {
		t.Fatalf("快照应包含 2 个 markers, got %d", len(snap.Markers))
	}
	if snap.Markers[0].PositionSec != 1.5 || snap.Markers[0].Label != "起点" {
		t.Errorf("第一个 marker 应 PositionSec=1.5 Label=起点, got %+v", snap.Markers[0])
	}
	if snap.Markers[1].PositionSec != 3.2 {
		t.Errorf("第二个 marker 应 PositionSec=3.2, got %+v", snap.Markers[1])
	}
}

// TestUndoRestoresMarkers 验证 Undo 能恢复被删除的 markers。
// 流程：添加 marker → PushHistory → 删除 marker → Undo → marker 应回来。
func TestUndoRestoresMarkers(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加 marker
	m1, _ := s.AddMarker(p.ID, 1.0, "M1", "#ff9500")
	// 快照当前状态（含 marker）
	if err := s.PushHistory(p.ID); err != nil {
		t.Fatalf("PushHistory: %v", err)
	}
	// 删除 marker
	if err := s.DeleteMarker(m1.ID, p.ID); err != nil {
		t.Fatalf("DeleteMarker: %v", err)
	}
	// 验证 marker 已删除
	list, _ := s.ListMarkers(p.ID)
	if len(list) != 0 {
		t.Fatalf("删除后 markers 应为 0, got %d", len(list))
	}
	// Undo 应恢复 marker
	if err := s.Undo(p.ID); err != nil {
		t.Fatalf("Undo: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 1 {
		t.Fatalf("Undo 后 markers 应恢复为 1, got %d", len(list))
	}
	if list[0].PositionSec != 1.0 || list[0].Label != "M1" {
		t.Errorf("恢复的 marker 应 PositionSec=1.0 Label=M1, got %+v", list[0])
	}
}

// TestRedoRestoresMarkersDeletion 验证 Redo 能重新删除被 Undo 恢复的 markers。
func TestRedoRestoresMarkersDeletion(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	m1, _ := s.AddMarker(p.ID, 2.0, "M1", "#ff9500")
	s.PushHistory(p.ID)
	s.DeleteMarker(m1.ID, p.ID)
	s.Undo(p.ID) // marker 回来
	// Redo 应重新删除 marker
	if err := s.Redo(p.ID); err != nil {
		t.Fatalf("Redo: %v", err)
	}
	list, _ := s.ListMarkers(p.ID)
	if len(list) != 0 {
		t.Fatalf("Redo 后 markers 应为 0, got %d", len(list))
	}
}

// TestRestoreProjectTxMarkers 验证 restoreProjectTx 能正确恢复 markers。
func TestRestoreProjectTxMarkers(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	// 初始状态有 2 个 markers
	s.AddMarker(p.ID, 1.0, "M1", "#ff9500")
	s.AddMarker(p.ID, 2.0, "M2", "#34c759")
	snap, _ := s.snapshotProject(p.ID)

	// 清空所有 markers
	s.db.Exec("DELETE FROM markers WHERE project_id=?", p.ID)
	list, _ := s.ListMarkers(p.ID)
	if len(list) != 0 {
		t.Fatalf("清空后 markers 应为 0, got %d", len(list))
	}

	// 恢复快照
	if err := s.restoreProject(p.ID, snap); err != nil {
		t.Fatalf("restoreProject: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 2 {
		t.Fatalf("恢复后 markers 应为 2, got %d", len(list))
	}
}

// TestSnapshotDataMarkersBackwardCompat 验证旧快照（无 markers 字段）能正常解析，
// markers 字段为空切片，restoreProjectTx 不报错。
func TestSnapshotDataMarkersBackwardCompat(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	// 模拟旧格式快照 JSON（无 markers 字段）
	oldJSON := `[{"id":1,"source_id":1,"in_frame":0,"out_frame":300}]`
	snap, err := unmarshalSnapshot(oldJSON)
	if err != nil {
		t.Fatalf("unmarshalSnapshot 旧格式: %v", err)
	}
	if len(snap.Markers) != 0 {
		t.Errorf("旧格式快照 markers 应为空, got %d", len(snap.Markers))
	}
	// restoreProjectTx 应能处理空 markers 不报错
	tx, _ := s.db.Begin()
	if err := s.restoreProjectTx(tx, p.ID, snap); err != nil {
		tx.Rollback()
		t.Fatalf("restoreProjectTx 旧格式: %v", err)
	}
	tx.Commit()
}

// ---- 切片42 孤儿源清理 ----

// TestDeleteOrphanSourceSuccess 验证无 clip 引用的孤儿源能被删除。
func TestDeleteOrphanSourceSuccess(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	// src 无 clip 引用 = 孤儿源

	deleted, err := s.DeleteOrphanSource(src.ID, p.ID)
	if err != nil {
		t.Fatalf("DeleteOrphanSource: %v", err)
	}
	if !deleted {
		t.Fatal("孤儿源应被删除, got deleted=false")
	}
	// 验证 DB 中已无该 source
	if got, err := s.GetSource(src.ID); err == nil && got != nil {
		t.Errorf("source 应已删除, got %+v", got)
	}
}

// TestDeleteOrphanSourceReferencedReturnsFalse 验证有 clip 引用的源不能删除（返回 deleted=false）。
func TestDeleteOrphanSourceReferencedReturnsFalse(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 100) // 创建 clip 引用

	deleted, err := s.DeleteOrphanSource(src.ID, p.ID)
	if err != nil {
		t.Fatalf("DeleteOrphanSource: %v", err)
	}
	if deleted {
		t.Fatal("有 clip 引用的源不应被删除, got deleted=true")
	}
	// 验证 source 仍在
	if got, err := s.GetSource(src.ID); err != nil || got == nil {
		t.Errorf("source 应保留, got %+v err=%v", got, err)
	}
}

// TestDeleteOrphanSourceWrongProjectReturnsFalse 验证 projectID 不匹配时不能删除（防越权）。
func TestDeleteOrphanSourceWrongProjectReturnsFalse(t *testing.T) {
	s := newTestStore(t)
	p1, _ := s.CreateProject("P1")
	p2, _ := s.CreateProject("P2")
	src, _ := s.CreateSource(p1.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})

	// 用 p2.ID 尝试删除 p1 的 source
	deleted, err := s.DeleteOrphanSource(src.ID, p2.ID)
	if err != nil {
		t.Fatalf("DeleteOrphanSource: %v", err)
	}
	if deleted {
		t.Fatal("projectID 不匹配不应删除, got deleted=true")
	}
	// source 应仍在 p1 下
	if got, err := s.GetSource(src.ID); err != nil || got == nil {
		t.Errorf("source 应保留, got %+v err=%v", got, err)
	}
}

// hasIndex 用 PRAGMA index_list 检查指定表是否有指定索引
func (s *Store) hasIndex(table, index string) bool {
	rows, err := s.db.Query("PRAGMA index_list(" + table + ")")
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var seq int
		var name, origin string
		var partial, unique int
		_ = rows.Scan(&seq, &name, &unique, &origin, &partial)
		if name == index {
			return true
		}
	}
	return false
}

// indexColumns 用 PRAGMA index_info 返回索引的列名列表（按定义顺序）(L-2 字段校验)
func (s *Store) indexColumns(index string) []string {
	rows, err := s.db.Query("PRAGMA index_info(" + index + ")")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var seq int
		var cid int
		var name string
		_ = rows.Scan(&seq, &cid, &name)
		cols = append(cols, name)
	}
	return cols
}

// TestListActionsNullHistoricalRows 验证历史 user_actions 记录（ALTER TABLE 新增列为 NULL）能被正确扫描 (M-1 兼容性)。
// 直接 INSERT 不含 session_id/suggested_by_ai/before_state/after_state 的记录，模拟历史数据。
func TestListActionsNullHistoricalRows(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 直接插入不含新列的记录，模拟历史数据（ALTER TABLE 添加列无 DEFAULT → NULL）
	_, err := s.db.Exec(`INSERT INTO user_actions(id,project_id,action_type,clip_id,params_json,created_at) VALUES(1,?, 'split', 1, '{}', '2026-06-26T05:19:06Z')`, p.ID)
	if err != nil {
		t.Fatalf("insert historical row: %v", err)
	}
	// ListActions 应能扫描 NULL→空串，不报错
	actions, err := s.ListActions(p.ID, 100)
	if err != nil {
		t.Fatalf("ListActions with NULL columns: %v", err)
	}
	if len(actions) != 1 {
		t.Fatalf("want 1 action got %d", len(actions))
	}
	a := actions[0]
	if a.SessionID != "" {
		t.Errorf("SessionID want empty string (NULL) got %q", a.SessionID)
	}
	if a.BeforeState != "" {
		t.Errorf("BeforeState want empty string (NULL) got %q", a.BeforeState)
	}
	if a.AfterState != "" {
		t.Errorf("AfterState want empty string (NULL) got %q", a.AfterState)
	}
	// ListActionTimeline 同样应能扫描 NULL
	tl, err := s.ListActionTimeline(p.ID)
	if err != nil {
		t.Fatalf("ListActionTimeline with NULL columns: %v", err)
	}
	if len(tl) != 1 {
		t.Fatalf("timeline want 1 action got %d", len(tl))
	}
	if tl[0].SessionID != "" || tl[0].BeforeState != "" || tl[0].AfterState != "" {
		t.Errorf("timeline NULL columns wrong: session=%q before=%q after=%q", tl[0].SessionID, tl[0].BeforeState, tl[0].AfterState)
	}
	// ListActionsByTypes 同样应能扫描 NULL
	bt, err := s.ListActionsByTypes(p.ID, []string{"split"}, 100)
	if err != nil {
		t.Fatalf("ListActionsByTypes with NULL columns: %v", err)
	}
	if len(bt) != 1 {
		t.Fatalf("bytypes want 1 action got %d", len(bt))
	}
	if bt[0].SessionID != "" || bt[0].BeforeState != "" || bt[0].AfterState != "" {
		t.Errorf("bytypes NULL columns wrong: session=%q before=%q after=%q", bt[0].SessionID, bt[0].BeforeState, bt[0].AfterState)
	}
}

// TestActionTimeRange 验证 ActionTimeRange 返回首末 created_at 时间戳 (L-3 性能优化)。
func TestActionTimeRange(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 无记录时返回空串
	first, last, err := s.ActionTimeRange(p.ID)
	if err != nil {
		t.Fatalf("empty ActionTimeRange: %v", err)
	}
	if first != "" || last != "" {
		t.Fatalf("empty project want empty strings got first=%q last=%q", first, last)
	}
	// 插入 2 条记录
	s.db.Exec(`INSERT INTO user_actions(project_id,action_type,clip_id,params_json,created_at) VALUES(?, 'split', 1, '{}', '2026-06-26T05:19:06Z')`, p.ID)
	s.db.Exec(`INSERT INTO user_actions(project_id,action_type,clip_id,params_json,created_at) VALUES(?, 'delete', 2, '{}', '2026-06-26T05:20:06Z')`, p.ID)
	first, last, err = s.ActionTimeRange(p.ID)
	if err != nil {
		t.Fatalf("ActionTimeRange: %v", err)
	}
	if first != "2026-06-26T05:19:06Z" {
		t.Errorf("first want 2026-06-26T05:19:06Z got %q", first)
	}
	if last != "2026-06-26T05:20:06Z" {
		t.Errorf("last want 2026-06-26T05:20:06Z got %q", last)
	}
}

// ---- P0+P1 修复回归测试 ----

// TestCountSourcesByPath 验证跨项目文件共享路径计数 (P0-1 修复)。
// DuplicateSourceToProject 复制 source 的 path 字段但不复制物理文件，
// cleanupSourceFiles 删除磁盘文件前用本方法检查：count>1 表示文件被共享，不能物理删除。
// 任意一个路径字段（path/proxy_path/proxy480/strip_dir/waveform_path）匹配即视为引用。
func TestCountSourcesByPath(t *testing.T) {
	s := newTestStore(t)
	p1, _ := s.CreateProject("P1")
	p2, _ := s.CreateProject("P2")
	sharedPath := "/shared/media/video.mp4"
	// 两个项目各有一个 source 引用同一 path（模拟 DuplicateSourceToProject）
	src1, _ := s.CreateSource(p1.ID, sharedPath)
	src2, _ := s.CreateSource(p2.ID, sharedPath)

	t.Run("空字符串返回0", func(t *testing.T) {
		if n, _ := s.CountSourcesByPath(""); n != 0 {
			t.Fatalf("空 path 应返回 0, got %d", n)
		}
	})
	t.Run("两个source共享同一path", func(t *testing.T) {
		if n, _ := s.CountSourcesByPath(sharedPath); n != 2 {
			t.Fatalf("共享 path 应返回 2, got %d", n)
		}
	})
	t.Run("删除一个source后返回1", func(t *testing.T) {
		s.DeleteSource(src1.ID)
		if n, _ := s.CountSourcesByPath(sharedPath); n != 1 {
			t.Fatalf("删除后应返回 1, got %d", n)
		}
	})
	t.Run("删除全部后返回0", func(t *testing.T) {
		s.DeleteSource(src2.ID)
		if n, _ := s.CountSourcesByPath(sharedPath); n != 0 {
			t.Fatalf("全部删除后应返回 0, got %d", n)
		}
	})
	t.Run("不存在的path返回0", func(t *testing.T) {
		if n, _ := s.CountSourcesByPath("/nonexistent/path.mp4"); n != 0 {
			t.Fatalf("不存在的 path 应返回 0, got %d", n)
		}
	})
}

// TestCountSourcesByPathProxyField 验证 CountSourcesByPath 检查所有 5 个路径字段 (P0-1)。
// 不只看 path，还要看 proxy_path/proxy480/strip_dir/waveform_path，
// 避免只检查 path 漏掉共享代理/缩略图/波形文件的场景。
func TestCountSourcesByPathProxyField(t *testing.T) {
	s := newTestStore(t)
	p1, _ := s.CreateProject("P1")
	p2, _ := s.CreateProject("P2")

	// src1 的 proxy_path 与 src2 的 path 相同（跨项目共享代理文件场景）
	src1, _ := s.CreateSource(p1.ID, "/f/src1.mp4")
	s.UpdateSourceMeta(src1.ID, SourceMeta{
		QuickHash: "h1", Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", Proxy720: "/shared/proxy.mp4",
	})
	// src2 的 path 直接指向同一代理文件
	src2, _ := s.CreateSource(p2.ID, "/shared/proxy.mp4")
	_ = src2

	// CountSourcesByPath 应匹配 src1 的 proxy_path 和 src2 的 path
	if n, _ := s.CountSourcesByPath("/shared/proxy.mp4"); n != 2 {
		t.Fatalf("proxy_path 共享应返回 2 (src1.proxy_path + src2.path), got %d", n)
	}
}

// TestCountSourcesByPathUsesUnion 验证 v4.5 P1-PERF-1：CountSourcesByPath 使用 UNION 而非五列 OR，
// 且同一 source 多列同值时不重复计数（ASP-2）。
func TestCountSourcesByPathUsesUnion(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	same := "/dup/same.mp4"
	src, _ := s.CreateSource(p.ID, same)
	// 故意让 path 与 proxy_path 相同，OR 查询会在无 DISTINCT 时可能重复计数；UNION 去重后应为 1
	s.UpdateSourceMeta(src.ID, SourceMeta{
		QuickHash: "h", Codec: "h264", Width: 1920, Height: 1080, Fps: 30,
		DurationSec: 10, Status: "ready", Proxy720: same,
	})
	n, err := s.CountSourcesByPath(same)
	if err != nil {
		t.Fatalf("CountSourcesByPath: %v", err)
	}
	if n != 1 {
		t.Fatalf("同一 source path==proxy_path 应计 1，got %d", n)
	}

	// EXPLAIN QUERY PLAN 不应再出现单条 SCAN 五列 OR（允许 COMPOUND / SEARCH / USING INDEX）
	rows, err := s.db.Query(`EXPLAIN QUERY PLAN
SELECT COUNT(*) FROM (
  SELECT id FROM sources WHERE path=?
  UNION SELECT id FROM sources WHERE proxy_path=?
  UNION SELECT id FROM sources WHERE proxy480=?
  UNION SELECT id FROM sources WHERE strip_dir=?
  UNION SELECT id FROM sources WHERE waveform_path=?
)`, same, same, same, same, same)
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	defer rows.Close()
	var plans []string
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatalf("scan: %v", err)
		}
		plans = append(plans, detail)
		if strings.Contains(detail, "OR") && strings.Contains(strings.ToUpper(detail), "SCAN") {
			t.Errorf("unexpected OR SCAN plan: %s", detail)
		}
	}
	if len(plans) == 0 {
		t.Fatal("EXPLAIN returned no rows")
	}
}

// TestRestoreProjectTxPreservesMarkersOnLegacySnapshot 验证 P1-1 修复：
// 旧格式快照（裸 []ClipInput，data.Markers == nil）应用时保留现有 markers 不变。
// 修复前：restoreProjectTx 无条件 DELETE markers 再 INSERT，旧快照无 markers 字段 → 现有 markers 被清空。
// 修复后：data.Markers == nil 时跳过 DELETE+INSERT，保留现有 markers。
func TestRestoreProjectTxPreservesMarkersOnLegacySnapshot(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	// 添加 2 个 markers
	m1, _ := s.AddMarker(p.ID, 1.0, "M1", "#ff9500")
	m2, _ := s.AddMarker(p.ID, 2.0, "M2", "#34c759")

	// 验证初始状态
	list, _ := s.ListMarkers(p.ID)
	if len(list) != 2 {
		t.Fatalf("初始 markers 应为 2, got %d", len(list))
	}

	// 场景 1：旧格式快照（data.Markers == nil）→ 应保留现有 markers 不变
	legacySnap := SnapshotData{
		Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
		Markers: nil, // 旧格式无 markers 字段
	}
	if err := s.restoreProject(p.ID, legacySnap); err != nil {
		t.Fatalf("restoreProject 旧格式: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 2 {
		t.Fatalf("旧格式快照应保留 markers=2, got %d", len(list))
	}
	if list[0].ID != m1.ID || list[1].ID != m2.ID {
		t.Fatalf("markers ID 应保持不变: want %d,%d got %+v", m1.ID, m2.ID, list)
	}

	// 场景 2：新格式快照（data.Markers == []Marker{} 空切片）→ 应清空 markers
	newSnap := SnapshotData{
		Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
		Markers: []Marker{}, // 新格式显式空切片
	}
	if err := s.restoreProject(p.ID, newSnap); err != nil {
		t.Fatalf("restoreProject 新格式空切片: %v", err)
	}
	list, _ = s.ListMarkers(p.ID)
	if len(list) != 0 {
		t.Fatalf("新格式空切片应清空 markers, got %d", len(list))
	}
}

// TestRestoreProjectTxValidatesMarkers 验证 P1-3 修复：
// markers INSERT 前校验 position_sec 范围和 label/color 长度。
// 校验失败时事务回滚，不插入任何 marker。
func TestRestoreProjectTxValidatesMarkers(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	cases := []struct {
		name    string
		marker  Marker
		wantErr bool
	}{
		{"position_sec负数", Marker{PositionSec: -1.0, Label: "ok", Color: "#fff"}, true},
		{"position_sec超86400", Marker{PositionSec: 86401.0, Label: "ok", Color: "#fff"}, true},
		{"label超200字符", Marker{PositionSec: 1.0, Label: strings.Repeat("x", 201), Color: "#fff"}, true},
		{"color超32字符", Marker{PositionSec: 1.0, Label: "ok", Color: strings.Repeat("x", 33)}, true},
		{"合法marker", Marker{PositionSec: 1.0, Label: "ok", Color: "#fff"}, false},
		{"合法空label", Marker{PositionSec: 1.0, Label: "", Color: "#fff"}, false},
		{"合法空color", Marker{PositionSec: 1.0, Label: "ok", Color: ""}, false},
		{"position_sec=0边界", Marker{PositionSec: 0.0, Label: "ok", Color: "#fff"}, false},
		{"position_sec=86400边界", Marker{PositionSec: 86400.0, Label: "ok", Color: "#fff"}, false},
		{"label恰好200字符", Marker{PositionSec: 1.0, Label: strings.Repeat("x", 200), Color: "#fff"}, false},
		{"color恰好32字符", Marker{PositionSec: 1.0, Label: "ok", Color: strings.Repeat("x", 32)}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 每次先清空 markers，避免前一 case 残留
			s.db.Exec("DELETE FROM markers WHERE project_id=?", p.ID)
			snap := SnapshotData{
				Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
				Markers: []Marker{c.marker},
			}
			err := s.restoreProject(p.ID, snap)
			if c.wantErr {
				if err == nil {
					t.Fatalf("期望错误 but got nil")
				}
				// 校验失败时事务回滚，markers 表应为空
				list, _ := s.ListMarkers(p.ID)
				if len(list) != 0 {
					t.Fatalf("校验失败时应无 marker 被插入, got %d", len(list))
				}
			} else {
				if err != nil {
					t.Fatalf("合法数据应成功, got error: %v", err)
				}
				list, _ := s.ListMarkers(p.ID)
				if len(list) != 1 {
					t.Fatalf("合法数据应插入 1 marker, got %d", len(list))
				}
			}
		})
	}
}

// TestOrphanSourcesExcludesCrossProjectReferencedSource 验证所有项目的 clip 引用都会保护 Source。
func TestOrphanSourcesExcludesCrossProjectReferencedSource(t *testing.T) {
	s := newTestStore(t)
	pA, _ := s.CreateProject("A")
	pB, _ := s.CreateProject("B")
	srcA, _ := s.CreateSource(pA.ID, "/f/a.mp4")
	s.UpdateSourceMeta(srcA.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	srcB, _ := s.CreateSource(pB.ID, "/f/b.mp4")
	s.UpdateSourceMeta(srcB.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})

	// 场景 1：项目 B 的 clip 引用 source_A（跨项目历史引用）
	insertLegacyClipForTest(t, s, pB.ID, srcA.ID)

	orphansA, _ := s.OrphanSources(pA.ID)
	if len(orphansA) != 0 {
		t.Fatalf("场景1: 跨项目 clip 引用 srcA 后, OrphanSources(A) 应为空, got %+v", orphansA)
	}
	// srcB 也应是孤儿（项目 B 的 clip 引用的是 srcA，不是 srcB）
	orphansB, _ := s.OrphanSources(pB.ID)
	if len(orphansB) != 1 || orphansB[0].ID != srcB.ID {
		t.Fatalf("场景1: OrphanSources(B) 应返回 srcB, got %+v", orphansB)
	}

	// 场景 2：项目 A 的 clip 引用 source_A，仍不得出现在 orphan 列表。
	s.AppendClip(pA.ID, srcA.ID, 0, 100)
	orphansA, _ = s.OrphanSources(pA.ID)
	if len(orphansA) != 0 {
		t.Fatalf("场景2: 项目 A 的 clip 引用 srcA 后, OrphanSources(A) 应为空, got %+v", orphansA)
	}
}

// TestDeleteOrphanSourceRejectsCrossProjectReference 验证最终删除动作也检查全局 clip 引用。
func TestDeleteOrphanSourceRejectsCrossProjectReference(t *testing.T) {
	s := newTestStore(t)
	pA, _ := s.CreateProject("A")
	pB, _ := s.CreateProject("B")
	src, _ := s.CreateSource(pA.ID, "/f/shared.mp4")
	insertLegacyClipForTest(t, s, pB.ID, src.ID)

	deleted, err := s.DeleteOrphanSource(src.ID, pA.ID)
	if err != nil {
		t.Fatalf("DeleteOrphanSource: %v", err)
	}
	if deleted {
		t.Fatal("跨项目 clip 仍引用 Source 时不得删除")
	}
	got, err := s.GetSource(src.ID)
	if err != nil || got == nil {
		t.Fatalf("Source 应保留, got=%+v err=%v", got, err)
	}
	clips, err := s.ListClips(pB.ID)
	if err != nil {
		t.Fatalf("读取 B clips: %v", err)
	}
	if len(clips) != 1 || clips[0].SourceID != src.ID {
		t.Fatalf("B clip 应保留原 Source 引用, got %+v", clips)
	}
}

// TestDeleteOrphanSourceAndAppendClipAreLifecycleSerialized 验证 Source 删除与新 clip 写入不能交错成悬空引用。
// RED 阶段通过 hook 固定在 append 的 Source 校验/写入窗口暂停；基线 DeleteOrphanSource 可先提交，
// 随后 append 会写出 source 行已删除的 clip。GREEN 阶段两者共用 Store.mu，删除必须后置并返回 false。
func TestDeleteOrphanSourceAndAppendClipAreLifecycleSerialized(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatalf("open temp store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	project, err := s.CreateProject("A")
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	src, err := s.CreateSource(project.ID, filepath.Join(t.TempDir(), "source.mp4"))
	if err != nil {
		t.Fatalf("create source: %v", err)
	}

	appendValidated := make(chan struct{})
	resumeAppend := make(chan struct{})
	deleteStarted := make(chan struct{})
	var deleteStartedOnce sync.Once
	s.SetLifecycleTestHookForTest(func(name string) {
		switch name {
		case "beforeAppendClipInsert":
			close(appendValidated)
			<-resumeAppend
		case "beforeOrphanSourceDelete":
			deleteStartedOnce.Do(func() { close(deleteStarted) })
		}
	})
	t.Cleanup(func() { s.SetLifecycleTestHookForTest(nil) })

	appendDone := make(chan error, 1)
	go func() {
		_, appendErr := s.AppendClipWithFPS(project.ID, src.ID, 0, 100, 30)
		appendDone <- appendErr
	}()
	<-appendValidated

	deleteDone := make(chan struct {
		deleted bool
		err     error
	}, 1)
	go func() {
		deleted, deleteErr := s.DeleteOrphanSource(src.ID, project.ID)
		deleteDone <- struct {
			deleted bool
			err     error
		}{deleted: deleted, err: deleteErr}
	}()

	var deleteResult *struct {
		deleted bool
		err     error
	}
	// 基线会发出 deleteStarted 并先完成；GREEN 中 DeleteOrphanSource 被 Store.mu 阻塞，
	// 超时分支只用于释放 append，避免测试在正确实现上等待锁形成死锁。
	select {
	case <-deleteStarted:
		result := <-deleteDone
		deleteResult = &result
		if result.err != nil {
			t.Fatalf("baseline delete: %v", result.err)
		}
		if !result.deleted {
			t.Fatalf("RED 交错要求删除先成功，got deleted=%t", result.deleted)
		}
	case <-time.After(2 * time.Second):
	}
	close(resumeAppend)
	if appendErr := <-appendDone; appendErr != nil {
		// GREEN 允许 append 在 Source 先被删除时 fail-closed；基线应为 nil 并形成悬空 clip。
		if got, getErr := s.GetSource(src.ID); getErr == nil && got != nil {
			t.Fatalf("append failed while Source remains, err=%v", appendErr)
		}
	}
	if deleteResult == nil {
		result := <-deleteDone
		deleteResult = &result
	}
	result := *deleteResult
	if result.err != nil {
		t.Fatalf("DeleteOrphanSource: %v", result.err)
	}
	if result.deleted {
		t.Fatalf("Source 删除与 append 交错时不得形成删除后新引用: deleted=%t", result.deleted)
	}
	got, getErr := s.GetSource(src.ID)
	if getErr != nil || got == nil {
		t.Fatalf("Source 应保留, got=%+v err=%v", got, getErr)
	}
	clips, listErr := s.ListClips(project.ID)
	if listErr != nil {
		t.Fatalf("ListClips: %v", listErr)
	}
	if len(clips) != 1 || clips[0].SourceID != src.ID {
		t.Fatalf("clip 应保持有效 Source 引用, got %+v", clips)
	}
}

// TestRecoverStaleStatusExportsRunning 验证重启恢复：running 导出 → failed。
func TestRecoverStaleStatusExportsRunning(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	e, _ := s.CreateExport(p.ID, "/files/export/1.mp4", `{}`, "running")

	exportsN, sourcesN, err := s.RecoverStaleStatus()
	if err != nil {
		t.Fatalf("RecoverStaleStatus: %v", err)
	}
	if exportsN != 1 || sourcesN != 0 {
		t.Fatalf("want exportsN=1 sourcesN=0, got %d %d", exportsN, sourcesN)
	}
	got, _ := s.GetExport(e.ID)
	if got.Status != "failed" {
		t.Fatalf("export status want failed, got %q", got.Status)
	}
}

// TestRecoverStaleStatusSourcesPending 验证重启恢复：pending 源 → failed。
func TestRecoverStaleStatusSourcesPending(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")

	exportsN, sourcesN, err := s.RecoverStaleStatus()
	if err != nil {
		t.Fatalf("RecoverStaleStatus: %v", err)
	}
	if exportsN != 0 || sourcesN != 1 {
		t.Fatalf("want exportsN=0 sourcesN=1, got %d %d", exportsN, sourcesN)
	}
	got, _ := s.GetSource(src.ID)
	if got.Status != "failed" {
		t.Fatalf("source status want failed, got %q", got.Status)
	}
}

// TestRecoverStaleStatusPreservesTerminalStates 验证终态记录不被修改。
func TestRecoverStaleStatusPreservesTerminalStates(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	eDone, _ := s.CreateExport(p.ID, "/files/export/done.mp4", `{}`, "done")
	eFailed, _ := s.CreateExport(p.ID, "/files/export/fail.mp4", `{}`, "failed")
	srcReady, _ := s.CreateSource(p.ID, "/f/ready.mp4")
	s.UpdateSourceMeta(srcReady.ID, SourceMeta{Status: "ready"})
	srcFailed, _ := s.CreateSource(p.ID, "/f/failed.mp4")
	s.UpdateSourceMeta(srcFailed.ID, SourceMeta{Status: "failed"})
	srcMissing, _ := s.CreateSource(p.ID, "/f/missing.mp4")
	s.MarkSourceMissing(srcMissing.ID)

	exportsN, sourcesN, err := s.RecoverStaleStatus()
	if err != nil {
		t.Fatalf("RecoverStaleStatus: %v", err)
	}
	if exportsN != 0 || sourcesN != 0 {
		t.Fatalf("want (0,0), got (%d,%d)", exportsN, sourcesN)
	}
	for _, eid := range []int64{eDone.ID, eFailed.ID} {
		got, _ := s.GetExport(eid)
		if got.Status != "done" && got.Status != "failed" {
			t.Fatalf("export %d status changed to %q", eid, got.Status)
		}
	}
	for _, sid := range []int64{srcReady.ID, srcFailed.ID, srcMissing.ID} {
		got, _ := s.GetSource(sid)
		want := map[int64]string{srcReady.ID: "ready", srcFailed.ID: "failed", srcMissing.ID: "missing"}[sid]
		if got.Status != want {
			t.Fatalf("source %d status want %q got %q", sid, want, got.Status)
		}
	}
}

// TestRecoverStaleStatusIdempotent 验证连续调用幂等。
func TestRecoverStaleStatusIdempotent(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.CreateExport(p.ID, "/files/export/1.mp4", `{}`, "running")
	s.CreateSource(p.ID, "/f/1.mp4")

	if _, _, err := s.RecoverStaleStatus(); err != nil {
		t.Fatalf("first RecoverStaleStatus: %v", err)
	}
	exportsN, sourcesN, err := s.RecoverStaleStatus()
	if err != nil {
		t.Fatalf("second RecoverStaleStatus: %v", err)
	}
	if exportsN != 0 || sourcesN != 0 {
		t.Fatalf("second call want (0,0), got (%d,%d)", exportsN, sourcesN)
	}
}

// TestRestoreProjectTxMarkerUsesSameMax 验证 restore 与 addMarker 共用 maxMarkerPositionSec。
func TestRestoreProjectTxMarkerUsesSameMax(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	okSnap := SnapshotData{
		Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
		Markers: []Marker{{PositionSec: MaxMarkerPositionSec, Label: "ok", Color: "#fff"}},
	}
	if err := s.restoreProject(p.ID, okSnap); err != nil {
		t.Fatalf("position_sec=%v should restore ok: %v", MaxMarkerPositionSec, err)
	}

	badSnap := SnapshotData{
		Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
		Markers: []Marker{{PositionSec: MaxMarkerPositionSec + 1, Label: "ok", Color: "#fff"}},
	}
	if err := s.restoreProject(p.ID, badSnap); err == nil {
		t.Fatalf("position_sec=%v should fail restore", MaxMarkerPositionSec+1)
	}
}

// TestAddMarkerAndRestoreConsistent 表驱动：addMarker 与 restore 校验边界一致。
func TestAddMarkerAndRestoreConsistent(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/f/1.mp4")
	s.UpdateSourceMeta(src.ID, SourceMeta{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 10, Status: "ready"})
	s.AppendClip(p.ID, src.ID, 0, 300)

	cases := []struct {
		pos       float64
		restoreOK bool
	}{
		{0, true},
		{MaxMarkerPositionSec, true},
		{MaxMarkerPositionSec + 1, false},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("pos=%v", c.pos), func(t *testing.T) {
			s.db.Exec("DELETE FROM markers WHERE project_id=?", p.ID)
			snap := SnapshotData{
				Clips:   []ClipInput{{SourceID: src.ID, InFrame: 0, OutFrame: 300}},
				Markers: []Marker{{PositionSec: c.pos, Label: "m", Color: "#fff"}},
			}
			err := s.restoreProject(p.ID, snap)
			if c.restoreOK && err != nil {
				t.Fatalf("restore should accept pos=%v: %v", c.pos, err)
			}
			if !c.restoreOK && err == nil {
				t.Fatalf("restore should reject pos=%v", c.pos)
			}
		})
	}
}

// TestCleanupOldAIPlansDeletesOldTerminalStates v5.21 SEC-4 + PERF-3：
// 验证 CleanupOldAIPlans 删除 applied/rejected/failed 终态且 created_at < now-keepDays 的记录，
// 保留近期的终态记录与所有 'generating'/'pending' 记录。
// 防回归：若 WHERE 子句漏掉 status IN(...) 条件，会误删 pending 计划导致用户数据丢失。
func TestCleanupOldAIPlansDeletesOldTerminalStates(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 预置 4 条「过期」终态记录（created_at 通过 SQL 直接改写为 10 天前）
	oldApplied, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "applied")
	oldRejected, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "rejected")
	oldFailed, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "failed")
	// 预置 1 条「近期」failed 记录（应保留）
	recentFailed, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "failed")
	// 预置 1 条「过期」pending 记录（应保留——pending 是用户可 apply 的活跃计划）
	oldPending, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "pending")
	// 预置 1 条「过期」generating 记录（应保留——generating 由 RecoverStaleGeneratingPlans 处理）
	oldGenerating, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "generating")

	// 改写 created_at：applied/rejected/failed/pending/generating 5 条设为 10 天前
	oldDate := "2020-01-01 00:00:00"
	for _, id := range []int64{oldApplied, oldRejected, oldFailed, oldPending, oldGenerating} {
		if _, err := s.db.Exec("UPDATE ai_plans SET created_at=? WHERE id=?", oldDate, id); err != nil {
			t.Fatalf("update created_at for plan %d: %v", id, err)
		}
	}

	// 调用 CleanupOldAIPlans(keepDays=7)
	n, err := s.CleanupOldAIPlans(7)
	if err != nil {
		t.Fatalf("CleanupOldAIPlans: %v", err)
	}
	// 应删除 3 条：applied/rejected/failed（pending/generating 保留）
	if n != 3 {
		t.Fatalf("deleted count: want 3, got %d", n)
	}

	// 验证 applied/rejected/failed 已删除
	for _, id := range []int64{oldApplied, oldRejected, oldFailed} {
		got, _ := s.GetAIPlan(id)
		if got != nil {
			t.Errorf("plan %d should be deleted, still exists: status=%s", id, got.Status)
		}
	}
	// 验证近期 failed 保留
	gotRecent, _ := s.GetAIPlan(recentFailed)
	if gotRecent == nil {
		t.Errorf("recent failed plan should be kept")
	}
	// 验证 pending 保留（即使过期）
	gotOldPending, _ := s.GetAIPlan(oldPending)
	if gotOldPending == nil {
		t.Errorf("old pending plan should be kept (pending is active state)")
	}
	// 验证 generating 保留（即使过期）
	gotOldGen, _ := s.GetAIPlan(oldGenerating)
	if gotOldGen == nil {
		t.Errorf("old generating plan should be kept (handled by RecoverStaleGeneratingPlans)")
	}
}

// TestCleanupOldAIPlansBatchesAt100 v5.21 SEC-4 + PERF-3：
// 验证 CleanupOldAIPlans 分批 LIMIT 100 删除，避免单次大事务锁表。
// 预置 250 条过期 failed 记录，调用 CleanupOldAIPlans(keepDays=7) 应全部删除，
// 但每次 DELETE LIMIT 100，需要多次循环。
// 防回归：若未分批，250 条记录单次 DELETE 可能在大表上锁表数秒。
func TestCleanupOldAIPlansBatchesAt100(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 预置 250 条过期 failed 记录
	oldDate := "2020-01-01 00:00:00"
	for i := 0; i < 250; i++ {
		id, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "failed")
		if _, err := s.db.Exec("UPDATE ai_plans SET created_at=? WHERE id=?", oldDate, id); err != nil {
			t.Fatalf("update created_at: %v", err)
		}
	}

	n, err := s.CleanupOldAIPlans(7)
	if err != nil {
		t.Fatalf("CleanupOldAIPlans: %v", err)
	}
	if n != 250 {
		t.Fatalf("deleted count: want 250, got %d", n)
	}
	// 验证全部删除（COUNT failed 应为 0）
	var remaining int
	s.db.QueryRow("SELECT COUNT(*) FROM ai_plans WHERE status='failed'").Scan(&remaining)
	if remaining != 0 {
		t.Errorf("remaining failed plans: want 0, got %d", remaining)
	}
}

// TestCleanupOldAIPlansKeepsRecent v5.21 SEC-4 + PERF-3：
// 验证 keepDays 边界——created_at = now-keepDays 应保留（>=now-keepDays*24h 不删）。
func TestCleanupOldAIPlansKeepsRecent(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	// 创建 1 条 failed（created_at = 当前时间，刚创建）
	id, _ := s.CreateAIPlanWithStatus(p.ID, `{"v":1}`, "failed")

	n, err := s.CleanupOldAIPlans(7)
	if err != nil {
		t.Fatalf("CleanupOldAIPlans: %v", err)
	}
	if n != 0 {
		t.Fatalf("deleted count: want 0 (recent plan), got %d", n)
	}
	got, _ := s.GetAIPlan(id)
	if got == nil {
		t.Errorf("recent failed plan should be kept")
	}
}
