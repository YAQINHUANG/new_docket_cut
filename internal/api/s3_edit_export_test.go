package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"testing"

	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

func TestS3ReorderPersistsOneHistoryStep(t *testing.T) {
	path := filepath.Join(t.TempDir(), "edit.db")
	srv, st := historyTestServerOnPath(t, path)
	client := historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, client, 7)
	original := readHistoryHTTP(t, client, base+"/clips")
	ids := func(state store.HistoryState) []int64 {
		out := make([]int64, len(state.Clips))
		for i := range state.Clips {
			out[i] = state.Clips[i].ID
		}
		return out
	}
	all := ids(original)
	for _, group := range [][]int64{all[1:3], all[4:6]} {
		status, data := writeAtEpoch(t, client, http.MethodPost, base+"/groups/new", fmt.Sprintf(`{"clip_id":%d}`, group[0]), original.Epoch)
		if status != http.StatusOK {
			t.Fatalf("group: %d %s", status, data)
		}
		var snapshot struct{ Clips []store.Clip }
		if err := json.Unmarshal(data, &snapshot); err != nil {
			t.Fatal(err)
		}
		index := slices.IndexFunc(snapshot.Clips, func(c store.Clip) bool { return c.ID == group[0] })
		if index < 0 || snapshot.Clips[index].GroupID == 0 {
			t.Fatalf("组未持久化: %s", data)
		}
		status, data = writeAtEpoch(t, client, http.MethodPost, base+"/groups/join", fmt.Sprintf(`{"clip_id":%d,"group_id":%d}`, group[1], snapshot.Clips[index].GroupID), original.Epoch)
		if status != http.StatusOK {
			t.Fatalf("join group: %d %s", status, data)
		}
	}
	before := readHistoryHTTP(t, client, base+"/clips")
	reorder := func(clip, anchor int64, state store.HistoryState) (int, []byte) {
		return writeAtEpoch(t, client, http.MethodPost, fmt.Sprintf("%s/clips/%d/reorder", base, clip), fmt.Sprintf(`{"before_clip_id":%d}`, anchor), state.Epoch)
	}
	if status, _ := reorder(all[0], all[2], before); status != http.StatusBadRequest {
		t.Fatalf("组内落点返回 %d", status)
	}
	if got := readHistoryHTTP(t, client, base+"/clips"); got.Version != before.Version || !slices.Equal(ids(got), all) {
		t.Fatalf("非法间隙推进了历史或改变顺序: %+v", got)
	}

	status, data := reorder(all[0], all[6], before)
	if status != http.StatusOK {
		t.Fatalf("reorder: %d %s", status, data)
	}
	want := []int64{all[1], all[2], all[3], all[4], all[5], all[0], all[6]}
	after := readHistoryHTTP(t, client, base+"/clips")
	if !slices.Equal(ids(after), want) || after.Version != before.Version+1 {
		t.Fatalf("fall-through order/version: %v / %d, want %v / %d", ids(after), after.Version, want, before.Version+1)
	}
	reopened, _ := historyTestServerOnPath(t, path)
	other := historyTestClient(t, reopened)
	reopenedBase := fmt.Sprintf("%s/api/projects/%d", reopened.URL, pid)
	if got := ids(readHistoryHTTP(t, other, reopenedBase+"/clips")); !slices.Equal(got, want) {
		t.Fatalf("顺序未持久化: %v", got)
	}
	r := submitFreshHistory(t, other, reopenedBase, "undo", "test-operation-s3-reorder-one-undo")
	payload, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	undo := decodeHistoryHTTP(t, r.StatusCode, payload)
	historyOutcome(t, undo, "applied")
	if got := ids(undo); !slices.Equal(got, all) {
		t.Fatalf("一次撤销后的顺序: %v; 期望 %v", got, all)
	}
}

func TestS3BlockReorderAdjacentGroupsAndEnds(t *testing.T) {
	c := []timeline.TClip{
		{ID: 1}, {ID: 2, GroupID: 1}, {ID: 3, GroupID: 1},
		{ID: 4, GroupID: 2}, {ID: 5, GroupID: 2}, {ID: 6},
	}
	for _, tc := range []struct {
		clip, before int64
		want         []int64
	}{
		{1, 4, []int64{2, 3, 1, 4, 5, 6}},
		{6, 2, []int64{1, 6, 2, 3, 4, 5}},
		{5, 1, []int64{4, 5, 1, 2, 3, 6}},
		{3, 0, []int64{1, 4, 5, 6, 2, 3}},
		{2, 4, []int64{1, 2, 3, 4, 5, 6}},
	} {
		t.Run(fmt.Sprintf("%d-before-%d", tc.clip, tc.before), func(t *testing.T) {
			out, err := timeline.MoveBlockBefore(c, tc.clip, tc.before)
			if err != nil {
				t.Fatal(err)
			}
			var got []int64
			for _, clip := range out {
				got = append(got, clip.ID)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("顺序 %v，期望 %v", got, tc.want)
			}
		})
	}
}

