package api

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/store"
)

func TestS1ImportPublishesOnlySuccessfulValidProxies(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("需要真实软件 FFmpeg")
	}
	python, err := exec.LookPath("python3")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("受控进程故障需要支持 shebang 的 Python 3 环境")
	}
	for _, mode := range []string{"optional-exit-failure", "optional-empty", "optional-corrupt", "optional-truncated-file",
		"optional-residual-directory", "required-exit-failure", "required-empty", "cancel-after-staging", "replace-after-staging", "normal"} {
		t.Run(mode, func(t *testing.T) {
			s, st, data, _, request := s1Fixture(t)
			input := filepath.Join(data, "synthetic.mp4")
			cmd := exec.Command(ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i",
				"testsrc2=s=160x90:r=30:d=1", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", "-movflags", "+faststart", input)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("synthetic generation %v %s", err, b)
			}
			before, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			control := t.TempDir()
			wrapper := filepath.Join(control, "controlled-ffmpeg.py")
			ready, release := filepath.Join(control, "ready"), filepath.Join(control, "release")
			// 受控进程故障：仅在本任务输出写入残片/空文件并返回已指定的退出状态。
			script := fmt.Sprintf(`#!%s
import os,pathlib,sys,time
mode=%q
out=sys.argv[-1]
optional=out.endswith("proxy480.mp4")
required=out.endswith("proxy.mp4")
if optional and mode.endswith("-after-staging"):
    pathlib.Path(out).write_bytes(b"pending")
    pathlib.Path(%s).touch()
    until=time.monotonic()+12
    while not pathlib.Path(%s).exists() and time.monotonic()<until:
        time.sleep(0.01)
    sys.exit(9)
fail=(optional and mode.startswith("optional-")) or (required and mode.startswith("required-"))
if fail:
    if mode == "optional-residual-directory":
        os.mkdir(out)
        pathlib.Path(out,"partial").write_bytes(b"incomplete")
        sys.exit(9)
    if mode == "optional-truncated-file":
        source=pathlib.Path(%s).read_bytes()
        pathlib.Path(out).write_bytes(source[:len(source)//2])
    else:
        with open(out,"wb") as f:
            if not mode.endswith("empty"): f.write(b"controlled incomplete output")
    sys.exit(9 if mode.endswith("exit-failure") else 0)
os.execv(%s,["ffmpeg"]+sys.argv[1:])
`, python, mode, strconv.Quote(ready), strconv.Quote(release), strconv.Quote(input), strconv.Quote(ffmpeg))
			if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			s.d.FFmpegBin = wrapper
			s.d.FFprobe = "ffprobe"
			p, _ := st.CreateProject("synthetic import")
			code, b := request(fmt.Sprintf("/api/projects/%d/sources/import", p.ID), fmt.Sprintf(`{"path":%q}`, input))
			if code != 202 {
				t.Fatalf("import %d %s", code, b)
			}
			replacement, replacementProxy := "", ""
			if strings.HasSuffix(mode, "-after-staging") {
				deadline := time.Now().Add(10 * time.Second)
				for {
					if _, err := os.Stat(ready); err == nil {
						break
					}
					if time.Now().After(deadline) {
						t.Fatal("import did not produce staged output")
					}
					time.Sleep(10 * time.Millisecond)
				}
				sources, err := st.ListSources(p.ID)
				if err != nil || len(sources) != 1 {
					t.Fatalf("pending source: %v %v", sources, err)
				}
				if mode == "cancel-after-staging" {
					if !s.cancelImportTasks([]int64{sources[0].ID}, 0) {
						t.Fatal("staged import did not stop")
					}
				} else {
					replacement = filepath.Join(data, "replacement.mp4")
					if err := os.WriteFile(replacement, before, 0o600); err != nil {
						t.Fatal(err)
					}
					replacementProxy = filepath.Join(data, "proxy", "replacement.mp4")
					s1Write(t, replacementProxy, "new-generation")
					if err := st.RelinkSource(sources[0].ID, replacement, store.SourceMeta{Proxy720: replacementProxy, Status: "ready"}); err != nil {
						t.Fatal(err)
					}
					s1Write(t, release, "")
				}
			}
			s.WaitImports()
			sources, err := st.ListSources(p.ID)
			if err != nil || len(sources) != 1 {
				t.Fatalf("sources %v %v", sources, err)
			}
			source := sources[0]
			switch {
			case mode == "cancel-after-staging":
				if source.Status == "ready" || source.ProxyPath != "" || source.Proxy480 != "" {
					t.Fatal("canceled task published staged output")
				}
			case mode == "replace-after-staging":
				if source.Status != "ready" || source.Path != replacement || source.ProxyPath != replacementProxy || source.Proxy480 != "" {
					t.Fatalf("superseded task changed replacement: %+v", source)
				}
				checkFixtureBytes(t, replacement, string(before))
				if body, err := os.ReadFile(replacementProxy); err != nil || string(body) != "new-generation" {
					t.Fatalf("superseded task removed replacement: %q %v", body, err)
				}
			case strings.HasPrefix(mode, "required-"):
				if source.Status != "failed" || source.ProxyPath != "" || source.Proxy480 != "" {
					t.Fatalf("required failure published: %+v", source)
				}
			default:
				if source.Status != "ready" || source.ProxyPath == "" {
					t.Fatalf("valid required proxy unavailable: %+v", source)
				}
				if err := s.validateImportProxy(t.Context(), source.ProxyPath); err != nil {
					t.Fatal(err)
				}
				if strings.HasPrefix(mode, "optional-") && source.Proxy480 != "" {
					t.Fatal("failed optional proxy published")
				}
				if mode == "normal" && source.Proxy480 == "" {
					t.Fatal("valid optional proxy missing")
				}
			}
			after, err := os.ReadFile(input)
			if err != nil || string(after) != string(before) {
				t.Fatal("import modified original synthetic source")
			}
			taskDirs, err := filepath.Glob(filepath.Join(data, "import-tasks", "*", "*"))
			if err != nil || (physicalCleanupCount(t, data, 1) == 1 && len(taskDirs) != 0) {
				t.Fatalf("import left staged assets: %v %v", taskDirs, err)
			}
			if strings.HasSuffix(mode, "-after-staging") || strings.HasPrefix(mode, "required-") {
				published, err := filepath.Glob(filepath.Join(data, "proxy", "*-import-*.mp4"))
				if err != nil || len(published) != 0 {
					t.Fatalf("failed or superseded task left published proxies: %v %v", published, err)
				}
			}
		})
	}
}
