package media

import (
	"context"
	"fmt"
	"math"
	"os/exec"
	"strconv"
	"strings"
)

// VideoCodec 是导出/代理使用的视频编码器，默认 Intel QSV 硬编；
// 无 QSV 设备的环境（如本地 Docker）可经配置改为 libx264 软件编码。
var VideoCodec = "h264_qsv"

// 代理视频码率（按高度分档）
const (
	proxyBitrate720p = "1500k"
	proxyBitrate480p = "800k"
)

func ProxyVariantArgs(in, out string, height int, fps float64, hdr bool) []string {
	var vf []string
	if hdr {
		vf = append(vf, "zscale=transfer=linear:npl=100", "tonemap=tonemap=hable:desat=0",
			"zscale=primaries=bt709:transfer=bt709:matrix=bt709", "format=yuv420p")
	}
	vf = append(vf, fmt.Sprintf("scale=-2:%d", height))
	br := proxyBitrate720p
	if height <= 480 {
		br = proxyBitrate480p
	}
	// v4.3 BE-4: -loglevel error 减少 CombinedOutput 内存占用（代理生成 stderr 可达数 MB）
	return []string{
		"-y", "-hide_banner", "-loglevel", "error", "-i", in,
		"-vf", strings.Join(vf, ","),
		"-r", trimNum(fps), "-vsync", "cfr",
		// Short random-access intervals make seeks and bounded reverse reads
		// decode at most about a second before the requested frame.
		"-c:v", VideoCodec, "-b:v", br, "-g", strconv.Itoa(max(1, int(math.Round(fps)))),
		"-c:a", "aac", "-b:a", "128k",
		// 将 MP4 索引前置，避免浏览器首帧定位时额外读取文件尾部。
		"-movflags", "+faststart",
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
