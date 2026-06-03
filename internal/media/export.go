package media

import (
	"fmt"
	"strconv"
	"strings"
)

// ExportClipV2 是成片导出的单个片段：从源按时间裁剪 + 应用变换。
type ExportClipV2 struct {
	SrcPath       string
	SrcW, SrcH    int
	InSec, OutSec float64
	TX, TY        float64
	Scale         float64
	Rotation      float64
	FitMode       string
	FlipH, FlipV  bool
	HasAudio      bool
}

// ExportOpts 是导出输出参数。
type ExportOpts struct {
	OutW, OutH int
	Fps        int
	Bitrate    string
	VCodec     string // h264_qsv | hevc_qsv | libx264 ...
	Out        string
}

// ExportArgsV2 构造 从源裁剪 + 变换(overlay 到 OutW×OutH 黑底) + 音频拼接 的导出参数。
//   - 视频：trim → setpts → fps → flip → scale(fit*scale) → rotate/transpose → overlay 居中+偏移
//   - 音频：有则 atrim，无则 anullsrc 静音占位，保证 concat 音画轨数一致
func ExportArgsV2(clips []ExportClipV2, o ExportOpts) []string {
	args := []string{"-y", "-hide_banner"}
	for _, c := range clips {
		args = append(args, "-i", c.SrcPath)
	}
	var fc strings.Builder
	var avLabels []string
	for i, c := range clips {
		base := fitScaleGo(c.SrcW, c.SrcH, o.OutW, o.OutH, c.FitMode) * nz(c.Scale, 1)
		sw := int(float64(c.SrcW) * base)
		sh := int(float64(c.SrcH) * base)
		dur0 := c.OutSec - c.InSec
		// 黑底必须限定时长(d=)，否则 color 是无限源 → overlay 永不 EOF → concat 无限缓冲撑爆内存
		fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d:d=%s[bg%d];", o.OutW, o.OutH, o.Fps, trimNum(dur0), i)
		fmt.Fprintf(&fc, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS,fps=%d", i, trimNum(c.InSec), trimNum(c.OutSec), o.Fps)
		if c.FlipH {
			fc.WriteString(",hflip")
		}
		if c.FlipV {
			fc.WriteString(",vflip")
		}
		fmt.Fprintf(&fc, ",scale=%d:%d", sw, sh)
		switch int(c.Rotation) % 360 {
		case 90:
			fc.WriteString(",transpose=1")
		case 180:
			fc.WriteString(",transpose=2,transpose=2")
		case 270:
			fc.WriteString(",transpose=2")
		default:
			if c.Rotation != 0 {
				fmt.Fprintf(&fc, ",rotate=%s", trimNum(c.Rotation*3.14159265/180))
			}
		}
		fmt.Fprintf(&fc, "[fg%d];", i)
		// shortest=1：以较短输入(已限时长的 bg/fg)为准结束，杜绝无限输出
		fmt.Fprintf(&fc, "[bg%d][fg%d]overlay=x=(W-w)/2+%s*W:y=(H-h)/2+%s*H:shortest=1[v%d];",
			i, i, trimNum(c.TX), trimNum(c.TY), i)
		dur := c.OutSec - c.InSec
		if c.HasAudio {
			fmt.Fprintf(&fc, "[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=async=1[a%d];", i, trimNum(c.InSec), trimNum(c.OutSec), i)
		} else {
			fmt.Fprintf(&fc, "anullsrc=channel_layout=stereo:sample_rate=48000,atrim=duration=%s[a%d];", trimNum(dur), i)
		}
		avLabels = append(avLabels, fmt.Sprintf("[v%d][a%d]", i, i))
	}
	fmt.Fprintf(&fc, "%sconcat=n=%d:v=1:a=1[v][a]", strings.Join(avLabels, ""), len(clips))
	args = append(args,
		"-filter_complex", fc.String(),
		"-map", "[v]", "-map", "[a]",
		"-c:v", o.VCodec, "-b:v", o.Bitrate, "-r", strconv.Itoa(o.Fps),
		"-c:a", "aac", "-b:a", "192k",
		o.Out,
	)
	return args
}

// fitScaleGo 计算 contain/cover 的基础缩放系数（与 timeline.FitScale 同义）。
func fitScaleGo(srcW, srcH, outW, outH int, mode string) float64 {
	if srcW <= 0 || srcH <= 0 {
		return 1
	}
	sx := float64(outW) / float64(srcW)
	sy := float64(outH) / float64(srcH)
	if mode == "cover" {
		if sx > sy {
			return sx
		}
		return sy
	}
	if sx < sy {
		return sx
	}
	return sy
}

func nz(v, d float64) float64 {
	if v == 0 {
		return d
	}
	return v
}
