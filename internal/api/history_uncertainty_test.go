package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

func historyTestServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	return historyTestServerOnPath(t, filepath.Join(t.TempDir(), "history.db"))
}

func historyTestServerOnPath(t *testing.T, path string) (*httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("history-test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30, SessionLocker: session.New(),
	}))
	t.Cleanup(srv.Close)
	return srv, st
}

func historyTestClient(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	status, data := historyRequest(t, client, http.MethodPost, srv.URL+"/api/login", `{"username":"admin","password":"history-test"}`)
	if status != http.StatusOK {
		t.Fatalf("login: %d %s", status, data)
	}
	return client
}

func historyRequest(t *testing.T, client *http.Client, method, url, body string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, data
}

func TestHistoryH05RetryAfterLostResponse(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("合成时间线")
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateSource(project.ID, filepath.Join(t.TempDir(), "synthetic.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceProxy(source.ID, "", 2, "ready"); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	for range 2 {
		status, data := historyRequest(t, client, http.MethodPost, base+"/clips", fmt.Sprintf(`{"source_id":%d}`, source.ID))
		if status != http.StatusCreated {
			t.Fatalf("append: %d %s", status, data)
		}
	}
	current, err := st.GetProject(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	command := fmt.Sprintf(`{"protocol":1,"operation_id":"test-h05-lost-response","expected_version":"%d","expected_history_epoch":"0"}`, current.Version)
	// 丢弃第一次 HTTP 响应正文，模拟服务已提交但客户端没有收到应用层结果。
	res, err := client.Post(base+"/undo", "application/json", strings.NewReader(command))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("first undo: %d", res.StatusCode)
	}
	status, data := historyRequest(t, client, http.MethodPost, base+"/undo", command)
	var result struct {
		Clips []store.Clip `json:"clips"`
	}
	if status != http.StatusOK || json.Unmarshal(data, &result) != nil || len(result.Clips) != 1 {
		t.Fatalf("retry must leave exactly one clip: %d %s", status, data)
	}
}

func seededHistoryProject(t *testing.T, srv *httptest.Server, st *store.Store, client *http.Client, n int) (string, int64, int64) {
	t.Helper()
	project, err := st.CreateProject("合成编辑回归")
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateSource(project.ID, filepath.Join(t.TempDir(), "synthetic.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceProxy(source.ID, "", 4, "ready"); err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	for range n {
		status, data := historyRequest(t, client, http.MethodPost, base+"/clips", fmt.Sprintf(`{"source_id":%d}`, source.ID))
		if status != http.StatusCreated {
			t.Fatalf("append: %d %s", status, data)
		}
	}
	return base, project.ID, source.ID
}

func readHistoryHTTP(t *testing.T, client *http.Client, endpoint string) store.HistoryState {
	t.Helper()
	status, data := historyRequest(t, client, http.MethodGet, endpoint, "")
	return decodeHistoryHTTP(t, status, data)
}

func decodeHistoryHTTP(t *testing.T, status int, data []byte) store.HistoryState {
	t.Helper()
	if status != http.StatusOK {
		t.Fatalf("history HTTP %d: %s", status, data)
	}
	var state store.HistoryState
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatalf("history response: %s: %v", data, err)
	}
	return state
}

func historyBody(id string, state store.HistoryState) string {
	return fmt.Sprintf(`{"protocol":1,"operation_id":%q,"expected_version":"%d","expected_history_epoch":"%d"}`, id, state.Version, state.Epoch)
}

func submitFreshHistory(t *testing.T, client *http.Client, endpoint, action, operationID string) *http.Response {
	t.Helper()
	state := readHistoryHTTP(t, client, endpoint+"/clips")
	res, err := client.Post(endpoint+"/"+action, "application/json", strings.NewReader(historyBody(operationID, state)))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("%s returned %d: %s", action, res.StatusCode, data)
	}
	return res
}

func historyOutcome(t *testing.T, state store.HistoryState, want string) {
	t.Helper()
	if state.Receipt == nil || state.Receipt.Outcome != want {
		t.Fatalf("receipt: %+v; want %s", state.Receipt, want)
	}
}

func writeAtEpoch(t *testing.T, client *http.Client, method, url, body string, epoch int64) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(historyEpochHeader, strconv.FormatInt(epoch, 10))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, data
}

