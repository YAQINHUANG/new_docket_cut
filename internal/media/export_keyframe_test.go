package media

// v5.21 TC-4: GenerateSendcmdFiles outTime 截断分支测试。
//
// 覆盖 export.go:419-421 的 `if outTime > dur0 { outTime = dur0 }` 防御性截断分支。
// 触发场景：dur0 极小（如 0.001s）→ dur0*fps < 1 → totalFrames 兜底为 1，
// 当 frame=1 时 outTime=1/fps=0.0333... > dur0=0.001 触发截断。
// 防回归：若截断分支被误删，输出文件中会出现超过 dur0 的时间戳，导致 ffmpeg sendcmd 滤镜
// 在片段结束后继续应用色彩调整，引发色彩闪烁或滤镜溢出错误。

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestGenerateSendcmdFilesOutTimeClamp v5.21 TC-4：
// 构造 dur0=0.001s, fps=30 → totalFrames=int(0.03)=0 → 兜底为 1，
// 当 frame=1 时 outTime=1/30≈0.0333 > dur0=0.001 触发 outTime=dur0 截断。
// 验证：输出文件中所有时间戳均 <= dur0=0.001，无溢出。
func TestGenerateSendcmdFilesOutTimeClamp(t *testing.T) {
	cmdDir := t.TempDir()
	// rawDur=0.001s, speed=1.0 → dur0=0.001, dur0*fps=0.03, int=0, totalFrames兜底为1
	// frame=0: outTime=0/30=0.0 (不截断)
	// frame=1: outTime=1/30≈0.0333 > dur0=0.001 → 截断为 0.001
	clips := []ExportClipV2{
		{
			SrcPath: "/fake/src.mp4",
			InSec:   0.0,
			OutSec:  0.001, // rawDur=0.001s
			Speed:   1.0,
			Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0.0, Value: 0.5},
				{Property: "brightness", TimeSec: 0.001, Value: 1.0},
			},
		},
	}
	fps := 30
	if err := GenerateSendcmdFiles(clips, cmdDir, fps); err != nil {
		t.Fatalf("GenerateSendcmdFiles: %v", err)
	}

	// 读取生成的 cmd 文件
	fpath := filepath.Join(cmdDir, "clip_0.cmd")
	content, err := os.ReadFile(fpath)
	if err != nil {
		t.Fatalf("read cmd file: %v", err)
	}
	body := string(content)
	if body == "" {
		t.Fatal("cmd file should not be empty (has color keyframes)")
	}

	// 验证所有时间戳 <= dur0=0.001
	// 行格式: "<time> eq brightness <value>;"
	dur0 := 0.001
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 lines (frame=0 + frame=1), got %d: %q", len(lines), body)
	}
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) < 2 {
			t.Errorf("line %d: malformed: %q", i, line)
			continue
		}
		ts, perr := strconv.ParseFloat(parts[0], 64)
		if perr != nil {
			t.Errorf("line %d: parse timestamp %q: %v", i, parts[0], perr)
			continue
		}
		// 截断后时间戳不超过 dur0=0.001（允许浮点误差 1e-9）
		if ts > dur0+1e-9 {
			t.Errorf("line %d: timestamp %f > dur0=%f, outTime clamp branch failed (line=%q)", i, ts, dur0, line)
		}
	}

	// 验证 frame=1 行的时间戳确实被截断为 dur0=0.001（非 1/30≈0.0333）
	// 通过查找包含 "0.033" 的行来确认截断未失效
	if strings.Contains(body, "0.033") {
		t.Errorf("body contains 0.033 (untruncated outTime=1/30), clamp branch not applied: %s", body)
	}
}
