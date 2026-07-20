package media

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestInterpolateKeyframesNoKeyframes 无关键帧时应返回 false
func TestInterpolateKeyframesNoKeyframes(t *testing.T) {
	v, ok := interpolateKeyframes(nil, "brightness", 1.0)
	if ok {
		t.Fatalf("无关键帧应返回 false, got v=%v ok=%v", v, ok)
	}
	v, ok = interpolateKeyframes([]ExportKeyframe{}, "brightness", 1.0)
	if ok {
		t.Fatalf("空关键帧列表应返回 false, got v=%v ok=%v", v, ok)
	}
}

// TestInterpolateKeyframesSingleKeyframe 单关键帧应返回恒定值
func TestInterpolateKeyframesSingleKeyframe(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.5, Easing: "linear"},
	}
	v, ok := interpolateKeyframes(kfs, "brightness", 0)
	if !ok || v != 0.5 {
		t.Fatalf("单关键帧应返回恒定值 0.5, got v=%v ok=%v", v, ok)
	}
	v, ok = interpolateKeyframes(kfs, "brightness", 100)
	if !ok || v != 0.5 {
		t.Fatalf("单关键帧应返回恒定值 0.5, got v=%v ok=%v", v, ok)
	}
}

// TestInterpolateKeyframesLinear 线性插值
func TestInterpolateKeyframesLinear(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
		{Property: "brightness", TimeSec: 10, Value: 1.0, Easing: "linear"},
	}
	// 中点应为 0.5
	v, ok := interpolateKeyframes(kfs, "brightness", 5.0)
	if !ok || math.Abs(v-0.5) > 1e-9 {
		t.Fatalf("线性插值中点应为 0.5, got v=%v", v)
	}
	// 1/4 处应为 0.25
	v, _ = interpolateKeyframes(kfs, "brightness", 2.5)
	if math.Abs(v-0.25) > 1e-9 {
		t.Fatalf("线性插值 1/4 处应为 0.25, got v=%v", v)
	}
}

// TestInterpolateKeyframesClamp 超出范围应钳制到端点值
func TestInterpolateKeyframesClamp(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 2, Value: 0.2, Easing: "linear"},
		{Property: "brightness", TimeSec: 8, Value: 0.8, Easing: "linear"},
	}
	// t < 第一个关键帧 → 返回第一个值
	v, ok := interpolateKeyframes(kfs, "brightness", 0)
	if !ok || v != 0.2 {
		t.Fatalf("t < 首帧应返回 0.2, got v=%v", v)
	}
	// t > 最后一个关键帧 → 返回最后一个值
	v, _ = interpolateKeyframes(kfs, "brightness", 100)
	if v != 0.8 {
		t.Fatalf("t > 末帧应返回 0.8, got v=%v", v)
	}
}

// TestInterpolateKeyframesEaseIn ease_in 缓动
func TestInterpolateKeyframesEaseIn(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "ease_in"},
		{Property: "brightness", TimeSec: 10, Value: 1.0, Easing: "ease_in"},
	}
	// 中点 progress=0.5, ease_in: 0.5*0.5=0.25
	v, _ := interpolateKeyframes(kfs, "brightness", 5.0)
	if math.Abs(v-0.25) > 1e-9 {
		t.Fatalf("ease_in 中点应为 0.25, got v=%v", v)
	}
}

// TestInterpolateKeyframesEaseOut ease_out 缓动
func TestInterpolateKeyframesEaseOut(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "ease_out"},
		{Property: "brightness", TimeSec: 10, Value: 1.0, Easing: "ease_out"},
	}
	// 中点 progress=0.5, ease_out: 1-(1-0.5)^2=0.75
	v, _ := interpolateKeyframes(kfs, "brightness", 5.0)
	if math.Abs(v-0.75) > 1e-9 {
		t.Fatalf("ease_out 中点应为 0.75, got v=%v", v)
	}
}

// TestInterpolateKeyframesEaseInOut ease_in_out 缓动
func TestInterpolateKeyframesEaseInOut(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "ease_in_out"},
		{Property: "brightness", TimeSec: 10, Value: 1.0, Easing: "ease_in_out"},
	}
	// 中点 progress=0.5, ease_in_out: 2*0.5*0.5=0.5（前半段公式）
	v, _ := interpolateKeyframes(kfs, "brightness", 5.0)
	if math.Abs(v-0.5) > 1e-9 {
		t.Fatalf("ease_in_out 中点应为 0.5, got v=%v", v)
	}
	// 1/4 处 progress=0.25, ease_in_out: 2*0.25*0.25=0.125
	v, _ = interpolateKeyframes(kfs, "brightness", 2.5)
	if math.Abs(v-0.125) > 1e-9 {
		t.Fatalf("ease_in_out 1/4 处应为 0.125, got v=%v", v)
	}
	// 3/4 处 progress=0.75, ease_in_out: 1-(-2*0.75+2)^2/2=1-0.25/2=0.875
	v, _ = interpolateKeyframes(kfs, "brightness", 7.5)
	if math.Abs(v-0.875) > 1e-9 {
		t.Fatalf("ease_in_out 3/4 处应为 0.875, got v=%v", v)
	}
}