func TestHistoryH02H06H07RecoveryAndBinding(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, source := seededHistoryProject(t, srv, st, client, 0)
	state := readHistoryHTTP(t, client, base+"/clips")
	const undoID = "history-empty-undo-01"
	const redoID = "history-empty-redo-01"
	if unknown := readHistoryHTTP(t, client, base+"/clips?operation_id="+undoID); unknown.Receipt != nil || unknown.OperationStatus != "unknown" {
		t.Fatalf("confirmation before request: %+v", unknown)
	}
	firstBody := historyBody(undoID, state)
	redoBody := historyBody(redoID, state)
	status, data := historyRequest(t, client, http.MethodPost, base+"/undo", firstBody)
	historyOutcome(t, decodeHistoryHTTP(t, status, data), "nothing_to_undo")
	status, data = historyRequest(t, client, http.MethodPost, base+"/redo", redoBody)
	historyOutcome(t, decodeHistoryHTTP(t, status, data), "nothing_to_redo")
	status, data = historyRequest(t, client, http.MethodPost, base+"/clips", fmt.Sprintf(`{"source_id":%d}`, source))
	if status != http.StatusCreated {
		t.Fatalf("append: %d %s", status, data)
	}
	status, data = historyRequest(t, client, http.MethodPost, base+"/undo", firstBody)
	repeat := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, repeat, "nothing_to_undo")
	if len(repeat.Clips) != 1 || repeat.Receipt.Version != state.Version || repeat.Receipt.Epoch != state.Epoch {
		t.Fatalf("terminal receipt changed: %+v", repeat)
	}
	secondProject, _, _ := seededHistoryProject(t, srv, st, client, 0)
	for _, attempt := range []struct{ url, body string }{
		{base + "/redo", firstBody}, {secondProject + "/undo", firstBody}, {base + "/undo", historyBody(undoID, repeat)},
	} {
		status, data := historyRequest(t, client, http.MethodPost, attempt.url, attempt.body)
		if status != http.StatusConflict {
			t.Fatalf("rebind: %d %s", status, data)
		}
	}
	status, data = historyRequest(t, client, http.MethodPost, base+"/undo", historyBody("history-undo-after-add", repeat))
	latest := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, latest, "applied")
	status, data = historyRequest(t, client, http.MethodPost, base+"/redo", redoBody)
	noRedo := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, noRedo, "nothing_to_redo")
	if len(noRedo.Clips) != 0 || !noRedo.CanRedo {
		t.Fatalf("old empty redo acted again: %+v", noRedo)
	}
}

func TestHistoryH08H09H15TwoSessionEpochFence(t *testing.T) {
	srv, st := historyTestServer(t)
	a, b := historyTestClient(t, srv), historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, a, 2)
	before := readHistoryHTTP(t, a, base+"/clips")
	target := fmt.Sprintf("%s/clips/%d", base, before.Clips[0].ID)
	status, data := writeAtEpoch(t, b, http.MethodPatch, target+"/volume", `{"volume":0}`, before.Epoch)
	if status != http.StatusOK {
		t.Fatalf("volume: %d %s", status, data)
	}
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", historyBody("history-before-save-01", before))
	conflict := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, conflict, "conflict")
	if conflict.Clips[0].Volume != 0 || conflict.Epoch != before.Epoch || conflict.Version <= before.Version {
		t.Fatalf("conflict did not retain save: %+v", conflict)
	}
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", historyBody("history-after-save-001", conflict))
	applied := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, applied, "applied")
	for _, operation := range []struct{ method, url, body string }{
		{http.MethodPatch, target + "/transform", `{"tx":0.2}`},
		{http.MethodPatch, target + "/transform", `{"brightness":0.2}`},
		{http.MethodPatch, target + "/transform", `{"fade_in_sec":0.2}`},
		{http.MethodPatch, target + "/volume", `{"volume":0.3}`},
		{http.MethodPost, target + "/delete", "{}"},
		{http.MethodPost, base + "/markers", `{"position_sec":0.5}`},
	} {
		status, data := writeAtEpoch(t, b, operation.method, operation.url, operation.body, before.Epoch)
		if status != http.StatusConflict || !strings.Contains(string(data), "history_epoch_conflict") {
			t.Fatalf("old payload %s: %d %s", operation.url, status, data)
		}
	}
	got := readHistoryHTTP(t, a, base+"/clips")
	if got.HistoryMeta != applied.HistoryMeta || len(got.Clips) != 2 || got.Clips[0].Volume != 1 || !got.CanRedo {
		t.Fatalf("old write changed project: %+v", got)
	}
}

