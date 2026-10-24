package api

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"videoeditor/internal/auth"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// 全局日志和环境在这些测试中串行修改，不能使用 t.Parallel。
func captureDiagnosticTiming(t *testing.T) *bytes.Buffer {
	t.Helper()
	var output bytes.Buffer
	writer, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	log.SetOutput(&output)
	log.SetFlags(0)
	log.SetPrefix("")
	t.Cleanup(func() { log.SetOutput(writer); log.SetFlags(flags); log.SetPrefix(prefix) })
	return &output
}

func diagnosticRecords(t *testing.T, output *bytes.Buffer) []map[string]string {
	t.Helper()
	var records []map[string]string
	for _, line := range strings.Split(strings.TrimSpace(output.String()), "\n") {
		if !strings.HasPrefix(line, "event=diagnostic_timing ") {
			continue
		}
		record := map[string]string{}
		for _, field := range strings.Fields(line) {
			key, value, ok := strings.Cut(field, "=")
			if !ok {
				t.Fatalf("非结构化字段 %q", field)
			}
			if _, exists := record[key]; exists {
				t.Fatalf("重复字段 %s", key)
			}
			record[key] = value
		}
		if len(record) != 7 {
			t.Fatalf("日志字段超出白名单: %v", record)
		}
		for _, key := range []string{"event", "route", "request_id", "enter_ns", "exit_ns", "duration_ns", "status"} {
			if _, ok := record[key]; !ok {
				t.Fatalf("缺少字段 %s: %v", key, record)
			}
		}
		records = append(records, record)
	}
	return records
}

func diagnosticFixture(t *testing.T) (*server, http.Handler, *http.Cookie, int64) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	p, err := st.CreateProject("不应进入诊断日志的项目名")
	if err != nil {
		t.Fatal(err)
	}
	a := auth.New("不应进入日志的账号", "")
	s, handler := newServerWithRoutesAndHooks(Deps{Store: st, Auth: a, FPS: 30, SessionLocker: session.New()}, uploadHandlerHooks{})
	return s, handler, &http.Cookie{Name: cookieName, Value: a.NewSession()}, p.ID
}

