// 性能基线脚本 — P-05 最大缩放档位下条带网格 10×10 渲染 + 逐帧可见。
// 调用 /strip/:id 端点获取缩略图条带，验证 strip_000.jpg ~ strip_099.jpg 全部 100 个 tile
// 返回 200 + image/jpeg Content-Type + 非空响应体 + JPEG 解码尺寸非零。
// 运行方式见 docs/perf/baseline-v1.0.md
//go:build ignore
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strconv"
	"strings"
	"time"

	"image"
	_ "image/jpeg"
)

// Source 对应后端 store.Source 字段子集（仅取本脚本所需字段）
type Source struct {
	ID       int64  `json:"id"`
	StripDir string `json:"strip_dir"`
	Status   string `json:"status"`
}

// tileCount 为 10×10 网格 tile 总数（strip_000.jpg ~ strip_099.jpg）
const tileCount = 100

func main() {
	baseURL := flag.String("base-url", "http://localhost:8080", "后端服务地址")
	projectID := flag.Int64("project-id", 20, "项目 ID（默认 20=benchmark 项目，需根据实际调整）")
	username := flag.String("username", "admin", "登录用户名")
	password := flag.String("password", "admin", "登录密码")
	flag.Parse()

	// 创建带 cookie 持久化的 HTTP 客户端
	jar, err := cookiejar.New(nil)
	if err != nil {
		log.Fatalf("create cookie jar failed: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 30 * time.Second}

	// 1. 登录获取 Cookie (POST /api/login)
	// 后端 struct{ Username, Password string } + BindJSON 大小写不敏感，统一用小写与 shell 脚本一致
	loginBody := fmt.Sprintf(`{"username":%q,"password":%q}`, *username, *password)
	resp, err := client.Post(*baseURL+"/api/login", "application/json", strings.NewReader(loginBody))
	if err != nil {
		log.Fatalf("login request failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Fatalf("login failed: status %d", resp.StatusCode)
	}
	if _, err := io.Copy(io.Discard, resp.Body); err != nil {
		log.Fatalf("discard login body failed: %v", err)
	}

	// 2. 获取项目素材列表 (GET /api/projects/:id/sources)
	resp, err = client.Get(*baseURL + "/api/projects/" + strconv.FormatInt(*projectID, 10) + "/sources")
	if err != nil {
		log.Fatalf("list sources failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Fatalf("list sources failed: status %d", resp.StatusCode)
	}
	var listResp struct {
		Sources []Source `json:"sources"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listResp); err != nil {
		log.Fatalf("decode sources failed: %v", err)
	}

	// 3. 选择第一个有 strip_dir 的 ready 素材
	var src *Source
	for i := range listResp.Sources {
		s := &listResp.Sources[i]
		if s.StripDir != "" && s.Status == "ready" {
			src = s
			break
		}
	}
	if src == nil {
		log.Fatalf("no source with strip_dir found in project %d", *projectID)
	}

	// 4. 循环请求 strip_000.jpg ~ strip_099.jpg 全部 tileCount 个 tile（10×10 网格逐帧可见）
	//    后端 stripHandler 返回 strip_000.jpg ~ strip_099.jpg 共 tileCount 个 tile
	totalStart := time.Now()
	passCount := 0
	failCount := 0
	var firstFail string
	for i := 0; i < tileCount; i++ {
		tileName := fmt.Sprintf("strip_%03d.jpg", i)
		stripURL := fmt.Sprintf("%s/api/projects/%d/sources/%d/strip/%s",
			*baseURL, *projectID, src.ID, tileName)
		r, err := client.Get(stripURL)
		if err != nil {
			failCount++
			if firstFail == "" {
				firstFail = fmt.Sprintf("%s: request failed: %v", tileName, err)
			}
			continue
		}
		body, rerr := io.ReadAll(r.Body)
		r.Body.Close()
		if rerr != nil {
			failCount++
			if firstFail == "" {
				firstFail = fmt.Sprintf("%s: read body failed: %v", tileName, rerr)
			}
			continue
		}
		// 通过判定：返回 200 + size > 0 + Content-Type 以 image/ 开头 + JPEG 解码尺寸非零
		ok := r.StatusCode == http.StatusOK && len(body) > 0 && strings.HasPrefix(r.Header.Get("Content-Type"), "image/")
		if ok {
			if cfg, _, derr := image.DecodeConfig(bytes.NewReader(body)); derr == nil {
				if cfg.Width > 0 && cfg.Height > 0 {
					passCount++
					continue
				}
			}
		}
		failCount++
		if firstFail == "" {
			firstFail = fmt.Sprintf("%s: status=%d size=%d ct=%s", tileName, r.StatusCode, len(body), r.Header.Get("Content-Type"))
		}
	}
	totalElapsed := time.Since(totalStart).Milliseconds()

	// 5. 输出结果 + 通过判定（tileCount/tileCount 才 PASS）
	verdict := "PASS"
	if failCount > 0 {
		verdict = "FAIL"
	}
	fmt.Printf("P-05 zoom-max strip: tiles=%d pass=%d fail=%d total_latency=%dms [%s]\n",
		tileCount, passCount, failCount, totalElapsed, verdict)
	if firstFail != "" {
		fmt.Fprintf(os.Stderr, "  first failure: %s\n", firstFail)
	}

	// 6. 客户端 Canvas 渲染验证（spec P-05 要求"最大缩放档位下条带网格 10×10 渲染"）
	//    本脚本仅验证服务端 tile 返回正常，客户端 Canvas 渲染需在真机测试（Task 2.2）中
	//    设置 Timeline pxPerSecond 为最大值后触发 redraw 测量。记录为已知限制。
	fmt.Fprintf(os.Stderr, "  注：客户端 Canvas 最大缩放档位渲染验证待真机测试补充（见 baseline-v1.0.md 已知限制）\n")

	if verdict == "FAIL" {
		os.Exit(1)
	}
}