// TestInterpolateKeyframesMultipleProperties 多属性混合应只返回请求属性的插值
func TestInterpolateKeyframesMultipleProperties(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 0, Value: 0.1, Easing: "linear"},
		{Property: "brightness", TimeSec: 10, Value: 0.9, Easing: "linear"},
		{Property: "contrast", TimeSec: 0, Value: 1.0, Easing: "linear"},
		{Property: "contrast", TimeSec: 10, Value: 2.0, Easing: "linear"},
		{Property: "scale", TimeSec: 0, Value: 1.0, Easing: "linear"},
	}
	// brightness 中点应为 0.5
	v, ok := interpolateKeyframes(kfs, "brightness", 5.0)
	if !ok || math.Abs(v-0.5) > 1e-9 {
		t.Fatalf("brightness 中点应为 0.5, got v=%v ok=%v", v, ok)
	}
	// contrast 中点应为 1.5
	v, _ = interpolateKeyframes(kfs, "contrast", 5.0)
	if math.Abs(v-1.5) > 1e-9 {
		t.Fatalf("contrast 中点应为 1.5, got v=%v", v)
	}
	// saturation 无关键帧
	_, ok = interpolateKeyframes(kfs, "saturation", 5.0)
	if ok {
		t.Fatal("saturation 无关键帧应返回 false")
	}
}

// TestInterpolateKeyframesUnsorted 关键帧未排序时应正确插值
func TestInterpolateKeyframesUnsorted(t *testing.T) {
	kfs := []ExportKeyframe{
		{Property: "brightness", TimeSec: 10, Value: 1.0, Easing: "linear"},
		{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
	}
	v, ok := interpolateKeyframes(kfs, "brightness", 5.0)
	if !ok || math.Abs(v-0.5) > 1e-9 {
		t.Fatalf("未排序关键帧中点应为 0.5, got v=%v ok=%v", v, ok)
	}
}

// TestHasColorKeyframes 验证色彩关键帧检测
func TestHasColorKeyframes(t *testing.T) {
	if hasColorKeyframes(nil) {
		t.Fatal("nil 应返回 false")
	}
	if hasColorKeyframes([]ExportKeyframe{{Property: "tx"}}) {
		t.Fatal("tx 关键帧不应判定为色彩关键帧")
	}
	if !hasColorKeyframes([]ExportKeyframe{{Property: "brightness"}}) {
		t.Fatal("brightness 关键帧应判定为色彩关键帧")
	}
	if !hasColorKeyframes([]ExportKeyframe{{Property: "tx"}, {Property: "saturation"}}) {
		t.Fatal("混合关键帧中有 saturation 应判定为色彩关键帧")
	}
}

// TestGenerateSendcmdFiles 验证 sendcmd 命令文件生成
func TestGenerateSendcmdFiles(t *testing.T) {
	tmpDir := t.TempDir()
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 2, Speed: 1.0,
			Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
				{Property: "brightness", TimeSec: 2, Value: 0.5, Easing: "linear"},
			},
		},
		{
			SrcPath: "b.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 2, Speed: 1.0,
			// 无关键帧
		},
	}
	if err := GenerateSendcmdFiles(clips, tmpDir, 30); err != nil {
		t.Fatalf("generate sendcmd files: %v", err)
	}
	// 第一个片段应有 CmdFile
	if clips[0].CmdFile == "" {
		t.Fatal("clip 0 with keyframes should have CmdFile set")
	}
	// 第二个片段不应有 CmdFile
	if clips[1].CmdFile != "" {
		t.Fatal("clip 1 without keyframes should not have CmdFile")
	}
	// 验证文件内容
	data, err := os.ReadFile(clips[0].CmdFile)
	if err != nil {
		t.Fatalf("read cmd file: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "eq brightness") {
		t.Errorf("cmd file should contain 'eq brightness' commands, got: %s", content)
	}
	// 首帧 brightness 应为 0
	if !strings.Contains(content, "eq brightness 0;") {
		t.Errorf("cmd file should contain initial brightness 0, got: %s", content)
	}
}

