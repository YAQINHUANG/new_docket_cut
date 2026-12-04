package media

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// 代理视频码率（按高度分档）
const (
	proxyBitrate720p = "1500k"
	proxyBitrate480p = "800k"
)

func ProxyVariantArgs(in, out string, height int, fps float64, hdr bool, codec string) []string {
	var color VideoColor
	if hdr {
		color.kind = colorHDR
	}
	return ColorProxyVariantArgs(in, out, height, fps, color, codec)
}

func ColorProxyVariantArgs(in, out string, height int, fps float64, color VideoColor, codec string) []string {
	var vf []string
	if filters := color.sdrFilters(); filters != "" {
		vf = append(vf, filters)
	}
	vf = append(vf, fmt.Sprintf("scale=-2:%d", height))
	args := []string{
		"-y", "-hide_banner", "-loglevel", "error", "-i", in,
		"-vf", strings.Join(vf, ","),
	}
	return append(args, proxyVariantOutputArgs(out, height, fps, codec)...)
}

// ProbedColorProxyVariantArgs uses the same per-sequence conversion as
// export. The last sequence ends at EOF without padding missing content.
func ProbedColorProxyVariantArgs(ctx context.Context, ffprobe, in, out string, height int, fps float64, meta Meta, codec string) ([]string, error) {
	length := meta.PlayableDuration()
	changes, err := findVideoColorChanges(ctx, ffprobe, in, meta, 0, length)
	if err != nil {
		return nil, err
	}
	args := []string{"-xerror"}
	var output []string
	if len(changes) == 0 {
		output = ColorProxyVariantArgs(in, out, height, fps, meta.SourceColor(), codec)
	} else {
		var graph strings.Builder
		clip := ExportClipV2{OutSec: length, Color: meta.SourceColor()}
		for _, change := range changes {
			if change.at > 0 && change.at < length {
				clip.colorChanges = append(clip.colorChanges, change)
			}
		}
		clip.writeColorSpans(&graph, 0, fps, 0, "proxy")
		fmt.Fprintf(&graph, ",scale=-2:%d,format=yuv420p,setparams=range=limited:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v]", height)
		output = []string{"-y", "-hide_banner", "-loglevel", "error", "-reinit_filter:v", "0", "-i", in,
			"-filter_complex", graph.String(), "-map", "[v]", "-map", "0:a:0?"}
		output = append(output, proxyVariantOutputArgs(out, height, fps, codec)...)
	}
	if length > 0 && meta.videoDurationSec > 0 {
		return append(append(args, output[:len(output)-1]...), "-t", trimNum(length), out), nil
	}
	return append(args, output...), nil
}

func proxyVariantOutputArgs(out string, height int, fps float64, codec string) []string {
	args := []string{
		"-r", trimNum(fps), "-vsync", "cfr",
		"-c:v", codec, "-g", strconv.Itoa(max(1, int(math.Round(fps)))),
	}
	if height <= 480 {
		// The weak-link proxy favours random access: no frame reordering
		// table and less interleaved preview audio to cross before a seek.
		args = append(args, "-b:v", proxyBitrate480p, "-bf", "0", "-c:a", "aac", "-b:a", "64k")
	} else {
		args = append(args, "-b:v", proxyBitrate720p, "-c:a", "aac", "-b:a", "128k")
	}
	return append(args, "-movflags", "+faststart", out)
}

func ProxyArgs(in, out string) []string {
	return ProxyVariantArgs(in, out, 720, 30, false, "h264_qsv")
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
		"-c:v", "h264_qsv", "-b:v", "8000k",
		out,
	)
	return args
}

func FrameArgs(in, out string, atSec float64) []string {
	// v4.4 P2-3: -an 跳过音频解码（单帧提取无需音频），-loglevel error 减少 CombinedOutput
	return []string{
		"-y", "-hide_banner", "-loglevel", "error", "-ss", trimNum(atSec), "-i", in,
		"-frames:v", "1", "-an", "-q:v", "3", out,
	}
}

func StripArgs(in, outPattern string, cols, rows, thumbW int, everySec float64) []string {
	// v4.3 BE-4: -loglevel error 减少 CombinedOutput 内存占用
	// v4.4 P2-3: -an 跳过音频解码（条带缩略图无需音频），放在 -i 之后为标准输出选项位置
	return []string{
		"-y", "-hide_banner", "-loglevel", "error", "-i", in,
		"-an",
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
