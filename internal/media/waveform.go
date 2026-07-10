package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
)

// 波形提取默认参数
const (
	defaultWaveformBuckets = 200    // 默认降采样桶数
	waveformSampleRate     = "8000" // PCM 采样率（8kHz 足够表示语音波形，-vn 跳过视频解码减少开销）
	// waveformMaxDuration 限制 ffmpeg 提取的最大时长（秒）(P2-8)。
	// cmd.Output() 全量读入内存，1 小时 8kHz f32le PCM ≈ 115MB；
	// 超出部分忽略，长视频波形显示已足够（仅用于时间线可视化，非精确分析）。
	waveformMaxDuration = 3600
)

// WaveformJSON 是波形数据的 JSON 输出格式。
type WaveformJSON struct {
	Data    []float32 `json:"data"`
	Buckets int       `json:"buckets"`
}

// buildWaveformArgs 构造 ffmpeg 波形提取命令的参数列表 (P2-8)。
// 提取为独立函数便于测试验证 -t 限制参数。
func buildWaveformArgs(srcPath string) []string {
	return []string{
		"-i", srcPath,
		"-vn",
		"-ac", "1",
		"-ar", "8000",
		"-t", strconv.Itoa(waveformMaxDuration),
		"-f", "f32le",
		"-",
	}
}

// ExtractWaveform 从源视频提取音频波形数据。
// 方案：用 FFmpeg 输出单声道 8kHz f32le PCM 到 stdout，Go 端读取并降采样。
// buckets 指定降采样后的桶数（默认 200），每桶取该区间内 |sample| 的最大值。
// 如果源无音频轨（FFmpeg 报错），输出空数组 {"data":[],"buckets":0}。
func ExtractWaveform(ctx context.Context, ffmpegBin, srcPath, outPath string, buckets int) error {
	if buckets <= 0 {
		buckets = defaultWaveformBuckets
	}

	// ffmpeg 输出单声道 8kHz f32le PCM 到 stdout（-vn 跳过视频解码减少开销）
	// -t 限制最大时长，避免长视频 PCM 输出过大导致 cmd.Output() 内存溢出 (P2-8)
	cmd := exec.CommandContext(ctx, ffmpegBin, buildWaveformArgs(srcPath)...)

	raw, err := cmd.Output()
	if err != nil {
		// FFmpeg 报错（通常源无音频轨），输出空数组
		return writeWaveformFile(outPath, WaveformJSON{Data: []float32{}, Buckets: 0})
	}

	// 每 4 bytes 为一个 float32 sample
	sampleCount := len(raw) / 4
	if sampleCount == 0 {
		return writeWaveformFile(outPath, WaveformJSON{Data: []float32{}, Buckets: 0})
	}

	data := downsampleWaveform(raw, sampleCount, buckets)
	return writeWaveformFile(outPath, WaveformJSON{Data: data, Buckets: len(data)})
}

// downsampleWaveform 将 PCM float32 数据降采样为 buckets 个峰值。
// 按 sampleCount/buckets 分组，每组取 max(abs(sample))。
func downsampleWaveform(raw []byte, sampleCount, buckets int) []float32 {
	groupSize := sampleCount / buckets
	if groupSize < 1 {
		groupSize = 1
	}
	// v4.3 BE-1: 预分配容量，消除 append grow 时的多次内存分配+复制
	out := make([]float32, 0, (sampleCount+groupSize-1)/groupSize)
	for i := 0; i < sampleCount; i += groupSize {
		end := i + groupSize
		if end > sampleCount {
			end = sampleCount
		}
		var peak float32
		for j := i; j < end; j++ {
			bits := binary.LittleEndian.Uint32(raw[j*4 : j*4+4])
			// v4.4 P2-1: 清除符号位取绝对值，避免 float32→float64→math.Abs→float32 冗余转换
			s := math.Float32frombits(bits & 0x7FFFFFFF)
			if s > peak {
				peak = s
			}
		}
		out = append(out, peak)
	}
	return out
}

// writeWaveformFile 将波形 JSON 写入文件。
func writeWaveformFile(outPath string, wj WaveformJSON) error {
	b, err := json.Marshal(wj)
	if err != nil {
		return fmt.Errorf("marshal waveform: %w", err)
	}
	return os.WriteFile(outPath, b, 0o644)
}