// TestGenerateSendcmdFilesEmptyDir 空目录或无效 fps 应跳过
func TestGenerateSendcmdFilesEmptyDir(t *testing.T) {
	clips := []ExportClipV2{
		{InSec: 0, OutSec: 2, Keyframes: []ExportKeyframe{{Property: "brightness", TimeSec: 0, Value: 0.1}}},
	}
	// 空 cmdDir 应跳过
	if err := GenerateSendcmdFiles(clips, "", 30); err != nil {
		t.Fatalf("empty cmdDir should not error: %v", err)
	}
	if clips[0].CmdFile != "" {
		t.Fatal("empty cmdDir should not set CmdFile")
	}
	// fps=0 应跳过
	if err := GenerateSendcmdFiles(clips, t.TempDir(), 0); err != nil {
		t.Fatalf("fps=0 should not error: %v", err)
	}
	if clips[0].CmdFile != "" {
		t.Fatal("fps=0 should not set CmdFile")
	}
}

// TestExportArgsV2KeyframeSendcmd 有关键帧时 filter_complex 应包含 sendcmd
func TestExportArgsV2KeyframeSendcmd(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: false,
			Brightness: 0.0, Contrast: 1.0, Saturation: 1.0,
			CmdFile: "/tmp/test.cmd",
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if !strings.Contains(fc, "sendcmd=c=/tmp/test.cmd") {
		t.Errorf("filter_complex should contain sendcmd, got: %s", fc)
	}
	if !strings.Contains(fc, "eq=brightness=") {
		t.Errorf("filter_complex should contain eq filter, got: %s", fc)
	}
}

// TestExportArgsV2NoKeyframeNoSendcmd 无关键帧时不应包含 sendcmd
func TestExportArgsV2NoKeyframeNoSendcmd(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: false,
			Brightness: 0.2, Contrast: 1.0, Saturation: 1.0,
			// CmdFile 为空
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if strings.Contains(fc, "sendcmd") {
		t.Errorf("no keyframes should not contain sendcmd, got: %s", fc)
	}
	if !strings.Contains(fc, "eq=brightness=") {
		t.Errorf("should still have static eq filter, got: %s", fc)
	}
}

// TestGenerateSendcmdFilesWithSpeed 验证调速片段的 sendcmd 时间轴
func TestGenerateSendcmdFilesWithSpeed(t *testing.T) {
	tmpDir := t.TempDir()
	// 2x 调速：InSec=0, OutSec=4, speed=2 → dur0=2s
	// 关键帧 TimeSec 基准为输出时间（与前端一致），不乘 speed
	// 关键帧在 outTime=0 → brightness=0, outTime=2 → brightness=1.0
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 4, Speed: 2.0,
			Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
				{Property: "brightness", TimeSec: 2, Value: 1.0, Easing: "linear"},
			},
		},
	}
	if err := GenerateSendcmdFiles(clips, tmpDir, 10); err != nil {
		t.Fatalf("generate: %v", err)
	}
	data, _ := os.ReadFile(clips[0].CmdFile)
	content := string(data)
	// dur0 = 4/2 = 2s, fps=10 → 21 frames (0..20)
	// 最后一帧 outTime=2.0 → brightness=1.0
	if !strings.Contains(content, "eq brightness 1;") {
		t.Errorf("last frame brightness should be 1, got: %s", content)
	}
	// 首帧 outTime=0 → brightness=0
	if !strings.Contains(content, "eq brightness 0;") {
		t.Errorf("first frame brightness should be 0, got: %s", content)
	}
}

// TestGenerateSendcmdFilesContrastSaturation 验证 contrast/saturation 关键帧生成
func TestGenerateSendcmdFilesContrastSaturation(t *testing.T) {
	tmpDir := t.TempDir()
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 1, Speed: 1.0,
			Keyframes: []ExportKeyframe{
				{Property: "contrast", TimeSec: 0, Value: 1.0, Easing: "linear"},
				{Property: "contrast", TimeSec: 1, Value: 2.0, Easing: "linear"},
				{Property: "saturation", TimeSec: 0, Value: 1.0, Easing: "linear"},
				{Property: "saturation", TimeSec: 1, Value: 0.5, Easing: "linear"},
			},
		},
	}
	if err := GenerateSendcmdFiles(clips, tmpDir, 5); err != nil {
		t.Fatalf("generate: %v", err)
	}
	data, _ := os.ReadFile(clips[0].CmdFile)
	content := string(data)
	if !strings.Contains(content, "eq contrast") {
		t.Errorf("cmd file should contain contrast commands, got: %s", content)
	}
	if !strings.Contains(content, "eq saturation") {
		t.Errorf("cmd file should contain saturation commands, got: %s", content)
	}
	// 不应包含 brightness（无 brightness 关键帧）
	if strings.Contains(content, "eq brightness") {
		t.Errorf("cmd file should not contain brightness commands, got: %s", content)
	}
}