func TestS3CopyAspectAndMetadataHistory(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, client, 1)
	requestOK := func(method, url, body string, epoch int64) []byte {
		t.Helper()
		status, data := writeAtEpoch(t, client, method, url, body, epoch)
		if status != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, url, status, data)
		}
		return data
	}
	for _, aspect := range []string{"16:9", "9:16", "4:3", "3:4", "1:1", "21:9", "9:21"} {
		t.Run(aspect, func(t *testing.T) {
			requestOK(http.MethodPut, base+"/aspect", fmt.Sprintf(`{"ratio":%q}`, aspect), 0)
			var copy store.Project
			if err := json.Unmarshal(requestOK(http.MethodPost, base+"/duplicate", "", 0), &copy); err != nil {
				t.Fatal(err)
			}
			p, err := st.GetProject(copy.ID)
			if err != nil || p == nil || p.ID == pid || p.AspectRatio != aspect || copy.AspectRatio != aspect {
				t.Fatalf("副本存储和响应的画幅不匹配: %+v %+v %v", p, copy, err)
			}
		})
	}
	readName := func() string {
		p, err := st.GetProject(pid)
		if err != nil {
			t.Fatal(err)
		}
		return p.Name
	}
	oldName := readName()
	current := readHistoryHTTP(t, client, base+"/clips")
	requestOK(http.MethodPut, base+"/rename", `{"name":"合成副标题"}`, current.Epoch)
	undo := submitFreshHistory(t, client, base, "undo", "test-operation-s3-name-undo")
	undo.Body.Close()
	if name := readName(); name != oldName {
		t.Fatalf("撤销改名后 %q，期望 %q", name, oldName)
	}
	redo := submitFreshHistory(t, client, base, "redo", "test-operation-s3-name-redo")
	redo.Body.Close()
	if name := readName(); name != "合成副标题" {
		t.Fatalf("重做改名后 %q", name)
	}
	current = readHistoryHTTP(t, client, base+"/clips")
	requestOK(http.MethodPut, base+"/aspect", `{"ratio":"9:16"}`, current.Epoch)
	undo = submitFreshHistory(t, client, base, "undo", "test-operation-s3-aspect-undo")
	undo.Body.Close()
	if got := readHistoryHTTP(t, client, base+"/clips"); got.AspectRatio != "9:21" || len(got.Clips) != 1 {
		t.Fatalf("撤销画幅后 %+v", got)
	}
	redo = submitFreshHistory(t, client, base, "redo", "test-operation-s3-aspect-redo")
	redo.Body.Close()
	if got := readHistoryHTTP(t, client, base+"/clips"); got.AspectRatio != "9:16" || len(got.Clips) != 1 {
		t.Fatalf("重做画幅后 %+v", got)
	}
}

