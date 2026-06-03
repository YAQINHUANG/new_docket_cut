package media

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// VideoCodec 是导出/代理使用的视频编码器，默认 Intel QSV 硬编；
// 无 QSV 设备的环境（如本地 Docker）可经配置改为 libx264 软件编码。
var VideoCodec = "h264_qsv"

func ProxyVariantArgs(in, out string, height int, fps float64, hdr bool) []string {
	var vf []string
	if hdr {
		vf = append(vf, "zscale=transfer=linear:npl=100", "tonemap=tonemap=hable:desat=0",
			"zscale=primaries=bt709:transfer=bt709:matrix=bt709", "format=yuv420p")
	}
	vf = append(vf, fmt.Sprintf("scale=-2:%d", height))
	br := "1500k"
	if height <= 480 {
		br = "800k"
	}
	return []string{
		"-y", "-hide_banner", "-i", in,
		"-vf", strings.Join(vf, ","),
		"-r", trimNum(fps), "-vsync", "cfr",
		"-c:v", VideoCodec, "-b:v", br,
		"-c:a", "aac", "-b:a", "128k",
		out,
	}
}

func ProxyArgs(in, out string) []string {
	return ProxyVariantArgs(in, out, 720, 30, false)
}

type ExportClip struct {
	ProxyPath string
	InSec     float64
	OutSec    float64
}

func ExportArgs(clips []ExportClip, out string) []string {
	args := []string{"-y", "-hide_banner"}
	for _, c := range clips {
		args = append(args, "-i", c.ProxyPath)
	}
	var filter strings.Builder
	var labels []string
	for i, c := range clips {
		fmt.Fprintf(&filter, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS[v%d];",
			i, trimNum(c.InSec), trimNum(c.OutSec), i)
		labels = append(labels, fmt.Sprintf("[v%d]", i))
	}
	fmt.Fprintf(&filter, "%sconcat=n=%d:v=1:a=0[v]", strings.Join(labels, ""), len(clips))
	args = append(args,
		"-filter_complex", filter.String(),
		"-map", "[v]",
		"-c:v", VideoCodec, "-b:v", "8000k",
		out,
	)
	return args
}

func FrameArgs(in, out string, atSec float64) []string {
	return []string{
		"-y", "-hide_banner", "-ss", trimNum(atSec), "-i", in,
		"-frames:v", "1", "-q:v", "3", out,
	}
}

func StripArgs(in, outPattern string, cols, rows, thumbW int, everySec float64) []string {
	return []string{
		"-y", "-hide_banner", "-i", in,
		"-vf", fmt.Sprintf("fps=1/%s,scale=%d:-1,tile=%dx%d", trimNum(everySec), thumbW, cols, rows),
		"-q:v", "4",
		"-start_number", "0", // 从 strip_000.jpg 开始，与前端 sheet 索引(0基)对齐
		outPattern,
	}
}

func trimNum(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func Run(ctx context.Context, bin string, args []string) error {
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg failed: %v\n%s", err, string(out))
	}
	return nil
}

func ProbeDurationSec(ctx context.Context, ffprobe, in string) (float64, error) {
	args := []string{"-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=duration", "-of", "json", in}
	out, err := exec.CommandContext(ctx, ffprobe, args...).Output()
	if err != nil {
		return 0, fmt.Errorf("ffprobe: %w", err)
	}
	var parsed struct {
		Streams []struct {
			Duration string `json:"duration"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Streams) == 0 {
		return 0, fmt.Errorf("ffprobe parse: %v", err)
	}
	return strconv.ParseFloat(parsed.Streams[0].Duration, 64)
}