func TestHistoryH10H11H31InjectedSQLRollbacks(t *testing.T) {
	srv, st := historyTestServer(t)
	a := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, a, 1)
	before := readHistoryHTTP(t, a, base+"/clips")
	clip := fmt.Sprintf("%s/clips/%d", base, before.Clips[0].ID)
	exec := func(query string) {
		t.Helper()
		if _, err := st.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TRIGGER test_marker_abort BEFORE INSERT ON markers BEGIN SELECT RAISE(ABORT,'synthetic marker failure'); END`)
	status, data := writeAtEpoch(t, a, http.MethodPost, base+"/markers", `{"position_sec":0.5}`, before.Epoch)
	if status != 500 {
		t.Fatalf("marker must fail: %d %s", status, data)
	}
	exec("DROP TRIGGER test_marker_abort")
	if got := readHistoryHTTP(t, a, base+"/clips"); got.HistoryMeta != before.HistoryMeta || got.CanUndo != before.CanUndo {
		t.Fatalf("failed marker published: %+v", got)
	}
	exec(`CREATE TRIGGER test_keyframe_abort BEFORE INSERT ON keyframes BEGIN SELECT RAISE(ABORT,'synthetic keyframe failure'); END`)
	status, data = writeAtEpoch(t, a, http.MethodPost, clip+"/keyframes", `{"property":"brightness","time_sec":2,"value":0.1}`, before.Epoch)
	if status != 500 {
		t.Fatalf("keyframe must fail: %d %s", status, data)
	}
	exec("DROP TRIGGER test_keyframe_abort")
	if got := readHistoryHTTP(t, a, base+"/clips"); got.HistoryMeta != before.HistoryMeta {
		t.Fatalf("failed keyframe published: %+v", got)
	}
	status, data = writeAtEpoch(t, a, http.MethodPost, clip+"/keyframes", `{"property":"brightness","time_sec":2,"value":0.1}`, before.Epoch)
	if status != 201 {
		t.Fatalf("keyframe: %d %s", status, data)
	}
	before = readHistoryHTTP(t, a, base+"/clips")
	exec(`CREATE TRIGGER test_clip_tail_insert BEFORE INSERT ON keyframes BEGIN SELECT RAISE(ABORT,'synthetic clip-tail fail'); END`)
	status, data = writeAtEpoch(t, a, http.MethodPost, clip+"/duplicate", "{}", before.Epoch)
	if status < 400 {
		t.Fatalf("duplicate tail must fail: %d %s", status, data)
	}
	exec("DROP TRIGGER test_clip_tail_insert")
	exec(`CREATE TRIGGER test_clip_tail_update BEFORE UPDATE ON keyframes BEGIN SELECT RAISE(ABORT,'synthetic clip-tail fail'); END`)
	for _, request := range []struct{ url, body string }{
		{base + "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":30}`, before.Clips[0].ID)},
		{clip + "/freeze", `{"frame":30}`},
	} {
		status, data := writeAtEpoch(t, a, http.MethodPost, request.url, request.body, before.Epoch)
		if status < 400 {
			t.Fatalf("clip tail must fail: %d %s", status, data)
		}
		if got := readHistoryHTTP(t, a, base+"/clips"); got.HistoryMeta != before.HistoryMeta || len(got.Clips) != 1 {
			t.Fatalf("clip tail left partial state: %+v", got)
		}
	}
	exec("DROP TRIGGER test_clip_tail_update")
	exec(`CREATE TRIGGER test_receipt_abort BEFORE INSERT ON history_receipts BEGIN SELECT RAISE(ABORT,'synthetic receipt failure'); END`)
	const operation = "history-receipt-fail-1"
	body := historyBody(operation, before)
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", body)
	if status != 500 || strings.Contains(string(data), "synthetic") {
		t.Fatalf("receipt insert: %d %s", status, data)
	}
	got := readHistoryHTTP(t, a, base+"/clips?operation_id="+operation)
	if got.Receipt != nil || got.HistoryMeta != before.HistoryMeta || len(got.Clips) != 1 {
		t.Fatalf("receipt error left partial state: %+v", got)
	}
	exec("DROP TRIGGER test_receipt_abort")
	exec("CREATE TABLE test_commit_parent (id INTEGER PRIMARY KEY)")
	exec(`CREATE TABLE test_commit_child (parent INTEGER REFERENCES test_commit_parent(id) DEFERRABLE INITIALLY DEFERRED)`)
	exec(`CREATE TRIGGER test_receipt_commit AFTER INSERT ON history_receipts
		BEGIN INSERT INTO test_commit_child(parent) VALUES(42); END`)
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", body)
	if status != 500 {
		t.Fatalf("deferred SQLite Commit failure: %d %s", status, data)
	}
	if got := readHistoryHTTP(t, a, base+"/clips?operation_id="+operation); got.Receipt != nil ||
		got.HistoryMeta != before.HistoryMeta || len(got.Clips) != 1 {
		t.Fatalf("Commit failure left a partially published edit: %+v", got)
	}
	exec("DROP TRIGGER test_receipt_commit")
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", body)
	historyOutcome(t, decodeHistoryHTTP(t, status, data), "applied")
}

