package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
)

// 波形提取默认参数
const (
	defaultWaveformBuckets = 200    // 默认降采样桶数
	waveformSampleRate     = "8000" // PCM 采样率（8kHz 足够表示语音波形，-vn 跳过视频解码减少开销）
)

// WaveformJSON 是波形数据的 JSON 输出格式。
type WaveformJSON struct {
	Data    []float32 `json:"data"`
	Buckets int       `json:"buckets"`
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
	cmd := exec.CommandContext(ctx, ffmpegBin,
		"-i", srcPath,
		"-vn",
		"-ac", "1",
		"-ar", "8000",
		"-f", "f32le",
		"-")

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
	var out []float32
	for i := 0; i < sampleCount; i += groupSize {
		end := i + groupSize
		if end > sampleCount {
			end = sampleCount
		}
		var peak float32
		for j := i; j < end; j++ {
			bits := binary.LittleEndian.Uint32(raw[j*4 : j*4+4])
			s := math.Float32frombits(bits)
			abs := float32(math.Abs(float64(s)))
			if abs > peak {
				peak = abs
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
