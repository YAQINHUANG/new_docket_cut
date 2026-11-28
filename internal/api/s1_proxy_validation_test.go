package api

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"videoeditor/internal/media"
)

func TestS1ImportPublishesOnlySuccessfulValidProxies(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("需要真实软件 FFmpeg")
	}
	for _, mode := range []string{"optional-exit-failure", "optional-empty", "optional-corrupt", "required-exit-failure", "required-empty", "normal"} {
		t.Run(mode, func(t *testing.T) {
			s, st, data, _, request := s1Fixture(t)
			input := filepath.Join(data, "synthetic.mp4")
			cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=red:s=160x90:r=30:d=1", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", input)
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("synthetic generation %v %s", err, b)
			}
			before, err := os.ReadFile(input)
			if err != nil {
				t.Fatal(err)
			}
			wrapper := filepath.Join(t.TempDir(), "controlled-ffmpeg.py")
			// 受控进程故障：仅在本任务输出写入残片/空文件并返回已指定的退出状态。
			script := fmt.Sprintf(`#!/usr/bin/python3
import os,sys
mode=%q
out=sys.argv[-1]
optional=out.endswith("proxy480.mp4")
required=out.endswith("proxy.mp4")
fail=(optional and mode.startswith("optional-")) or (required and mode.startswith("required-"))
if fail:
    with open(out,"wb") as f:
        if not mode.endswith("empty"): f.write(b"controlled incomplete output")
    sys.exit(9 if mode.endswith("exit-failure") else 0)
os.execv("/usr/bin/ffmpeg",["ffmpeg"]+sys.argv[1:])
`, mode)
			if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			s.d.FFmpegBin = wrapper
			s.d.FFprobe = "ffprobe"
			previous := media.VideoCodec
			media.VideoCodec = "libx264"
			defer func() { media.VideoCodec = previous }()
			p, _ := st.CreateProject("synthetic import")
			code, b := request(fmt.Sprintf("/api/projects/%d/sources/import", p.ID), fmt.Sprintf(`{"path":%q}`, input))
			if code != 202 {
				t.Fatalf("import %d %s", code, b)
			}
			s.WaitImports()
			sources, err := st.ListSources(p.ID)
			if err != nil || len(sources) != 1 {
				t.Fatalf("sources %v %v", sources, err)
			}
			source := sources[0]
			if strings.HasPrefix(mode, "required-") {
				if source.Status != "failed" || source.ProxyPath != "" || source.Proxy480 != "" {
					t.Fatalf("required failure published: %+v", source)
				}
			} else {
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
		})
	}
}