func TestS3ExportProgressAndTerminalKeepTaskIdentity(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "export.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("合成导出任务")
	if err != nil {
		t.Fatal(err)
	}
	pid := project.ID
	s := &server{d: Deps{Store: st}, exports: map[int64]*expState{}, exportCancelChs: map[int64]chan struct{}{}}
	newRecord := func() int64 {
		t.Helper()
		record, err := st.CreateExport(pid, "", "{}", "running")
		if err != nil {
			t.Fatal(err)
		}
		return record.ID
	}
	older, newer := newRecord(), newRecord()
	chOlder, chNewer := make(chan struct{}), make(chan struct{})
	if _, ok := s.activateExport(pid, older, chOlder); !ok {
		t.Fatal("首次任务未启动")
	}
	if previous, ok := s.activateExport(pid, newer, chNewer); !ok || previous != older {
		t.Fatalf("接管后旧任务身份 %d，ok=%v", previous, ok)
	}
	if previous, ok := s.activateExport(pid, older, chOlder); ok || previous != 0 {
		t.Fatal("晚到的旧任务接管了新任务")
	}
	if !s.cancelExportByID(older, "auto") {
		t.Fatal("旧任务无法取消")
	}
	select {
	case <-chNewer:
		t.Fatal("取消旧任务关闭了新任务")
	default:
	}
	if _, ok := s.updateActiveExportProgress(pid, newer, 0.25, "新任务"); !ok {
		t.Fatal("新任务进度被丢弃")
	}
	if _, ok := s.updateActiveExportProgress(pid, older, 0.95, "旧任务"); ok {
		t.Fatal("接收了旧任务进度")
	}
	s.finalizeExportState(pid, older, "", "cancelled", ExportErrCancelled, "", 0.1)
	if got := s.exports[pid]; got.ExportID != newer || got.Status != "running" || got.Progress != 0.25 || got.ETA != "新任务" {
		t.Fatalf("当前任务被覆盖: %+v", got)
	}
	s.finalizeExportState(pid, newer, "/files/export/completed.mp4", "done", "", "", 1)
	if _, ok := s.updateActiveExportProgress(pid, newer, 1, "迟到进度"); ok {
		t.Fatal("已完成的任务重新进入运行态")
	}
	list, err := st.ListExports(pid)
	if err != nil || len(list) != 2 || list[0].ID != newer || list[0].Status != "done" || list[0].Progress != 1 ||
		list[1].ID != older || list[1].Status != "cancelled" || list[1].Progress != 0.1 {
		t.Fatalf("持久任务列表不一致: %+v %v", list, err)
	}
}

func TestS3MetadataHistoryRetainsFiftyEdits(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, client, 0)
	for i := 1; i <= 52; i++ {
		status, data := historyRequest(t, client, http.MethodPut, base+"/rename", fmt.Sprintf(`{"name":"合成项目 %d"}`, i))
		if status != http.StatusOK {
			t.Fatalf("rename %d: %d %s", i, status, data)
		}
	}
	for i := 51; i >= 2; i-- {
		r := submitFreshHistory(t, client, base, "undo", fmt.Sprintf("test-s3-metadata-undo-%02d", i))
		r.Body.Close()
		p, err := st.GetProject(pid)
		if err != nil || p.Name != fmt.Sprintf("合成项目 %d", i) {
			t.Fatalf("撤销到第 %d 次改名: %+v, %v", i, p, err)
		}
	}
	state := readHistoryHTTP(t, client, base+"/clips")
	if state.CanUndo || !state.CanRedo {
		t.Fatalf("超过 50 步后回退边界不一致: %+v", state)
	}
	r := submitFreshHistory(t, client, base, "redo", "test-s3-metadata-redo-past-limit")
	r.Body.Close()
	if p, err := st.GetProject(pid); err != nil || p.Name != "合成项目 3" {
		t.Fatalf("重做后改名: %+v, %v", p, err)
	}
}

func TestS3ExportRejectsInvalidProductOptions(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, client, 1)
	for _, params := range []string{`{"resolution":"800p"}`, `{"fps":10}`, `{"fps":61}`, `{"bitrate":"0k"}`, `{"bitrate":"51M"}`, `{"resolution":"custom","short_side":481}`, `{"resolution":"custom"}`} {
		status, data := historyRequest(t, client, http.MethodPost, base+"/export", params)
		if status != http.StatusBadRequest {
			t.Fatalf("非法档位 %s 返回 %d %s", params, status, data)
		}
	}
	if records, err := st.ListExports(pid); err != nil || len(records) != 0 {
		t.Fatalf("非法参数留下导出任务: %+v %v", records, err)
	}
}

