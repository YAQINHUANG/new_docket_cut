package api

// v5.21 SEC-6: getAIPlanStatusHandler / getAIPlanLightweightStatusHandler 调用 refreshSessionLock 回归测试。
//
// 防止长时间轮询期间 session lock 过期被其他端踢下线。
// 验证：GET /ai-plans/:pid 与 GET /ai-plans/:pid/status 均触发 SessionLocker.Refresh。

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/store"
)

// fakeSessionLocker 实现 api.SessionLocker 接口，记录 Refresh 调用次数（v5.21 SEC-6 回归测试用）。
type fakeSessionLocker struct {
	refreshCount int32
}

func (f *fakeSessionLocker) Acquire(projectID int64, token string) (bool, time.Time) {
	return true, time.Time{}
}
func (*fakeSessionLocker) Conflict(int64, string) (bool, time.Time) { return false, time.Time{} }
func (f *fakeSessionLocker) Release(projectID int64, token string)  {}
func (f *fakeSessionLocker) Refresh(projectID int64, token string) {
	atomic.AddInt32(&f.refreshCount, 1)
}
func (f *fakeSessionLocker) ForceAcquire(projectID int64, token string) {}

// newTestServerWithStoreDepsAndLocker 构造带自定义 store + hash + session locker 的 httptest server。
func newTestServerWithStoreDepsAndLocker(t *testing.T, st *store.Store, hash []byte, locker SessionLocker) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(New(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FPS:           30,
		SessionLocker: locker,
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestGetAIPlanStatusRefreshesSessionLock v5.21 SEC-6 回归测试：
// 验证 GET /api/projects/:id/ai-plans/:pid 调用 refreshSessionLock（防轮询期间 session lock 过期）。
func TestGetAIPlanStatusRefreshesSessionLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	locker := &fakeSessionLocker{}
	srv := newTestServerWithStoreDepsAndLocker(t, st, hash, locker)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "pending")

	// GET /ai-plans/:pid 应触发 Refresh
	r, err := client.Get(apiURL("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(planID, 10)))
	if err != nil {
		t.Fatalf("GET /ai-plans/:pid error: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /ai-plans/:pid want 200 got %d", r.StatusCode)
	}
	if atomic.LoadInt32(&locker.refreshCount) == 0 {
		t.Errorf("SEC-6: GET /ai-plans/:pid 应触发 refreshSessionLock，但 Refresh 未被调用")
	}
}

// TestGetAIPlanLightweightStatusRefreshesSessionLock v5.21 SEC-6 回归测试：
// 验证 GET /api/projects/:id/ai-plans/:pid/status 调用 refreshSessionLock。
func TestGetAIPlanLightweightStatusRefreshesSessionLock(t *testing.T) {
	st, _ := store.Open(":memory:")
	hash, _ := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	locker := &fakeSessionLocker{}
	srv := newTestServerWithStoreDepsAndLocker(t, st, hash, locker)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar}
	apiURL := func(p string) string { return srv.URL + "/api" + p }
	post := func(p, b string) *http.Response {
		r, _ := client.Post(apiURL(p), "application/json", strings.NewReader(b))
		return r
	}
	post("/login", `{"username":"admin","password":"pw"}`)
	var proj struct{ ID int64 }
	json.NewDecoder(post("/projects", `{"name":"P"}`).Body).Decode(&proj)
	planID, _ := st.CreateAIPlanWithStatus(proj.ID, `{"v":1}`, "generating")

	// GET /ai-plans/:pid/status 应触发 Refresh
	r, err := client.Get(apiURL("/projects/" + strconv.FormatInt(proj.ID, 10) + "/ai-plans/" + strconv.FormatInt(planID, 10) + "/status"))
	if err != nil {
		t.Fatalf("GET /ai-plans/:pid/status error: %v", err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /ai-plans/:pid/status want 200 got %d", r.StatusCode)
	}
	if atomic.LoadInt32(&locker.refreshCount) == 0 {
		t.Errorf("SEC-6: GET /ai-plans/:pid/status 应触发 refreshSessionLock，但 Refresh 未被调用")
	}
}
