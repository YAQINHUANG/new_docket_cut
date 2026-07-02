package media

import "testing"

// TestWaveformDurationLimit 验证波形提取命令含 -t 3600 时长限制 (P2-8)。
// 修复前：cmd.Output() 全量读入内存，长视频（1小时≈690MB）可能内存溢出。
// 修复后：ffmpeg 命令加 -t 3600 限制 1 小时，超出部分忽略。
func TestWaveformDurationLimit(t *testing.T) {
	if waveformMaxDuration != 3600 {
		t.Fatalf("waveformMaxDuration want 3600, got %d", waveformMaxDuration)
	}

	args := buildWaveformArgs("/fake/src.mp4")

	// 验证参数列表包含 -t 和 "3600"
	foundT := false
	for i, a := range args {
		if a == "-t" && i+1 < len(args) {
			if args[i+1] != "3600" {
				t.Fatalf("-t value want 3600, got %q", args[i+1])
			}
			foundT = true
			break
		}
	}
	if !foundT {
		t.Fatalf("buildWaveformArgs missing -t 3600, args=%v", args)
	}

	// 验证关键参数存在
	wantArgs := map[string]bool{
		"-vn": false, "-ac": false, "-ar": false, "-f": false,
	}
	for _, a := range args {
		if _, ok := wantArgs[a]; ok {
			wantArgs[a] = true
		}
	}
	for a, found := range wantArgs {
		if !found {
			t.Errorf("buildWaveformArgs missing %q, args=%v", a, args)
		}
	}

	// 验证源路径和输出路径
	if args[0] != "-i" || args[1] != "/fake/src.mp4" {
		t.Errorf("input args want [-i /fake/src.mp4], got %v", args[:2])
	}
	if args[len(args)-1] != "-" {
		t.Errorf("output want -, got %q", args[len(args)-1])
	}
}