// TestGenerateSendcmdFileCleanup 验证生成的文件路径在预期目录
func TestGenerateSendcmdFilePath(t *testing.T) {
	tmpDir := t.TempDir()
	clips := []ExportClipV2{
		{
			InSec: 0, OutSec: 1, Speed: 1.0,
			Keyframes: []ExportKeyframe{{Property: "brightness", TimeSec: 0, Value: 0.1}},
		},
	}
	if err := GenerateSendcmdFiles(clips, tmpDir, 30); err != nil {
		t.Fatalf("generate: %v", err)
	}
	// 文件应在 tmpDir 下
	if !strings.HasPrefix(clips[0].CmdFile, tmpDir) {
		t.Fatalf("CmdFile should be under %s, got %s", tmpDir, clips[0].CmdFile)
	}
	if filepath.Base(clips[0].CmdFile) != "clip_0.cmd" {
		t.Fatalf("CmdFile basename should be clip_0.cmd, got %s", filepath.Base(clips[0].CmdFile))
	}
}

// TestGenerateSendcmdFilesTruncation v5.20 P2-TC-5 回归测试：
// 验证 totalFrames > maxSendcmdFrames(200000) 时被截断为 200000，防止超长视频 OOM。
// 构造：1 个 clip，brightness 关键帧覆盖 0~4000s，InSec=0, OutSec=4000, Speed=1.0, fps=60
// 未截断时 totalFrames = 4000*60 = 240000 > 200000 → 应截断为 200000
// 循环 frame=0..200000（共 200001 次迭代），每次迭代生成 1 行 brightness 命令
// 断言：cmd 文件中 "eq brightness" 出现次数 == 200001，且最后一行时间戳为 200000/60=3333.333...s
func TestGenerateSendcmdFilesTruncation(t *testing.T) {
	tmpDir := t.TempDir()
	clips := []ExportClipV2{
		{
			InSec: 0, OutSec: 4000, Speed: 1.0,
			Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: 0.0, Easing: "linear"},
				{Property: "brightness", TimeSec: 4000, Value: 1.0, Easing: "linear"},
			},
		},
	}
	if err := GenerateSendcmdFiles(clips, tmpDir, 60); err != nil {
		t.Fatalf("generate sendcmd files: %v", err)
	}
	if clips[0].CmdFile == "" {
		t.Fatal("clip 0 with keyframes should have CmdFile set")
	}
	data, err := os.ReadFile(clips[0].CmdFile)
	if err != nil {
		t.Fatalf("read cmd file: %v", err)
	}
	content := string(data)

	// 截断后期望帧数 = maxSendcmdFrames = 200000
	// 循环 frame=0..200000 共 200001 次迭代，每次生成 1 行 brightness 命令
	const expectedLines = 200001
	gotLines := strings.Count(content, "eq brightness")
	if gotLines != expectedLines {
		t.Errorf("truncated cmd file should have exactly %d 'eq brightness' lines, got %d (truncation failed?)",
			expectedLines, gotLines)
	}

	// 验证最后一行时间戳：frame=200000, outTime=200000/60=3333.333...
	// trimNum(3333.3333...) = "3333.3333333333335"（Go strconv.FormatFloat 'g' -1 64）
	// 用 strings.Contains 验证最后一行包含此时间戳
	expectedLastTime := trimNum(float64(200000) / float64(60))
	// 最后一行格式："3333.33... eq brightness <value>;\n"
	lastLine := strings.LastIndex(content, "eq brightness")
	if lastLine < 0 {
		t.Fatal("no 'eq brightness' line found")
	}
	// 取最后一行起始位置（往前找上一个 \n）
	lineStart := strings.LastIndexByte(content[:lastLine], '\n')
	if lineStart < 0 {
		lineStart = -1
	}
	lastLineStr := content[lineStart+1:]
	if !strings.HasPrefix(lastLineStr, expectedLastTime+" ") {
		t.Errorf("last line should start with timestamp %q, got: %q", expectedLastTime, lastLineStr)
	}

	// 反向验证：未截断时应有 240001 行，截断后必须 < 240001
	if gotLines >= 240001 {
		t.Errorf("truncation failed: got %d lines >= 240001 (untruncated count)", gotLines)
	}
}