func TestHistoryH13H27H28ProjectDeleted(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, client, 1)
	before := readHistoryHTTP(t, client, base+"/clips")
	const appliedID = "history-then-delete-01"
	body := historyBody(appliedID, before)
	status, data := historyRequest(t, client, http.MethodPost, base+"/undo", body)
	applied := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, applied, "applied")
	status, data = historyRequest(t, client, http.MethodDelete, base, "")
	if status != 200 {
		t.Fatalf("delete: %d %s", status, data)
	}
	for _, request := range []struct{ method, url, body string }{
		{http.MethodGet, base + "/clips?operation_id=" + appliedID, ""},
		{http.MethodPost, base + "/undo", body},
	} {
		status, data := historyRequest(t, client, request.method, request.url, request.body)
		got := decodeHistoryHTTP(t, status, data)
		historyOutcome(t, got, "applied")
		if got.Exists || *got.Receipt != *applied.Receipt {
			t.Fatalf("receipt no longer original: %+v", got)
		}
	}
	lateBase, _, _ := seededHistoryProject(t, srv, st, client, 1)
	lateState := readHistoryHTTP(t, client, lateBase+"/clips")
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(release)
		}
	}()
	st.SetLifecycleTestHookForTest(func(boundary string) {
		if boundary == "historyBeforeLock" {
			arrived <- struct{}{}
			<-release
		}
	})
	late := historyAsync(context.Background(), client, http.MethodPost, lateBase+"/undo", historyBody("history-while-deleting", lateState))
	awaitHistory(t, arrived)
	status, data = historyRequest(t, client, http.MethodDelete, lateBase, "")
	if status != 200 {
		t.Fatalf("delete before queued history: %d %s", status, data)
	}
	close(release)
	released = true
	lateResult := awaitHistory(t, late)
	historyOutcome(t, decodeHistoryHTTP(t, lateResult.status, lateResult.body), "project_deleted")
	st.SetLifecycleTestHookForTest(nil)

	const delayedID = "history-late-delete-01"
	got := readHistoryHTTP(t, client, base+"/clips?operation_id="+delayedID)
	if got.Exists || got.Receipt != nil || got.OperationStatus != "unknown" {
		t.Fatalf("missing project is not a receipt: %+v", got)
	}
	status, data = historyRequest(t, client, http.MethodPost, base+"/redo", historyBody(delayedID, applied))
	historyOutcome(t, decodeHistoryHTTP(t, status, data), "project_deleted")
	status, data = historyRequest(t, client, http.MethodGet, base+"/clips", "")
	if status != 404 {
		t.Fatalf("ordinary read of deleted project: %d %s", status, data)
	}
}

func TestHistoryH16ProtocolAndQueryValidation(t *testing.T) {
	srv, st := historyTestServer(t)
	a := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, a, 1)
	state := readHistoryHTTP(t, a, base+"/clips")
	valid := historyBody("history-protocol-validation", state)
	for _, input := range []string{
		"{}", strings.Replace(valid, "\"protocol\":1", "\"protocol\":2", 1),
		strings.Replace(valid, "\"expected_history_epoch\":\"0\"", "\"expected_history_epoch\":0", 1),
		strings.Replace(valid, "\"expected_history_epoch\":\"0\"", "\"expected_history_epoch\":\"9223372036854775808\"", 1),
		strings.Replace(valid, "history-protocol-validation", "invalid!", 1),
	} {
		status, data := historyRequest(t, a, http.MethodPost, base+"/undo", input)
		if status != 400 {
			t.Fatalf("invalid history request: %d %s", status, data)
		}
	}
	status, data := historyRequest(t, a, http.MethodGet, base+"/clips?operation_id=history-protocol-validation&operation_id=history-other-validation", "")
	if status != 400 {
		t.Fatalf("duplicate query: %d %s", status, data)
	}
	status, data = historyRequest(t, srv.Client(), http.MethodPost, base+"/undo", valid)
	if status != 401 {
		t.Fatalf("unauthenticated: %d %s", status, data)
	}
	badOrigin, err := http.NewRequest(http.MethodPost, base+"/undo", strings.NewReader(valid))
	if err != nil {
		t.Fatal(err)
	}
	badOrigin.Header.Set("Origin", "https://example.invalid")
	badOrigin.Header.Set("Content-Type", "application/json")
	originResponse, err := a.Do(badOrigin)
	if err != nil {
		t.Fatal(err)
	}
	originResponse.Body.Close()
	if originResponse.StatusCode != http.StatusForbidden {
		t.Fatalf("unexpected Origin accepted: %d", originResponse.StatusCode)
	}
	if got := readHistoryHTTP(t, a, base+"/clips"); got.HistoryMeta != state.HistoryMeta {
		t.Fatalf("bad input changed state: %+v", got)
	}
}

