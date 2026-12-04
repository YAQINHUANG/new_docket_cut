//go:build ignore
package main

// E2E 冒烟测试脚本 — Docker Compose 启动后全链路验证。
// 覆盖：登录 → 新建项目 → 生成素材 → 导入 → 添加片段 → split → trim → transform → undo → redo → 导出 → 清理。
//
// 运行方式：
//   go run docs/perf/smoke-e2e.go -base-url http://localhost:8080
//
// 前置条件：
//   docker compose -f docker-compose.yml -f docker-compose.local.yml up -d --build
//   宿主机 ffmpeg 可用（用于生成测试素材）

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type TestCase struct {
	name string
	fn   func() error
}

var results []TestCase

func record(name string, fn func() error) {
	results = append(results, TestCase{name: name, fn: fn})
}

func main() {
	baseURL := flag.String("base-url", "http://localhost:8080", "后端服务地址")
	mediaDir := flag.String("media-dir", "./media", "宿主机媒体目录（ffmpeg 生成素材到此）")
	// 容器内媒体路径：docker-compose 挂载 ./media:/app/media，后端 pathAllowed 校验 path 必须在 media_roots 下
	containerMediaDir := flag.String("container-media-dir", "/app/media", "容器内媒体目录（import path 需用此路径前缀）")
	flag.Parse()

	jar, err := cookiejar.New(nil)
	if err != nil {
		log.Fatalf("cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 60 * time.Second}

	// 辅助函数
	post := func(path string, body any) ([]byte, int, error) {
		b, _ := json.Marshal(body)
		resp, err := client.Post(*baseURL+path, "application/json", bytes.NewReader(b))
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, nil
	}
	get := func(path string) ([]byte, int, error) {
		resp, err := client.Get(*baseURL + path)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, nil
	}
	patch := func(path string, body any) ([]byte, int, error) {
		b, _ := json.Marshal(body)
		req, err := http.NewRequest("PATCH", *baseURL+path, bytes.NewReader(b))
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, nil
	}
	del := func(path string) (int, error) {
		req, err := http.NewRequest("DELETE", *baseURL+path, nil)
		if err != nil {
			return 0, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		return resp.StatusCode, nil
	}
	uploadFile := func(path string, filePath string) ([]byte, int, error) {
		f, err := os.Open(filePath)
		if err != nil {
			return nil, 0, err
		}
		defer f.Close()
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		part, err := w.CreateFormFile("file", filepath.Base(filePath))
		if err != nil {
			return nil, 0, err
		}
		if _, err := io.Copy(part, f); err != nil {
			return nil, 0, err
		}
		w.Close()
		req, err := http.NewRequest("POST", *baseURL+path, &buf)
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := client.Do(req)
		if err != nil {
			return nil, 0, err
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return data, resp.StatusCode, nil
	}

	var projectID int64
	var sourceID int64
	var clipID int64
	var exportID int64
	var markerID int64
	var uploadSourceID int64

	// ---- 0. 健康检查 ----
	record("健康检查", func() error {
		_, code, err := get("/health")
		if err != nil {
			return fmt.Errorf("health request: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("health status=%d, want 200", code)
		}
		return nil
	})

	// ---- 1. 登录 ----
	record("登录 admin/admin", func() error {
		_, code, err := post("/api/login", map[string]string{"username": "admin", "password": "admin"})
		if err != nil {
			return fmt.Errorf("login: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("login status=%d, want 200", code)
		}
		return nil
	})

	// ---- 2. 新建项目 ----
	record("新建项目", func() error {
		data, code, err := post("/api/projects", map[string]string{"name": "smoke-test-" + time.Now().Format("150405")})
		if err != nil {
			return fmt.Errorf("create project: %w", err)
		}
		if code != 201 {
			return fmt.Errorf("create project status=%d, want 201", code)
		}
		var p struct{ ID int64 `json:"id"` }
		if err := json.Unmarshal(data, &p); err != nil {
			return fmt.Errorf("parse project: %w", err)
		}
		projectID = p.ID
		return nil
	})

	// ---- 3. 生成测试素材 ----
	record("生成测试素材 test-smoke.mp4", func() error {
		videoPath := filepath.Join(*mediaDir, "test-smoke.mp4")
		// 用 ffmpeg 生成 10 秒 720p 测试视频（带噪声，比 testsrc 更真实）
		cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi",
			"-i", "testsrc=duration=10:size=1280x720:rate=30",
			"-vf", "noise=alls=10:allf=t",
			"-c:v", "libx264", "-crf", "23", "-preset", "fast",
			videoPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg generate: %w", err)
		}
		return nil
	})

	// ---- 4. 导入素材 ----
	record("导入素材到项目", func() error {
		// path 必须用容器内路径（/app/media/test-smoke.mp4），后端 pathAllowed 校验 path 在 media_roots 下
		// 注意：用 path.Join 而非 filepath.Join，避免 Windows 宿主机用 '\' 分隔符导致容器内路径解析失败
		importPath := *containerMediaDir + "/test-smoke.mp4"
		_, code, err := post(fmt.Sprintf("/api/projects/%d/sources/import", projectID),
			map[string]string{"path": importPath})
		if err != nil {
			return fmt.Errorf("import: %w", err)
		}
		if code != 200 && code != 201 && code != 202 {
			return fmt.Errorf("import status=%d, want 200/201/202", code)
		}
		return nil
	})

	// ---- 5. 等待代理生成 + 查询源列表 ----
	record("查询源列表（等待代理就绪）", func() error {
		for i := 0; i < 15; i++ {
			data, code, err := get(fmt.Sprintf("/api/projects/%d/sources", projectID))
			if err != nil || code != 200 {
				time.Sleep(2 * time.Second)
				continue
			}
			var resp struct {
				Sources []struct {
					ID     int64  `json:"id"`
					Status string `json:"status"`
				} `json:"sources"`
			}
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parse sources: %w", err)
			}
			if len(resp.Sources) == 0 {
				time.Sleep(2 * time.Second)
				continue
			}
			sourceID = resp.Sources[0].ID
			if resp.Sources[0].Status == "ready" {
				return nil
			}
			time.Sleep(2 * time.Second)
		}
		return fmt.Errorf("source not ready after 30s")
	})

	// ---- 6. 添加片段到时间线 ----
	record("添加片段到时间线", func() error {
		data, code, err := post(fmt.Sprintf("/api/projects/%d/clips", projectID),
			map[string]any{"source_id": sourceID, "in_frame": 0, "out_frame": 150})
		if err != nil {
			return fmt.Errorf("append clip: %w", err)
		}
		if code != 200 && code != 201 {
			return fmt.Errorf("append clip status=%d", code)
		}
		var c struct {
			Clips []struct {
				ID       int64 `json:"id"`
				SourceID int64 `json:"source_id"`
			} `json:"clips"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return fmt.Errorf("parse clip: %w", err)
		}
		if len(c.Clips) != 1 {
			return fmt.Errorf("append clip should return 1 clip, got %d", len(c.Clips))
		}
		if c.Clips[0].ID <= 0 {
			return fmt.Errorf("append clip returned invalid clip id %d", c.Clips[0].ID)
		}
		if c.Clips[0].SourceID != sourceID {
			return fmt.Errorf("append clip source id=%d, want %d", c.Clips[0].SourceID, sourceID)
		}
		clipID = c.Clips[0].ID
		return nil
	})

	// ---- 7. 打开项目会话 ----
	record("打开项目会话", func() error {
		_, code, err := post(fmt.Sprintf("/api/projects/%d/open", projectID), map[string]any{})
		if err != nil {
			return fmt.Errorf("open: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("open status=%d", code)
		}
		return nil
	})

	// ---- 8. Split 片段 ----
	record("Split 片段", func() error {
		data, code, err := post(fmt.Sprintf("/api/projects/%d/clips/split", projectID),
			map[string]any{"clip_id": clipID, "offset": 75})
		if err != nil {
			return fmt.Errorf("split: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("split status=%d", code)
		}
		var resp struct {
			Clips []struct {
				ID int64 `json:"id"`
			} `json:"clips"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("parse split: %w", err)
		}
		if len(resp.Clips) != 2 {
			return fmt.Errorf("split should produce 2 clips, got %d", len(resp.Clips))
		}
		foundOriginal := false
		foundOther := false
		for _, clip := range resp.Clips {
			if clip.ID <= 0 {
				return fmt.Errorf("split returned invalid clip id %d", clip.ID)
			}
			if clip.ID == clipID {
				foundOriginal = true
			} else {
				foundOther = true
			}
		}
		if !foundOriginal || !foundOther {
			return fmt.Errorf("split did not retain original clip %d and create a distinct clip", clipID)
		}
		return nil
	})

	// ---- 9. Transform 变换 ----
	record("Transform 变换", func() error {
		data, code, err := patch(fmt.Sprintf("/api/projects/%d/clips/%d/transform", projectID, clipID),
			map[string]any{"scale": 1.2, "rotation": 90})
		if err != nil {
			return fmt.Errorf("transform: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("transform status=%d", code)
		}
		var resp struct {
			Clips []struct {
				ID       int64   `json:"id"`
				Scale    float64 `json:"scale"`
				Rotation float64 `json:"rotation"`
			} `json:"clips"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("parse transform: %w", err)
		}
		found := false
		for _, clip := range resp.Clips {
			if clip.ID != clipID {
				continue
			}
			found = true
			if clip.Scale != 1.2 || clip.Rotation != 90 {
				return fmt.Errorf("transform clip %d values scale=%v rotation=%v, want scale=1.2 rotation=90", clipID, clip.Scale, clip.Rotation)
			}
			break
		}
		if !found {
			return fmt.Errorf("transform response missing clip %d", clipID)
		}
		return nil
	})

	// ---- 10. Undo ----
	record("Undo 撤销", func() error {
		_, code, err := post(fmt.Sprintf("/api/projects/%d/undo", projectID), map[string]any{})
		if err != nil {
			return fmt.Errorf("undo: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("undo status=%d", code)
		}
		return nil
	})

	// ---- 11. Redo ----
	record("Redo 重做", func() error {
		_, code, err := post(fmt.Sprintf("/api/projects/%d/redo", projectID), map[string]any{})
		if err != nil {
			return fmt.Errorf("redo: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("redo status=%d", code)
		}
		return nil
	})

	// ---- 12. 导出 ----
	record("导出 480p", func() error {
		data, code, err := post(fmt.Sprintf("/api/projects/%d/export", projectID),
			map[string]any{"resolution": "480p", "fps": 30})
		if err != nil {
			return fmt.Errorf("export: %w", err)
		}
		if code != 202 {
			return fmt.Errorf("export status=%d, want 202", code)
		}
		var resp struct {
			ExportID int64 `json:"export_id"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("parse export: %w", err)
		}
		exportID = resp.ExportID
		return nil
	})

	// ---- 13. 轮询导出状态 ----
	record("等待导出完成", func() error {
		for i := 0; i < 30; i++ {
			data, code, err := get(fmt.Sprintf("/api/projects/%d/export", projectID))
			if err != nil || code != 200 {
				time.Sleep(2 * time.Second)
				continue
			}
			var resp struct{ Status string `json:"status"` }
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parse export status: %w", err)
			}
			if resp.Status == "done" || resp.Status == "completed" {
				return nil
			}
			if resp.Status == "failed" {
				return fmt.Errorf("export failed")
			}
			time.Sleep(2 * time.Second)
		}
		return fmt.Errorf("export timeout after 60s")
	})

	// ---- 17. 标记点 add + list 验证 ----
	record("标记点 add + list", func() error {
		data, code, err := post(fmt.Sprintf("/api/projects/%d/markers", projectID),
			map[string]any{"position_sec": 1.5, "label": "smoke", "color": "#ff0000"})
		if err != nil {
			return fmt.Errorf("add marker: %w", err)
		}
		if code != 200 && code != 201 {
			return fmt.Errorf("add marker status=%d, want 200/201, body=%s", code, string(data))
		}
		var m struct{ ID int64 `json:"id"` }
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("parse marker: %w", err)
		}
		markerID = m.ID
		listData, listCode, err := get(fmt.Sprintf("/api/projects/%d/markers", projectID))
		if err != nil {
			return fmt.Errorf("list markers: %w", err)
		}
		if listCode != 200 {
			return fmt.Errorf("list markers status=%d", listCode)
		}
		var listResp struct {
			Markers []struct{ ID int64 `json:"id"` } `json:"markers"`
		}
		if err := json.Unmarshal(listData, &listResp); err != nil {
			return fmt.Errorf("parse markers list: %w", err)
		}
		found := false
		for _, mk := range listResp.Markers {
			if mk.ID == markerID {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("marker %d not in list", markerID)
		}
		return nil
	})

	// ---- 18. 标记点 undo → list 验证消失 ----
	record("标记点 undo", func() error {
		_, code, err := post(fmt.Sprintf("/api/projects/%d/undo", projectID), map[string]any{})
		if err != nil {
			return fmt.Errorf("undo marker: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("undo status=%d, want 200", code)
		}
		listData, listCode, err := get(fmt.Sprintf("/api/projects/%d/markers", projectID))
		if err != nil {
			return fmt.Errorf("list markers after undo: %w", err)
		}
		if listCode != 200 {
			return fmt.Errorf("list markers status=%d", listCode)
		}
		var listResp struct {
			Markers []struct{ ID int64 `json:"id"` } `json:"markers"`
		}
		if err := json.Unmarshal(listData, &listResp); err != nil {
			return fmt.Errorf("parse markers list: %w", err)
		}
		for _, mk := range listResp.Markers {
			if mk.ID == markerID {
				return fmt.Errorf("marker %d still present after undo", markerID)
			}
		}
		return nil
	})

	// ---- 19. 存储管理 GET /api/storage ----
	record("存储管理 GET /api/storage", func() error {
		data, code, err := get(fmt.Sprintf("/api/storage?project_id=%d", projectID))
		if err != nil {
			return fmt.Errorf("storage: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("storage status=%d, want 200", code)
		}
		var resp struct {
			FreeRatio float64     `json:"free_ratio"`
			Orphans   interface{} `json:"orphans"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("parse storage: %w", err)
		}
		if resp.Orphans == nil {
			return fmt.Errorf("storage response missing orphans field")
		}
		return nil
	})

	// ---- 20. 手机上传 multipart ----
	record("手机上传 multipart", func() error {
		uploadPath := filepath.Join(*mediaDir, "test-upload-smoke.mp4")
		cmd := exec.Command("ffmpeg", "-y", "-f", "lavfi",
			"-i", "testsrc=duration=3:size=640x360:rate=30",
			"-c:v", "libx264", "-crf", "28", "-preset", "ultrafast",
			uploadPath)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("ffmpeg upload video: %w", err)
		}
		data, code, err := uploadFile(fmt.Sprintf("/api/projects/%d/sources/upload", projectID), uploadPath)
		if err != nil {
			return fmt.Errorf("upload: %w", err)
		}
		if code != 202 {
			return fmt.Errorf("upload status=%d, want 202, body=%s", code, string(data))
		}
		var src struct{ ID int64 `json:"id"` }
		if err := json.Unmarshal(data, &src); err != nil {
			return fmt.Errorf("parse upload response: %w", err)
		}
		uploadSourceID = src.ID
		return nil
	})

	// ---- 21. 等待上传源 ready ----
	record("等待上传源 ready", func() error {
		for i := 0; i < 15; i++ {
			data, code, err := get(fmt.Sprintf("/api/projects/%d/sources", projectID))
			if err != nil || code != 200 {
				time.Sleep(2 * time.Second)
				continue
			}
			var resp struct {
				Sources []struct {
					ID     int64  `json:"id"`
					Status string `json:"status"`
				} `json:"sources"`
			}
			if err := json.Unmarshal(data, &resp); err != nil {
				return fmt.Errorf("parse sources: %w", err)
			}
			for _, s := range resp.Sources {
				if s.ID == uploadSourceID && s.Status == "ready" {
					return nil
				}
			}
			time.Sleep(2 * time.Second)
		}
		return fmt.Errorf("upload source %d not ready after 30s", uploadSourceID)
	})

	// ---- 22. 孤儿源清理 ----
	record("孤儿源清理", func() error {
		code, err := del(fmt.Sprintf("/api/projects/%d/orphans/%d", projectID, uploadSourceID))
		if err != nil {
			return fmt.Errorf("delete orphan: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("delete orphan status=%d, want 200", code)
		}
		data, listCode, err := get(fmt.Sprintf("/api/storage?project_id=%d", projectID))
		if err != nil {
			return fmt.Errorf("storage after orphan delete: %w", err)
		}
		if listCode != 200 {
			return fmt.Errorf("storage status=%d", listCode)
		}
		var resp struct {
			Orphans []struct{ ID int64 `json:"id"` } `json:"orphans"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("parse storage: %w", err)
		}
		for _, o := range resp.Orphans {
			if o.ID == uploadSourceID {
				return fmt.Errorf("orphan %d still in list after delete", uploadSourceID)
			}
		}
		return nil
	})

	// ---- 23. 清理：删除导出记录 + 删除项目 ----
	record("清理：删除导出记录", func() error {
		code, err := del(fmt.Sprintf("/api/exports/%d", exportID))
		if err != nil {
			return fmt.Errorf("delete export: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("delete export status=%d", code)
		}
		return nil
	})

	record("清理：删除项目", func() error {
		code, err := del(fmt.Sprintf("/api/projects/%d", projectID))
		if err != nil {
			return fmt.Errorf("delete project: %w", err)
		}
		if code != 200 {
			return fmt.Errorf("delete project status=%d", code)
		}
		return nil
	})

	// ---- 执行所有测试 ----
	fmt.Println("== E2E 冒烟测试 ==")
	fmt.Printf("base-url: %s\n\n", *baseURL)

	pass, fail := 0, 0
	for _, tc := range results {
		err := tc.fn()
		if err != nil {
			fmt.Printf("  ❌ FAIL  %s — %v\n", tc.name, err)
			fail++
		} else {
			fmt.Printf("  ✅ PASS  %s\n", tc.name)
			pass++
		}
	}

	fmt.Printf("\n汇总: %d 通过 / %d 失败 / 共 %d 项\n", pass, fail, len(results))
	if fail > 0 {
		os.Exit(1)
	}
}