func TestS3ProjectFPSLockAndFailedWritePreserveHistory(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, pid, sourceID := seededHistoryProject(t, srv, st, client, 0)
	write := func(method, path, body string, epoch int64, want int) {
		t.Helper()
		status, result := writeAtEpoch(t, client, method, base+path, body, epoch)
		if status != want {
			t.Fatalf("%s %s: %d != %d: %s", method, path, status, want, result)
		}
	}
	before := readHistoryHTTP(t, client, base+"/clips")
	if before.ProjectFPS != 30 || before.CanUndo {
		t.Fatalf("新空项目状态 %+v", before)
	}
	if _, err := st.Exec(`CREATE TRIGGER hold_project_rate BEFORE UPDATE OF project_fps ON projects
		BEGIN SELECT RAISE(ABORT, 'test: simulated database write failure'); END`); err != nil {
		t.Fatal(err)
	}
	write(http.MethodPut, "/fps", `{"fps":25}`, before.Epoch, http.StatusInternalServerError)
	failed := readHistoryHTTP(t, client, base+"/clips")
	if failed.ProjectFPS != 30 || failed.Version != before.Version || failed.CanUndo {
		t.Fatalf("失败写入污染了历史: %+v", failed)
	}
	if _, err := st.Exec("DROP TRIGGER hold_project_rate"); err != nil {
		t.Fatal(err)
	}
	write(http.MethodPut, "/fps", `{"fps":25}`, before.Epoch, http.StatusOK)
	write(http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, sourceID), before.Epoch, http.StatusCreated)
	locked := readHistoryHTTP(t, client, base+"/clips")
	if locked.ProjectFPS != 25 || len(locked.Clips) != 1 || locked.Clips[0].FrameFPS != 30 {
		t.Fatalf("项目和源帧率应分别持久化: %+v", locked)
	}
	write(http.MethodPut, "/fps", `{"fps":50}`, locked.Epoch, http.StatusConflict)
	write(http.MethodPost, "/export", `{"fps":60,"resolution":"480p"}`, locked.Epoch, http.StatusConflict)
	if records, err := st.ListExports(pid); err != nil || len(records) != 0 {
		t.Fatalf("冲突请求创建了编码任务: %+v %v", records, err)
	}
	current := readHistoryHTTP(t, client, base+"/clips")
	if current.Version != locked.Version || current.ProjectFPS != locked.ProjectFPS {
		t.Fatalf("被拒绝请求推进了版本或改了项目帧率: %+v", current)
	}
	status, payload := historyRequest(t, client, http.MethodPost, base+"/duplicate", "")
	var copy store.Project
	if status != http.StatusOK || json.Unmarshal(payload, &copy) != nil || copy.ProjectFPS != 25 {
		t.Fatalf("副本帧率: %d %s", status, payload)
	}
	undo := submitFreshHistory(t, client, base, "undo", "s3-project-fps-undo-append")
	undo.Body.Close()
	empty := readHistoryHTTP(t, client, base+"/clips")
	write(http.MethodPut, "/fps", `{"fps":50}`, locked.Epoch, http.StatusConflict)
	write(http.MethodPut, "/fps", `{"fps":50}`, empty.Epoch, http.StatusOK)
	newRate := readHistoryHTTP(t, client, base+"/clips")
	if newRate.ProjectFPS != 50 || len(newRate.Clips) != 0 || newRate.CanRedo {
		t.Fatalf("空项目的帧率修改未冲掉旧编辑分支: %+v", newRate)
	}
}

func TestS3MixedHistoryFiftyStepsReopenUndoRedo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mixed.db")
	srv, st := historyTestServerOnPath(t, path)
	client := historyTestClient(t, srv)
	base, pid, sourceID := seededHistoryProject(t, srv, st, client, 0)

	snapshot := func(s *store.Store) string {
		t.Helper()
		timeline, err := s.ReadExportTimeline(t.Context(), pid)
		if err != nil {
			t.Fatal(err)
		}
		markers, err := s.ListMarkers(pid)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal([]any{timeline.Project.Name, timeline.Project.AspectRatio, timeline.Project.ProjectFPS, timeline.Clips, markers, timeline.Keyframes})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	snapshots := []string{snapshot(st)}
	save := func(method, suffix, body string, want int) {
		t.Helper()
		before := readHistoryHTTP(t, client, base+"/clips")
		status, data := writeAtEpoch(t, client, method, base+suffix, body, before.Epoch)
		if status != want {
			t.Fatalf("%s %s: %d %s", method, suffix, status, data)
		}
		after := readHistoryHTTP(t, client, base+"/clips")
		if after.Version != before.Version+1 {
			t.Fatalf("%s version %d -> %d", suffix, before.Version, after.Version)
		}
		snapshots = append(snapshots, snapshot(st))
	}
	save(http.MethodPut, "/fps", `{"fps":24}`, 200)
	save(http.MethodPut, "/rename", `{"name":"混合时间线"}`, 200)
	save(http.MethodPut, "/aspect", `{"ratio":"9:16"}`, 200)
	for range 2 {
		save(http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, sourceID), 201)
	}
	a := readHistoryHTTP(t, client, base+"/clips").Clips
	clip := fmt.Sprintf("/clips/%d", a[0].ID)
	save(http.MethodPatch, clip+"/speed", `{"speed":2}`, 200)
	save(http.MethodPatch, clip+"/volume", `{"volume":0,"muted":true}`, 200)
	save(http.MethodPatch, clip+"/transform", `{"fit_mode":"custom","scale":0.75,"rotation":90,"flip_h":true}`, 200)
	save(http.MethodPatch, clip+"/reverse", `{"reverse":true}`, 200)
	save(http.MethodPost, "/markers", `{"position_sec":0.25,"label":"开场"}`, 201)
	save(http.MethodPost, clip+"/keyframes", `{"property":"brightness","time_sec":0.25,"value":0.15}`, 201)
	save(http.MethodPost, clip+"/reorder", `{"before_clip_id":0}`, 200)
	save(http.MethodPost, "/clips/batch-delete", fmt.Sprintf(`{"ids":[%d]}`, a[1].ID), 200)
	for i := len(snapshots) - 1; i < 52; i++ {
		if i%2 == 0 {
			save(http.MethodPut, "/rename", fmt.Sprintf(`{"name":"镜头 %d"}`, i), 200)
		} else {
			save(http.MethodPatch, clip+"/transform", fmt.Sprintf(`{"tx":%.2f}`, float64(i)/100), 200)
		}
	}

	srv.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopen, reopenedStore := historyTestServerOnPath(t, path)
	reopenedClient := historyTestClient(t, reopen)
	reopenedBase := fmt.Sprintf("%s/api/projects/%d", reopen.URL, pid)
	compare := func(step int) {
		t.Helper()
		if got := snapshot(reopenedStore); got != snapshots[step] {
			t.Fatalf("第 %d 步状态不一致\n%s\n%s", step, got, snapshots[step])
		}
	}
	compare(52)
	for step := 51; step >= 2; step-- {
		r := submitFreshHistory(t, reopenedClient, reopenedBase, "undo", fmt.Sprintf("s3-mixed-history-undo-%02d", step))
		r.Body.Close()
		compare(step)
	}
	if after := readHistoryHTTP(t, reopenedClient, reopenedBase+"/clips"); after.CanUndo || !after.CanRedo {
		t.Fatalf("50 步边界不一致: %+v", after)
	}
	for step := 3; step <= 52; step++ {
		r := submitFreshHistory(t, reopenedClient, reopenedBase, "redo", fmt.Sprintf("s3-mixed-history-redo-%02d", step))
		r.Body.Close()
		compare(step)
	}
}

