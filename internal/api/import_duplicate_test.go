package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/store"
	"videoeditor/internal/wshub"
)

// 使用默认异步调度和真实 Hub；去重成功路径不需要解码素材。
func TestDuplicateImportHTTPPublishesExists(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "duplicate.mp4")
	if err := os.WriteFile(path, []byte("受控重复导入内容"), 0600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	project, err := st.CreateProject("重复导入")
	if err != nil {
		t.Fatal(err)
	}
	quick, err := media.QuickHash(path)
	if err != nil {
		t.Fatal(err)
	}
	full, err := media.ContentHash(path)
	if err != nil {
		t.Fatal(err)
	}
	existing, err := st.CreateSourceWithQuickHash(project.ID, path, quick)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(existing.ID, store.SourceMeta{QuickHash: quick, ContentHash: full, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	hub := wshub.New()
	apiServer, handler := NewWithServer(Deps{Store: st, Auth: auth.New("admin", string(hash)), DataDir: root, MediaRoots: []string{root}, FPS: 30, WS: hub})
	srv := httptest.NewServer(handler)
	t.Cleanup(func() { apiServer.BeginShutdown(); srv.Close(); apiServer.WaitImports() })
	ch := hub.Subscribe(project.ID)
	defer hub.Unsubscribe(project.ID, ch)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	resp, err := client.Post(srv.URL+"/api/login", "application/json", strings.NewReader(`{"username":"admin","password":"pw"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("登录失败: %d", resp.StatusCode)
	}
	body, err := json.Marshal(map[string]string{"path": path})
	if err != nil {
		t.Fatal(err)
	}
	resp, err = client.Post(fmt.Sprintf("%s/api/projects/%d/sources/import", srv.URL, project.ID), "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	var pending store.Source
	if err := json.NewDecoder(resp.Body).Decode(&pending); err != nil {
		resp.Body.Close()
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusAccepted || pending.ID == existing.ID {
		t.Fatalf("生产异步入口未返回临时Source: %d %+v", resp.StatusCode, pending)
	}
	if !apiServer.WaitImportsTimeout(5 * time.Second) {
		t.Fatal("导入任务未收敛")
	}
	var events []map[string]any
	for {
		select {
		case data := <-ch:
			var event map[string]any
			if err := json.Unmarshal(data, &event); err != nil {
				t.Fatal(err)
			}
			events = append(events, event)
		default:
			goto drained
		}
	}
drained:
	count := 0
	for _, event := range events {
		if event["status"] == "exists" && event["source_id"] == float64(pending.ID) {
			count++
		}
	}
	if count != 1 {
		t.Errorf("去重完成必须发布一次exists: count=%d events=%v", count, events)
	}
	sources, err := st.ListSources(project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(sources) != 1 || sources[0].ID != existing.ID {
		t.Fatalf("去重未正确保留原素材: %+v", sources)
	}
}

func TestDuplicateImportHTTPArchiveOrSourceReplacement(t *testing.T) {
	for _, tc := range []struct {
		name           string
		archiveProject bool
	}{
		{name: "archive waits for active import", archiveProject: true},
		{name: "source generation replaced"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "duplicate.mp4")
			if err := os.WriteFile(path, []byte("受控重复导入内容"), 0600); err != nil {
				t.Fatal(err)
			}
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			project, err := st.CreateProject("重复导入并发")
			if err != nil {
				t.Fatal(err)
			}
			quick, err := media.QuickHash(path)
			if err != nil {
				t.Fatal(err)
			}
			full, err := media.ContentHash(path)
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := st.CreateSourceWithQuickHash(project.ID, path, quick)
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(candidate.ID, store.SourceMeta{QuickHash: quick, ContentHash: full, Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			started := make(chan struct{})
			release := make(chan struct{})
			var startOnce sync.Once
			hub := wshub.New()
			passwordHash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.MinCost)
			if err != nil {
				t.Fatal(err)
			}
			apiServer, handler := NewWithServer(Deps{
				Store: st, Auth: auth.New("admin", string(passwordHash)), DataDir: root, MediaRoots: []string{root}, FPS: 30, WS: hub,
				ContentHashFileFn: func(ctx context.Context, file *os.File) (string, error) {
					startOnce.Do(func() { close(started) })
					select {
					case <-release:
						return media.ContentHashFileContext(ctx, file)
					case <-ctx.Done():
						return "", ctx.Err()
					}
				},
			})
			srv := httptest.NewServer(handler)
			t.Cleanup(func() { apiServer.BeginShutdown(); srv.Close(); apiServer.WaitImports() })
			ch := hub.Subscribe(project.ID)
			defer hub.Unsubscribe(project.ID, ch)
			jar, _ := cookiejar.New(nil)
			client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
			post := func(url, body string) *http.Response {
				t.Helper()
				resp, err := client.Post(url, "application/json", strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				return resp
			}
			resp := post(srv.URL+"/api/login", `{"username":"admin","password":"pw"}`)
			resp.Body.Close()
			resp = post(fmt.Sprintf("%s/api/projects/%d/sources/import", srv.URL, project.ID), fmt.Sprintf(`{"path":%q}`, path))
			var pending store.Source
			if err := json.NewDecoder(resp.Body).Decode(&pending); err != nil {
				resp.Body.Close()
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusAccepted {
				t.Fatalf("导入状态=%d", resp.StatusCode)
			}
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("完整hash未进入受控等待点")
			}
			if tc.archiveProject {
				req, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID), nil)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusConflict {
					t.Fatalf("移出项目应保护在途导入，状态=%d", resp.StatusCode)
				}
			} else {
				if err := st.RelinkSource(pending.ID, path, store.SourceMeta{Status: "pending"}); err != nil {
					t.Fatal(err)
				}
			}
			close(release)
			if !apiServer.WaitImportsTimeout(5 * time.Second) {
				t.Fatal("导入任务未收敛")
			}
			if tc.archiveProject {
				req, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID), nil)
				if err != nil {
					t.Fatal(err)
				}
				resp, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("导入结束后可以移出项目，状态=%d", resp.StatusCode)
				}
				sources, err := st.ListSources(project.ID)
				if err != nil || len(sources) != 1 || sources[0].ID != candidate.ID {
					t.Fatalf("移出项目应保留导入结果: %+v %v", sources, err)
				}
				checkFixtureBytes(t, path, "受控重复导入内容")
				return
			}
			for {
				select {
				case data := <-ch:
					var event map[string]any
					if err := json.Unmarshal(data, &event); err != nil {
						t.Fatal(err)
					}
					if event["status"] == "exists" && event["source_id"] == float64(pending.ID) {
						t.Fatalf("旧任务发布了迟到 exists: %v", event)
					}
				default:
					return
				}
			}
		})
	}
}

func TestCompleteDuplicateImportCancelAndLateEvent(t *testing.T) {
	for _, tc := range []struct {
		name               string
		cancelFirst        bool
		deleteProjectFirst bool
		want               bool
	}{
		{name: "cancel before delete", cancelFirst: true},
		{name: "delete before cancel", want: true},
		{name: "project removed", deleteProjectFirst: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st, err := store.Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			project, err := st.CreateProject("去重终态")
			if err != nil {
				t.Fatal(err)
			}
			candidate, err := st.CreateSourceWithQuickHash(project.ID, "ready.mp4", "quick")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.UpdateSourceMeta(candidate.ID, store.SourceMeta{ContentHash: "same-hash", Status: "ready"}); err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSourceWithQuickHash(project.ID, "pending.mp4", "quick")
			if err != nil {
				t.Fatal(err)
			}
			generation, err := st.GetSourceImportGeneration(src.ID)
			if err != nil {
				t.Fatal(err)
			}
			hub := wshub.New()
			ch := hub.Subscribe(project.ID)
			s := &server{d: Deps{Store: st, WS: hub}}
			task := s.newImportTask(src.ID, project.ID, generation, nil)
			if tc.cancelFirst {
				task.cancel()
			}
			if tc.deleteProjectFirst {
				if err := st.DeleteProject(project.ID); err != nil {
					t.Fatal(err)
				}
			}
			deleted := s.completeDuplicateImport(task, candidate.ID, "same-hash")
			if !tc.cancelFirst {
				task.cancel()
			}
			if deleted != tc.want || s.completeDuplicateImport(task, candidate.ID, "same-hash") {
				t.Fatalf("场景=%s 删除结果=%t", tc.name, deleted)
			}
			count := 0
			for {
				select {
				case data := <-ch:
					var event map[string]any
					if err := json.Unmarshal(data, &event); err != nil {
						t.Fatal(err)
					}
					if event["status"] == "exists" {
						count++
					}
				default:
					goto drained
				}
			}
		drained:
			want := 0
			if tc.want {
				want = 1
			}
			if count != want {
				t.Fatalf("场景=%s exists次数=%d 预期=%d", tc.name, count, want)
			}
			hub.Unsubscribe(project.ID, ch)
			st.Close()
		})
	}
}

func TestDuplicateImportTaskReplacementKeepsNewTask(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	project, err := st.CreateProject("任务替换")
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := st.CreateSourceWithQuickHash(project.ID, "ready.mp4", "quick")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(candidate.ID, store.SourceMeta{ContentHash: "same-hash", Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSourceWithQuickHash(project.ID, "pending.mp4", "quick")
	if err != nil {
		t.Fatal(err)
	}
	oldGeneration, err := st.GetSourceImportGeneration(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	hub := wshub.New()
	ch := hub.Subscribe(project.ID)
	defer hub.Unsubscribe(project.ID, ch)
	s := &server{d: Deps{Store: st, WS: hub}}
	oldTask := s.newImportTask(src.ID, project.ID, oldGeneration, nil)
	if err := st.RelinkSource(src.ID, "replacement.mp4", store.SourceMeta{Status: "pending"}); err != nil {
		t.Fatal(err)
	}
	newGeneration, err := st.GetSourceImportGeneration(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	newTask := s.newImportTask(src.ID, project.ID, newGeneration, nil)
	oldTask.cancel()
	s.finishImportTask(oldTask)
	<-oldTask.done
	if s.completeDuplicateImport(oldTask, candidate.ID, "same-hash") {
		t.Fatal("被替换的旧任务删除了新代次素材")
	}
	registry := s.importTaskRegistry()
	registry.mu.Lock()
	_, retained := registry.bySource[src.ID][newTask]
	registry.mu.Unlock()
	if !retained || newTask.ctx.Err() != nil {
		t.Fatal("旧任务结束清理了新任务登记或取消了新任务")
	}
	select {
	case data := <-ch:
		t.Fatalf("旧任务发布了迟到事件: %s", data)
	default:
	}
	s.finishImportTask(newTask)
	<-newTask.done
}
