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
