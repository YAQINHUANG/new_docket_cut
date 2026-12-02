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
	Codec             string
	Width             int
	Height            int
	Fps               float64
	Rotation          int
	IsHDR             bool
	Color             VideoColor
	colorTags         videoColorTags
	HasAudio          bool
	DurationSec       float64
	streamDurationSec float64
	startTimeSec      float64
	videoStartTimeSec float64
	Bitrate           int   // 总码率(bps)，来自 ffprobe format.bit_rate
	FrameCount        int64 // 容器帧数，缺失时按视频包计数
	FileSize          int64 // 源文件大小（字节，ffprobe 未提供时为 0）
}

// ProcessingDuration accounts for the full input read, including audio that
// continues after the last video frame.
func (m Meta) ProcessingDuration() float64 {
	if math.IsInf(m.DurationSec, 0) || math.IsNaN(m.DurationSec) {
		return m.streamDurationSec
	}
	return max(m.DurationSec, m.streamDurationSec)
}

// Supported 检查视频编码是否受本系统支持。
func Supported(codec string) bool {
	switch strings.ToLower(codec) {
	case "h264", "hevc", "h265":
		return true
	}
	return false
}

// Probe 优先读容器帧数。容器没有记录时只遍历视频包，无需逐帧解码。
func Probe(ctx context.Context, ffprobe, in string) (Meta, error) {
	m, err := ProbeMetadata(ctx, ffprobe, in)
	if err != nil || m.FrameCount > 0 {
		return m, err
	}
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-count_packets", "-show_entries", "stream=nb_read_packets", "-of", "json", in).Output()
	if err != nil {
		return Meta{}, fmt.Errorf("ffprobe packet count: %w", err)
	}
	var p struct {
		Streams []struct {
			Count string `json:"nb_read_packets"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &p); err != nil {
		return Meta{}, err
	}
	if len(p.Streams) > 0 {
		m.FrameCount = parseInt64(p.Streams[0].Count)
	}
	return m, nil
}

// ProbeMetadata 读取流和容器头。仅需尺寸、旋转或音轨时无需遍历全片。
func ProbeMetadata(ctx context.Context, ffprobe, in string) (Meta, error) {
	out, err := exec.CommandContext(ctx, ffprobe,
		"-v", "error", "-show_streams", "-show_format", "-of", "json", in).Output()
	if err != nil {
		return Meta{}, fmt.Errorf("ffprobe: %w", err)
	}
	return parseProbe(out)
}

// ProbeRenderMetadata verifies the decoded color tags for export. Browsing
// and the frame-count probe still use container and packet metadata alone.
func ProbeRenderMetadata(ctx context.Context, ffprobe, in string) (Meta, error) {
	return ProbeRenderMetadataAt(ctx, ffprobe, in, 0)
}

func ProbeRenderMetadataAt(ctx context.Context, ffprobe, in string, startSec float64) (Meta, error) {
	meta, err := ProbeMetadata(ctx, ffprobe, in)
	if err != nil {
		return meta, err
	}
	return probeRenderColor(ctx, ffprobe, in, meta, startSec)
}

func ProbeImportMetadata(ctx context.Context, ffprobe, in string) (Meta, error) {
	meta, err := Probe(ctx, ffprobe, in)
	if err != nil || !Supported(meta.Codec) {
		return meta, err
	}
	return probeRenderColor(ctx, ffprobe, in, meta, 0)
}

func probeRenderColor(ctx context.Context, ffprobe, in string, meta Meta, startSec float64) (Meta, error) {
	// Lossless trims can have many packets of hidden keyframe preroll. Sample
	// by visible timestamps and discard frames before the requested clip.
	start := max(meta.startTimeSec+startSec, meta.videoStartTimeSec)
	seek := ""
	if startSec > 0 {
		seek = strconv.FormatFloat(start, 'f', 6, 64)
	}
	interval := seek + "%" + strconv.FormatFloat(start+1, 'f', 6, 64)
	raw, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-threads", "2",
		"-select_streams", "v:0", "-read_intervals", interval, "-show_frames",
		"-show_entries", "frame=best_effort_timestamp_time,color_transfer,color_primaries,color_space", "-of", "json", in).Output()
	if err != nil {
		return Meta{}, fmt.Errorf("probe decoded color: %w", err)
	}
	var sample struct {
		Frames []struct {
			Timestamp string `json:"best_effort_timestamp_time"`
			videoColorTags
		}
	}
	if err := json.Unmarshal(raw, &sample); err != nil {
		return Meta{}, err
	}
	var tags videoColorTags
	var visible bool
	for _, frame := range sample.Frames {
		pts, err := strconv.ParseFloat(frame.Timestamp, 64)
		if (err != nil && startSec > 0) || (err == nil && pts < start-0.000001) {
			continue
		}
		visible = true
		tags = tags.withDefaults(frame.videoColorTags)
	}
	if !visible {
		return Meta{}, fmt.Errorf("probe decoded color: no visible video frames at the clip start")
	}
	meta.setSourceColor(tags.withDefaults(meta.colorTags))
	return meta, nil
}

func (m *Meta) setSourceColor(tags videoColorTags) {
	m.colorTags = tags
	m.Color = classifyVideoColor(tags.Transfer, tags.Primaries, tags.Matrix)
	m.IsHDR = m.Color.kind == colorHDR
}

// ProbeDuration 只读取容器时长，供短视频缩略图选择取帧位置。
func ProbeDuration(ctx context.Context, ffprobe, in string) (float64, error) {
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error",
		"-show_entries", "format=duration", "-of", "default=nw=1:nk=1", in).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe duration: %w", err)
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}

// parseProbe 解析 ffprobe JSON 输出并提取视频元数据。
func parseProbe(b []byte) (Meta, error) {
	var p struct {
		Streams []struct {
			CodecType    string `json:"codec_type"`
			CodecName    string `json:"codec_name"`
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			AvgFrameRate string `json:"avg_frame_rate"`
			NbFrames     string `json:"nb_frames"`
			NbReadFrames string `json:"nb_read_frames"`
			Duration     string `json:"duration"`
			StartTime    string `json:"start_time"`
			videoColorTags
			SideData []struct {
				Rotation int `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
		Format struct {
			Duration  string `json:"duration"`
			StartTime string `json:"start_time"`
			BitRate   string `json:"bit_rate"`
			Size      string `json:"size"`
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
		if s.CodecType == "audio" || s.CodecType == "video" {
			if seconds, _ := strconv.ParseFloat(s.Duration, 64); seconds > m.streamDurationSec && !math.IsInf(seconds, 0) {
				m.streamDurationSec = seconds
			}
		}
	}
	for _, s := range p.Streams {
		if s.CodecType != "video" {
			continue
		}
		m.Codec = s.CodecName
		m.Width, m.Height = s.Width, s.Height
		m.Fps = parseRate(s.AvgFrameRate)
		m.videoStartTimeSec, _ = strconv.ParseFloat(s.StartTime, 64)
		m.FrameCount = parseInt64(s.NbFrames)
		if m.FrameCount == 0 {
			m.FrameCount = parseInt64(s.NbReadFrames)
		}
		m.setSourceColor(s.videoColorTags)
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
	m.startTimeSec, _ = strconv.ParseFloat(p.Format.StartTime, 64)
	m.Bitrate, _ = strconv.Atoi(p.Format.BitRate)
	m.FileSize = parseInt64(p.Format.Size)
	if m.Codec == "" {
		return Meta{}, fmt.Errorf("no video stream")
	}
	return m, nil
}

func parseInt64(v string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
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