func TestHistoryA04OrphanCleanupPreservesUndo(t *testing.T) {
	srv, st := historyTestServer(t)
	a := historyTestClient(t, srv)
	base, pid, sid := seededHistoryProject(t, srv, st, a, 1)
	state := readHistoryHTTP(t, a, base+"/clips")
	url := fmt.Sprintf("%s/clips/%d/delete", base, state.Clips[0].ID)
	status, data := writeAtEpoch(t, a, http.MethodPost, url, "{}", state.Epoch)
	if status != 200 {
		t.Fatalf("delete clip: %d %s", status, data)
	}
	if orphans, err := st.OrphanSources(pid); err != nil || len(orphans) != 0 {
		t.Fatalf("history material advertised as orphan: %+v %v", orphans, err)
	}
	status, data = historyRequest(t, a, http.MethodDelete, fmt.Sprintf("%s/orphans/%d", base, sid), "")
	if status != 409 || !strings.Contains(string(data), "仍可从撤销或重做中恢复") {
		t.Fatalf("history material cleanup: %d %s", status, data)
	}
	now := readHistoryHTTP(t, a, base+"/clips")
	status, data = historyRequest(t, a, http.MethodPost, base+"/undo", historyBody("history-material-undo-01", now))
	got := decodeHistoryHTTP(t, status, data)
	historyOutcome(t, got, "applied")
	if len(got.Clips) != 1 || got.Clips[0].SourceID != sid {
		t.Fatalf("undo reference: %+v", got)
	}
}

type historyHTTPResult struct {
	status int
	body   []byte
	err    error
}

