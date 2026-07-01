// 性能基线脚本 — P-03 中线帧 scrub p95 响应时间基线。
// 模拟 100 次 scrub 操作（按随机时间秒请求帧抽取端点），测量响应时间并计算 p50/p95/p99。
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
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"os"
	"sort"
	"strconv"
	"time"
)

// 注意：encoding/json 仍用于解析 sources 响应（json.NewDecoder）

// p95ThresholdMs 为 P-03 通过阈值（p95 < 300ms → PASS）
const p95ThresholdMs = 300

// Source 对应后端 store.Source 字段子集（仅取本脚本所需字段）
type Source struct {
	ID          int64   `json:"id"`
	ProjectID   int64   `json:"project_id"`
	ProxyPath   string  `json:"proxy_path"`
	DurationSec float64 `json:"duration_sec"`
	Status      string  `json:"status"`
}

func main() {
	baseURL := flag.String("base-url", "http://localhost:8080", "后端服务地址")
	iterations := flag.Int("iterations", 100, "scrub 模拟次数")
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
	resp, err := client.Post(*baseURL+"/api/login", "application/json", bytes.NewReader([]byte(loginBody)))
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

	// 3. 选择第一个有 proxy_path 且 duration>0 的 ready 素材
	var src *Source
	for i := range listResp.Sources {
		s := &listResp.Sources[i]
		if s.ProxyPath != "" && s.Status == "ready" && s.DurationSec > 0 {
			src = s
			break
		}
	}
	if src == nil {
		log.Fatalf("no source with proxy_path found in project %d", *projectID)
	}

	// 4. 模拟 N 次 scrub，每次请求 /api/projects/:id/sources/:sid/frame?sec=<随机时间秒>
	//    端点对应后端 frameHandler，从代理视频抽取指定时间点的 JPEG 帧。
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	frameURL := fmt.Sprintf("%s/api/projects/%d/sources/%d/frame", *baseURL, *projectID, src.ID)

	latencies := make([]int64, 0, *iterations)
	for i := 0; i < *iterations; i++ {
		// 随机时间点在 [0, duration) 范围内
		sec := rng.Float64() * src.DurationSec
		url := frameURL + "?sec=" + strconv.FormatFloat(sec, 'f', -1, 64)

		start := time.Now()
		r, err := client.Get(url)
		if err != nil {
			log.Fatalf("scrub request %d failed: %v", i+1, err)
		}
		// 读完 body 以便复用连接
		io.Copy(io.Discard, r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			log.Fatalf("scrub request %d returned status %d", i+1, r.StatusCode)
		}
		latencies = append(latencies, time.Since(start).Milliseconds())
	}

	// 5. 计算 p50/p95/p99
	p50 := percentile(latencies, 0.50)
	p95 := percentile(latencies, 0.95)
	p99 := percentile(latencies, 0.99)

	// 6. 输出结果 + 通过判定 (p95 < p95ThresholdMs → PASS)
	verdict := "PASS"
	if p95 >= p95ThresholdMs {
		verdict = "FAIL"
	}
	fmt.Printf("P-03 midframe scrub: p50=%dms p95=%dms p99=%dms (n=%d) [%s]\n",
		p50, p95, p99, *iterations, verdict)

	if verdict == "FAIL" {
		// 通过阈值 p95 < p95ThresholdMs，失败时 exit 1
		os.Exit(1)
	}
}

// percentile 计算已排序延迟数组的指定分位数（线性插值法）。
func percentile(latencies []int64, p float64) int64 {
	if len(latencies) == 0 {
		return 0
	}
	sorted := make([]int64, len(latencies))
	copy(sorted, latencies)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	idx := p * float64(len(sorted)-1)
	lo := int(idx)
	hi := lo + 1
	if hi >= len(sorted) {
		return sorted[lo]
	}
	// 线性插值
	frac := idx - float64(lo)
	return int64(float64(sorted[lo]) + frac*(float64(sorted[hi])-float64(sorted[lo])))
}
