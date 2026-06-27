package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// Meta 存储通过 ffprobe 探测到的视频文件元数据。
type Meta struct {
	Codec       string
	Width       int
	Height      int
	Fps         float64
	Rotation    int
	IsHDR       bool
	HasAudio    bool
	DurationSec float64
	Bitrate     int // 总码率(bps)，来自 ffprobe format.bit_rate
}

// Supported 检查视频编码是否受本系统支持。
func Supported(codec string) bool {
	switch strings.ToLower(codec) {
	case "h264", "hevc", "h265":
		return true
	}
	return false
}

// Probe 调用 ffprobe 探测视频文件并返回结构化元数据。
func Probe(ctx context.Context, ffprobe, in string) (Meta, error) {
	out, err := exec.CommandContext(ctx, ffprobe,
		"-v", "error", "-show_streams", "-show_format", "-of", "json", in).Output()
	if err != nil {
		return Meta{}, fmt.Errorf("ffprobe: %w", err)
	}
	return parseProbe(out)
}

// parseProbe 解析 ffprobe JSON 输出并提取视频元数据。
func parseProbe(b []byte) (Meta, error) {
	var p struct {
		Streams []struct {
			CodecType     string `json:"codec_type"`
			CodecName     string `json:"codec_name"`
			Width         int    `json:"width"`
			Height        int    `json:"height"`
			AvgFrameRate  string `json:"avg_frame_rate"`
			ColorTransfer string `json:"color_transfer"`
			SideData      []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(b, &p); err != nil {
		return Meta{}, err
	}
	var m Meta
	for _, s := range p.Streams {
		if s.CodecType == "audio" {
			m.HasAudio = true
		}
	}
	for _, s := range p.Streams {
		if s.CodecType != "video" {
			continue
		}
		m.Codec = s.CodecName
		m.Width, m.Height = s.Width, s.Height
		m.Fps = parseRate(s.AvgFrameRate)
		if s.ColorTransfer == "smpte2084" || s.ColorTransfer == "arib-std-b67" {
			m.IsHDR = true
		}
		// 遍历所有 side_data 条目，找 Rotation != 0 的首个：
		// 4K HDR+旋转场景可能存在多个 side_data，仅读首个会丢失旋转信息
		for _, sd := range s.SideData {
			if sd.Rotation != 0 {
				m.Rotation = normalizeRotation(sd.Rotation)
				break
			}
		}
		break
	}
	m.DurationSec, _ = strconv.ParseFloat(p.Format.Duration, 64)
	m.Bitrate, _ = strconv.Atoi(p.Format.BitRate)
	if m.Codec == "" {
		return Meta{}, fmt.Errorf("no video stream")
	}
	return m, nil
}

// parseRate 将 ffprobe 的 avg_frame_rate（如 "30000/1001"）解析为 float64。
func parseRate(r string) float64 {
	parts := strings.SplitN(r, "/", 2)
	if len(parts) != 2 {
		f, _ := strconv.ParseFloat(r, 64)
		return f
	}
	num, _ := strconv.ParseFloat(parts[0], 64)
	den, _ := strconv.ParseFloat(parts[1], 64)
	if den == 0 {
		return 0
	}
	return math.Round(num/den*1000) / 1000
}

// normalizeRotation 将 ffprobe 报告的旋转角度归一化为标准 0/90/180/270。
func normalizeRotation(r int) int {
	r = (r%360 + 360) % 360
	switch {
	case r < 45 || r >= 315:
		return 0
	case r < 135:
		return 90
	case r < 225:
		return 180
	default:
		return 270
	}
}