func TestS3FreezeDurationRollbackWithGeometry(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, client, 1)
	before := readHistoryHTTP(t, client, base+"/clips")
	clip := before.Clips[0]
	keyPath := fmt.Sprintf("/clips/%d/keyframes", clip.ID)
	s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":0,"value":0}`, 201)
	s3Edit(t, client, base, http.MethodPost, keyPath, `{"property":"rotation","time_sec":1,"value":90}`, 201)
	before = readHistoryHTTP(t, client, base+"/clips")
	if _, err := st.Exec(`CREATE TRIGGER reject_freeze_effect BEFORE UPDATE OF rotation ON clips
        WHEN new.freeze_duration_sec > 0
        BEGIN SELECT RAISE(ABORT,'simulated geometry write failure'); END`); err != nil {
		t.Fatal(err)
	}
	route := fmt.Sprintf("/clips/%d/freeze", clip.ID)
	s3Edit(t, client, base, http.MethodPost, route, `{"frame":15,"duration_sec":0.6}`, http.StatusInternalServerError)
	failed := readHistoryHTTP(t, client, base+"/clips")
	if failed.Version != before.Version || len(failed.Clips) != 1 || failed.Clips[0] != before.Clips[0] {
		t.Fatalf("failed transaction changed state %+v", failed)
	}
	if _, err := st.Exec("DROP TRIGGER reject_freeze_effect"); err != nil {
		t.Fatal(err)
	}
	s3Edit(t, client, base, http.MethodPost, route, `{"frame":15,"duration_sec":0.6}`, 200)
	after := readHistoryHTTP(t, client, base+"/clips")
	if len(after.Clips) != 3 || after.Clips[1].FreezeDurationSec != 0.6 || after.Clips[1].Rotation != 45 {
		t.Fatalf("expected one atomic held image with evaluated rotation: %+v", after.Clips)
	}
	submitFreshHistory(t, client, base, "undo", "s3-failed-freeze-then-undo").Body.Close()
	restored := readHistoryHTTP(t, client, base+"/clips")
	if len(restored.Clips) != 1 || restored.Clips[0] != before.Clips[0] {
		t.Fatalf("undo must restore original clip %+v", restored.Clips)
	}
	keys, err := st.ListKeyframes(clip.ID)
	if err != nil || len(keys) != 2 || keys[1].TimeSec != 1 || keys[1].Value != 90 {
		t.Fatalf("undo must restore geometry keys %+v %v", keys, err)
	}
}