func historyAsync(ctx context.Context, client *http.Client, method, url, body string) <-chan historyHTTPResult {
	done := make(chan historyHTTPResult, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
		if err != nil {
			done <- historyHTTPResult{err: err}
			return
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		res, err := client.Do(req)
		if err != nil {
			done <- historyHTTPResult{err: err}
			return
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		done <- historyHTTPResult{status: res.StatusCode, body: data, err: err}
	}()
	return done
}

func awaitHistory[T any](t *testing.T, c <-chan T) T {
	t.Helper()
	select {
	case result := <-c:
		return result
	case <-time.After(3 * time.Second):
		t.Fatal("未到达受控 HTTP/SQLite 边界")
	}
	var zero T
	return zero
}

func TestHistoryH01H03H04CancellationAndDuplicateWaiters(t *testing.T) {
	srv, st := historyTestServer(t)
	a, b := historyTestClient(t, srv), historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, a, 2)
	before := readHistoryHTTP(t, a, base+"/clips")
	arrived := make(chan string, 8)
	commitRelease := make(chan struct{})
	commitReleased := false
	st.SetLifecycleTestHookForTest(func(boundary string) {
		switch boundary {
		case "historyBeforeLock":
			arrived <- boundary
		case "historyBeforeCommit":
			arrived <- boundary
			<-commitRelease
		}
	})
	defer func() {
		if !commitReleased {
			close(commitRelease)
		}
	}()
	lockHeld, unlock := make(chan struct{}), make(chan struct{})
	go func() { _ = st.WithLock(func() error { close(lockHeld); <-unlock; return nil }) }()
	awaitHistory(t, lockHeld)
	released := false
	defer func() {
		if !released {
			close(unlock)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	const canceledID = "history-canceled-before"
	canceled := historyAsync(ctx, a, http.MethodPost, base+"/undo", historyBody(canceledID, before))
	if got := awaitHistory(t, arrived); got != "historyBeforeLock" {
		t.Fatalf("cancellation boundary: %s", got)
	}
	cancel()
	if got := awaitHistory(t, canceled); got.err == nil {
		t.Fatalf("cancellation still returned: %+v", got)
	}
	if got := readHistoryHTTP(t, b, base+"/clips"); got.HistoryMeta != before.HistoryMeta || len(got.Clips) != 2 {
		t.Fatalf("read behind lock: %+v", got)
	}
	close(unlock)
	released = true
	// 第二个请求进入提交边界后取消。浏览器不读取任何部分结果。
	ctx2, cancel2 := context.WithCancel(context.Background())
	defer cancel2()
	const cutID = "history-canceled-commit"
	cut := historyAsync(ctx2, a, http.MethodPost, base+"/undo", historyBody(cutID, before))
	awaitHistory(t, arrived)
	if got := awaitHistory(t, arrived); got != "historyBeforeCommit" {
		t.Fatalf("commit boundary: %s", got)
	}
	cancel2()
	if got := awaitHistory(t, cut); got.err == nil {
		t.Fatalf("cancellation still returned: %+v", got)
	}
	// 原请求和同一 ID 的重试同时到达写锁，之后只允许一个实际撤销。
	const retryID = "history-two-lock-waiters"
	body := historyBody(retryID, before)
	one := historyAsync(context.Background(), a, http.MethodPost, base+"/undo", body)
	two := historyAsync(context.Background(), b, http.MethodPost, base+"/undo", body)
	for range 2 {
		if got := awaitHistory(t, arrived); got != "historyBeforeLock" {
			t.Fatalf("waiter boundary: %s", got)
		}
	}
	// 三个写者共用此屏障，两个同 ID 请求都可完成。
	close(commitRelease)
	commitReleased = true
	for _, pending := range []<-chan historyHTTPResult{one, two} {
		result := awaitHistory(t, pending)
		if result.err != nil {
			t.Fatal(result.err)
		}
		got := decodeHistoryHTTP(t, result.status, result.body)
		historyOutcome(t, got, "applied")
		if len(got.Clips) != 1 || got.Epoch != before.Epoch+1 {
			t.Fatalf("duplicate advanced state: %+v", got)
		}
	}
	for _, id := range []string{canceledID, cutID} {
		got := readHistoryHTTP(t, b, base+"/clips?operation_id="+id)
		if got.Receipt != nil || got.OperationStatus != "unknown" {
			t.Fatalf("canceled receipt was accepted: %+v", got)
		}
	}
}

func TestHistoryH18ClipReadFailsAsUnit(t *testing.T) {
	srv, st := historyTestServer(t)
	client := historyTestClient(t, srv)
	base, _, _ := seededHistoryProject(t, srv, st, client, 2)
	state := readHistoryHTTP(t, client, base+"/clips")
	if len(state.Clips) != 2 || !state.CanUndo || state.CanRedo || state.Markers != nil || state.Keyframes != nil {
		t.Fatalf("ordinary read: %+v", state)
	}
	if _, err := st.Exec("ALTER TABLE snaps RENAME TO test_snapshot_unavailable"); err != nil {
		t.Fatal(err)
	}
	status, data := historyRequest(t, client, http.MethodGet, base+"/clips", "")
	if status != 500 || strings.Contains(string(data), "\"clips\"") {
		t.Fatalf("partial success: %d %s", status, data)
	}
}

func TestHistoryH34AtomicProjectCopy(t *testing.T) {
	srv, st := historyTestServer(t)
	a, b := historyTestClient(t, srv), historyTestClient(t, srv)
	base, pid, sid := seededHistoryProject(t, srv, st, a, 1)
	before := readHistoryHTTP(t, a, base+"/clips")
	status, data := writeAtEpoch(t, a, http.MethodPost, base+"/markers", `{"position_sec":0.5}`, before.Epoch)
	if status != 201 {
		t.Fatalf("marker: %d %s", status, data)
	}
	barrier := make(chan string, 4)
	release := make(chan struct{})
	defer close(release)
	st.SetLifecycleTestHookForTest(func(step string) {
		if strings.HasPrefix(step, "duplicateProject") {
			barrier <- step
			<-release
		}
	})
	copyReq := historyAsync(context.Background(), a, http.MethodPost, base+"/duplicate", "{}")
	if got := awaitHistory(t, barrier); got != "duplicateProjectPathLease" {
		t.Fatalf("path barrier: %s", got)
	}
	expected := fmt.Sprintf("%s/api/projects/%d", srv.URL, pid+1)
	status, data = historyRequest(t, b, http.MethodGet, expected+"/clips", "")
	if status != 404 {
		t.Fatalf("target visible before INSERT: %d %s", status, data)
	}
	release <- struct{}{}
	if got := awaitHistory(t, barrier); got != "duplicateProjectInserted" {
		t.Fatalf("INSERT barrier: %s", got)
	}
	queueRead := historyAsync(context.Background(), b, http.MethodGet, expected+"/clips", "")
	queueWrite := historyAsync(context.Background(), b, http.MethodPost, expected+"/clips", fmt.Sprintf(`{"source_id":%d}`, sid))
	queueUndo := historyAsync(context.Background(), b, http.MethodPost, expected+"/undo", historyBody("history-copy-premature", store.HistoryState{}))
	select {
	case early := <-queueRead:
		t.Fatalf("copy leaked partial target: %+v", early)
	case <-time.After(30 * time.Millisecond):
	}
	release <- struct{}{}
	if got := awaitHistory(t, barrier); got != "duplicateProjectBeforeCommit" {
		t.Fatalf("COMMIT barrier: %s", got)
	}
	select {
	case early := <-queueRead:
		t.Fatalf("copy leaked before commit: %+v", early)
	case <-time.After(30 * time.Millisecond):
	}
	release <- struct{}{}
	if got := awaitHistory(t, copyReq); got.err != nil || got.status != 200 {
		t.Fatalf("copy failed: %+v", got)
	}
	read := awaitHistory(t, queueRead)
	if got := decodeHistoryHTTP(t, read.status, read.body); len(got.Clips) != 1 || got.Clips[0].SourceID == sid || got.Epoch == 0 {
		t.Fatalf("copy target incomplete: %+v", got)
	}
	if got := awaitHistory(t, queueWrite); got.status != 409 {
		t.Fatalf("premature write: %+v", got)
	}
	undo := awaitHistory(t, queueUndo)
	historyOutcome(t, decodeHistoryHTTP(t, undo.status, undo.body), "conflict")
}

func TestHistoryH35MarkerAndKeyframeReadSnapshots(t *testing.T) {
	for _, kind := range []string{"markers", "keyframes"} {
		t.Run(kind, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.db")
			srv, st := historyTestServerOnPath(t, path)
			a := historyTestClient(t, srv)
			base, pid, _ := seededHistoryProject(t, srv, st, a, 1)
			before := readHistoryHTTP(t, a, base+"/clips")
			clipID := before.Clips[0].ID
			endpoint := base + "/markers"
			event := "markersReadMeta"
			sqlCommand := fmt.Sprintf("INSERT INTO markers(project_id,position_sec,label) VALUES(%d,1,'synthetic')", pid)
			if kind == "keyframes" {
				endpoint = fmt.Sprintf("%s/clips/%d/keyframes", base, clipID)
				event = "keyframesReadMeta"
				sqlCommand = fmt.Sprintf("INSERT INTO keyframes(clip_id,property,time_sec,value) VALUES(%d,'brightness',1,0.1)", clipID)
			}
			arrived, release := make(chan struct{}, 1), make(chan struct{}, 1)
			st.SetLifecycleTestHookForTest(func(step string) {
				if step == event {
					arrived <- struct{}{}
					<-release
				}
			})
			defer close(release)
			read := historyAsync(context.Background(), a, http.MethodGet, endpoint, "")
			awaitHistory(t, arrived)
			second, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer second.Close()
			tx, err := second.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if _, err := tx.Exec(sqlCommand); err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec("UPDATE projects SET version=version+1 WHERE id=?", pid); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			readResult := func(result historyHTTPResult, wantVersion, count int64) {
				t.Helper()
				if result.err != nil || result.status != 200 {
					t.Fatalf("read: %+v", result)
				}
				var decoded struct {
					store.HistoryMeta
					Markers   []store.Marker   `json:"markers"`
					Keyframes []store.Keyframe `json:"keyframes"`
				}
				if err := json.Unmarshal(result.body, &decoded); err != nil {
					t.Fatal(err)
				}
				if decoded.Version != wantVersion || int64(len(decoded.Markers)+len(decoded.Keyframes)) != count {
					t.Fatalf("mixed snapshot: %s", result.body)
				}
			}
			release <- struct{}{}
			readResult(awaitHistory(t, read), before.Version, 0)
			newRead := historyAsync(context.Background(), a, http.MethodGet, endpoint, "")
			awaitHistory(t, arrived)
			release <- struct{}{}
			readResult(awaitHistory(t, newRead), before.Version+1, 1)
		})
	}
}

func TestHistoryH12ProductWritersAdvanceVersion(t *testing.T) {
	srv, st := historyTestServer(t)
	a := historyTestClient(t, srv)
	base, _, source := seededHistoryProject(t, srv, st, a, 2)
	state := readHistoryHTTP(t, a, base+"/clips")
	cid := state.Clips[0].ID
	clip := fmt.Sprintf("%s/clips/%d", base, cid)
	type step struct {
		method, path, body string
		status             int
		changed            bool
	}
	write := func(op step) []byte {
		t.Helper()
		status, data := writeAtEpoch(t, a, op.method, op.path, op.body, state.Epoch)
		if status != op.status {
			t.Fatalf("%s %s: %d %s", op.method, op.path, status, data)
		}
		want := state.Version
		if op.changed {
			want++
		}
		now := readHistoryHTTP(t, a, base+"/clips")
		if now.Version != want || now.Epoch != state.Epoch {
			t.Fatalf("%s generation changed from %+v to %+v; want version %d", op.path, state.HistoryMeta, now.HistoryMeta, want)
		}
		state = now
		return data
	}
	for _, op := range []step{
		{"POST", base + "/clips", fmt.Sprintf(`{"source_id":%d}`, source), 201, true},
		{"PATCH", clip + "/transform", `{"scale":1.5,"brightness":0.2,"fade_in_sec":0.1}`, 200, true},
		{"PATCH", clip + "/transform", `{"scale":1.5}`, 200, false},
		{"PATCH", clip + "/speed", `{"speed":1.5}`, 200, true},
		{"PATCH", clip + "/volume", `{"volume":0,"muted":true}`, 200, true},
		{"PATCH", clip + "/volume", `{"volume":0,"muted":true}`, 200, false},
		{"PATCH", clip + "/reverse", `{"reverse":true}`, 200, true},
		{"POST", clip + "/duplicate", "{}", 200, true},
		{"POST", clip + "/freeze", `{"frame":30}`, 200, true},
	} {
		write(op)
	}
	markerRaw := write(step{"POST", base + "/markers", `{"position_sec":0.3}`, 201, true})
	var marker store.Marker
	if err := json.Unmarshal(markerRaw, &marker); err != nil {
		t.Fatal(err)
	}
	write(step{"DELETE", fmt.Sprintf("%s/markers/%d", base, marker.ID), "", 200, true})
	frameRaw := write(step{"POST", clip + "/keyframes", `{"property":"brightness","value":0.1,"time_sec":0.1}`, 201, true})
	var frame store.Keyframe
	if err := json.Unmarshal(frameRaw, &frame); err != nil {
		t.Fatal(err)
	}
	framePath := fmt.Sprintf("%s/keyframes/%d", base, frame.ID)
	write(step{"PATCH", framePath, `{"value":0.2}`, 200, true})
	write(step{"PATCH", framePath, `{"value":0.2}`, 200, false})
	write(step{"DELETE", framePath, "", 200, true})
}

func TestHistoryH34CopyRollbackKeepsOldProject(t *testing.T) {
	srv, st := historyTestServer(t)
	a, b := historyTestClient(t, srv), historyTestClient(t, srv)
	base, pid, _ := seededHistoryProject(t, srv, st, a, 1)
	start := readHistoryHTTP(t, a, base+"/clips")
	status, data := writeAtEpoch(t, a, "POST", base+"/markers", `{"position_sec":0.5}`, start.Epoch)
	if status != 201 {
		t.Fatalf("seed marker: %d %s", status, data)
	}
	start = readHistoryHTTP(t, a, base+"/clips")
	runSQL := func(query string) {
		t.Helper()
		if _, err := st.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	for _, failure := range []string{"insert", "commit"} {
		t.Run(failure, func(t *testing.T) {
			if failure == "insert" {
				runSQL(`CREATE TRIGGER test_copy_insert BEFORE INSERT ON projects
					WHEN NEW.name LIKE '%(副本)' BEGIN SELECT RAISE(ABORT,'synthetic copy insert'); END`)
				defer runSQL("DROP TRIGGER test_copy_insert")
			} else {
				runSQL("CREATE TABLE test_copy_parent (id INTEGER PRIMARY KEY)")
				runSQL("CREATE TABLE test_copy_child (id INTEGER REFERENCES test_copy_parent(id) DEFERRABLE INITIALLY DEFERRED)")
				runSQL(`CREATE TRIGGER test_copy_commit AFTER INSERT ON projects WHEN NEW.name LIKE '%(副本)'
					BEGIN INSERT INTO test_copy_child(id) VALUES(42); END`)
				defer runSQL("DROP TRIGGER test_copy_commit")
			}
			status, data := historyRequest(t, a, "POST", base+"/duplicate", "{}")
			if status != 500 {
				t.Fatalf("copy %s should fail: %d %s", failure, status, data)
			}
			status, data = historyRequest(t, b, "GET", fmt.Sprintf("%s/api/projects/%d/clips", srv.URL, pid+1), "")
			if status != 404 {
				t.Fatalf("failed copy leaked target: %d %s", status, data)
			}
			got := readHistoryHTTP(t, b, base+"/clips")
			if got.HistoryMeta != start.HistoryMeta || len(got.Clips) != 1 {
				t.Fatalf("failed copy changed original: %+v", got)
			}
		})
	}
}