func diagnosticRequest(handler http.Handler, cookie *http.Cookie, method, path string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	r.Header.Set("Authorization", "Bearer private-header-secret")
	r.Header.Set("X-Diagnostic-Request-Id", "client-controlled-id")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestDiagnosticTimingExactSwitchAndConstructionSnapshot(t *testing.T) {
	for _, value := range []string{"<unset>", "", "0", "true", "01", " 1", "1 ", "1"} {
		t.Run(fmt.Sprintf("value=%q", value), func(t *testing.T) {
			t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", value)
			if value == "<unset>" {
				if err := os.Unsetenv("VIDEOEDITOR_DIAGNOSTIC_TIMING"); err != nil {
					t.Fatal(err)
				}
			}
			output := captureDiagnosticTiming(t)
			s, handler, cookie, id := diagnosticFixture(t)
			enabled := value == "1"
			if (s.diagnosticTiming != nil) != enabled {
				t.Fatalf("开关 %q 未准确生效", value)
			}
			// 构造之后改变环境不能改变已构造处理链。
			if enabled {
				t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", "0")
			} else {
				t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", "1")
			}
			w := diagnosticRequest(handler, cookie, "GET", fmt.Sprintf("/api/projects/%d/sources", id))
			if w.Code != 200 {
				t.Fatalf("业务响应 %d: %s", w.Code, w.Body.String())
			}
			if got := w.Header().Get("X-Diagnostic-Request-Id"); (got != "") != enabled {
				t.Fatalf("响应头 %q", got)
			}
			if got := len(diagnosticRecords(t, output)); got != map[bool]int{false: 0, true: 1}[enabled] {
				t.Fatalf("日志数 %d", got)
			}
		})
	}
}

func TestDiagnosticTimingRouteAuthProjectAndPrivacy(t *testing.T) {
	t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", "1")
	output := captureDiagnosticTiming(t)
	s, handler, cookie, id := diagnosticFixture(t)
	for _, item := range []struct {
		method, path string
		cookie       *http.Cookie
		status       int
	}{
		{"GET", fmt.Sprintf("/api/projects/%d/sources", id), nil, 401},
		{"GET", fmt.Sprintf("/api/projects/%d/clips", id), &http.Cookie{Name: cookieName, Value: "bad-cookie-secret"}, 401},
		{"HEAD", fmt.Sprintf("/api/projects/%d/sources", id), cookie, 404},
		{"POST", fmt.Sprintf("/api/projects/%d/sources", id), cookie, 404},
		{"POST", fmt.Sprintf("/api/projects/%d/clips", id), cookie, 400},
		{"GET", "/api/projects", cookie, 200},
	} {
		w := diagnosticRequest(handler, item.cookie, item.method, item.path)
		if w.Code != item.status || w.Header().Get("X-Diagnostic-Request-Id") != "" {
			t.Fatalf("路由边界 %s %s: %d %v", item.method, item.path, w.Code, w.Header())
		}
	}
	if s.diagnosticTiming.count.Load() != 0 || len(diagnosticRecords(t, output)) != 0 {
		t.Fatal("鉴权前或非目标路由消耗额度")
	}
	for i, route := range []string{"sources", "clips"} {
		w := diagnosticRequest(handler, cookie, "GET", fmt.Sprintf("/api/projects/%d/%s?secret=private-query-secret", id, route))
		if w.Code != 200 || w.Header().Get("X-Diagnostic-Request-Id") != strconv.Itoa(i+1) {
			t.Fatalf("目标路由未正确响应: %d %v", w.Code, w.Header())
		}
	}
	w := diagnosticRequest(handler, cookie, "GET", "/api/projects/999999/sources")
	if w.Code != 404 || !strings.Contains(w.Body.String(), "project not found") {
		t.Fatal("项目校验被改变")
	}
	records := diagnosticRecords(t, output)
	if len(records) != 3 || records[0]["route"] != "sources" || records[1]["route"] != "clips" || records[2]["status"] != "404" {
		t.Fatalf("完成日志 %v", records)
	}
	for i, record := range records {
		if record["request_id"] != strconv.Itoa(i+1) {
			t.Fatalf("编号不匹配: %v", record)
		}
		enter, err1 := strconv.ParseInt(record["enter_ns"], 10, 64)
		exit, err2 := strconv.ParseInt(record["exit_ns"], 10, 64)
		duration, err3 := strconv.ParseInt(record["duration_ns"], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || enter < 0 || exit < enter || duration != exit-enter {
			t.Fatalf("时间关系无效: %v", record)
		}
	}
	for _, secret := range []string{"private-query-secret", "private-header-secret", "bad-cookie-secret", "client-controlled-id", cookie.Value, "不应进入", "/api/projects/"} {
		if strings.Contains(output.String(), secret) {
			t.Fatalf("日志泄漏敏感字段 %q", secret)
		}
	}
}

func TestDiagnosticTimingConcurrentSharedLimitAndUnchangedResponse(t *testing.T) {
	t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", "1")
	output := captureDiagnosticTiming(t)
	s, handler, cookie, id := diagnosticFixture(t)
	// 用同一份内存数据的关闭态响应做对照，避免测试猜测业务 JSON 的表示。
	t.Setenv("VIDEOEDITOR_DIAGNOSTIC_TIMING", "0")
	_, plain := newServerWithRoutesAndHooks(s.d, uploadHandlerHooks{})
	wantBodies := map[string]bool{}
	for _, route := range []string{"sources", "clips"} {
		w := diagnosticRequest(plain, cookie, "GET", fmt.Sprintf("/api/projects/%d/%s", id, route))
		if w.Code != 200 {
			t.Fatalf("关闭态业务响应 %d", w.Code)
		}
		wantBodies[w.Body.String()] = true
	}
	var wait sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 80)
	for i := 0; i < 80; i++ {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			route := []string{"sources", "clips"}[i%2]
			results <- diagnosticRequest(handler, cookie, "GET", fmt.Sprintf("/api/projects/%d/%s", id, route))
		}(i)
	}
	wait.Wait()
	close(results)
	ids := map[string]bool{}
	for w := range results {
		if w.Code != 200 {
			t.Fatalf("额度耗尽改变业务: %d %s", w.Code, w.Body.String())
		}
		if body := w.Body.String(); !wantBodies[body] {
			t.Fatalf("响应内容变化: %s", body)
		}
		if id := w.Header().Get("X-Diagnostic-Request-Id"); id != "" {
			number, err := strconv.Atoi(id)
			if err != nil || number < 1 || number > 64 {
				t.Fatalf("编号不在共享额度内 %q", id)
			}
			if ids[id] {
				t.Fatalf("并发编号重复 %s", id)
			}
			ids[id] = true
		}
	}
	if len(ids) != 64 {
		t.Fatalf("共享额度 %d, 应为64", len(ids))
	}
	records := diagnosticRecords(t, output)
	if len(records) != 64 {
		t.Fatalf("完成日志 %d, 应为64", len(records))
	}
	for _, record := range records {
		id := record["request_id"]
		if !ids[id] {
			t.Fatalf("日志与响应编号不对应: %s", id)
		}
		delete(ids, id)
	}
	if len(ids) != 0 {
		t.Fatalf("响应缺少完成日志: %v", ids)
	}
}

func TestDiagnosticTimingAbnormalDoesNotReportSuccess(t *testing.T) {
	for _, mode := range []string{"panic", "cancel", "http_error"} {
		t.Run(mode, func(t *testing.T) {
			output := captureDiagnosticTiming(t)
			diagnostic := &diagnosticTiming{started: time.Now()}
			router := gin.New()
			router.Use(gin.CustomRecovery(func(c *gin.Context, _ any) { c.AbortWithStatus(500) }))
			router.GET("/", diagnostic.middleware("sources"), func(c *gin.Context) {
				if mode == "panic" {
					panic("合成异常")
				}
				if mode == "http_error" {
					c.Status(503)
					return
				}
				c.Status(200)
			})
			r := httptest.NewRequest("GET", "/", nil)
			if mode == "cancel" {
				ctx, cancel := context.WithCancel(r.Context())
				cancel()
				r = r.WithContext(ctx)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			records := diagnosticRecords(t, output)
			if mode == "http_error" {
				if w.Code != 503 || len(records) != 1 || records[0]["status"] != "503" {
					t.Fatalf("错误状态日志 %v", records)
				}
			} else if len(records) != 0 {
				t.Fatalf("异常被记录为完成: %v", records)
			}
			if mode == "panic" && w.Code != 500 {
				t.Fatalf("恢复行为改变: %d", w.Code)
			}
		})
	}
}
