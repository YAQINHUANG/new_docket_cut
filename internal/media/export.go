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
	Speed         float64
	Volume        float64
	Muted         bool
}

// ExportOpts 是导出输出参数。
type ExportOpts struct {
	OutW, OutH int
	Fps        int
	Bitrate    string
	VCodec     string // h264_qsv | hevc_qsv | libx264 ...
	Out        string
}

// maxIntermediateDim 限制单段变换后中间帧的最大边长（8K 级）。
// 防止用户把 scale 调得过大（前端数值框无上限）在大源(4K)上产生超大中间帧撑爆内存。
const maxIntermediateDim = 7680

// clampDims 在保持长宽比前提下，把尺寸钳制到不超过 maxDim，并取 >=2 的偶数。
func clampDims(w, h, maxDim int) (int, int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if w > maxDim || h > maxDim {
		fw := float64(maxDim) / float64(w)
		fh := float64(maxDim) / float64(h)
		f := fw
		if fh < f {
			f = fh
		}
		w = int(float64(w) * f)
		h = int(float64(h) * f)
	}
	// yuv420p 要求偶数边
	if w%2 != 0 {
		w--
	}
	if h%2 != 0 {
		h--
	}
	if w < 2 {
		w = 2
	}
	if h < 2 {
		h = 2
	}
	return w, h
}

// DisplayDims 返回旋转后的显示宽高：90/270 交换宽高。
// ffmpeg 解码会按显示朝向自动旋转，故导出 scale 须用显示维度，否则竖屏帧会被拉伸成横屏。
func DisplayDims(w, h, rotation int) (int, int) {
	if rotation == 90 || rotation == 270 {
		return h, w
	}
	return w, h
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
		srcW, srcH := c.SrcW, c.SrcH
		if srcW <= 0 || srcH <= 0 {
			srcW, srcH = o.OutW, o.OutH
		}
		base := fitScaleGo(srcW, srcH, o.OutW, o.OutH, c.FitMode) * nz(c.Scale, 1)
		sw, sh := clampDims(int(float64(srcW)*base), int(float64(srcH)*base), maxIntermediateDim)
		speed := nz(c.Speed, 1.0)
		rawDur := c.OutSec - c.InSec
		dur0 := rawDur / speed // 调速后实际时长
		// 黑底必须限定时长(d=)，否则 color 是无限源 → overlay 永不 EOF → concat 无限缓冲撑爆内存
		fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d:d=%s[bg%d];", o.OutW, o.OutH, o.Fps, trimNum(dur0), i)
		// 视频链：trim → setpts(归零) → setpts(调速) → fps → flip → scale → rotate
		fmt.Fprintf(&fc, "[%d:v]trim=start=%s:end=%s,setpts=PTS-STARTPTS", i, trimNum(c.InSec), trimNum(c.OutSec))
		if speed != 1.0 {
			fmt.Fprintf(&fc, ",setpts=PTS/%s", trimNum(speed))
		}
		fmt.Fprintf(&fc, ",fps=%d", o.Fps)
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
		fmt.Fprintf(&fc, "[bg%d][fg%d]overlay=x=(W-w)/2+%s*W:y=(H-h)/2+%s*H:shortest=1[v%d];",
			i, i, trimNum(c.TX), trimNum(c.TY), i)
		// 音频链：有音频且未静音 → atrim → asetpts → atempo(调速) → volume(音量) → aresample
		// 无音频或静音 → anullsrc 静音占位（时长用调速后 dur0）
		if c.HasAudio && !c.Muted {
			fmt.Fprintf(&fc, "[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS", i, trimNum(c.InSec), trimNum(c.OutSec))
			if speed != 1.0 {
				// atempo 仅支持 0.5-2.0 范围，超出需链式拼接
				tempo := speed
				for tempo > 2.0 {
					fc.WriteString(",atempo=2.0")
					tempo /= 2.0
				}
				for tempo < 0.5 {
					fc.WriteString(",atempo=0.5")
					tempo /= 0.5
				}
				if tempo != 1.0 {
					fmt.Fprintf(&fc, ",atempo=%s", trimNum(tempo))
				}
			}
			vol := nz(c.Volume, 1.0)
			if vol != 1.0 {
				fmt.Fprintf(&fc, ",volume=%s", trimNum(vol))
			}
			fc.WriteString(",aresample=async=1")
			fmt.Fprintf(&fc, "[a%d];", i)
		} else {
			fmt.Fprintf(&fc, "anullsrc=channel_layout=stereo:sample_rate=48000,atrim=duration=%s[a%d];", trimNum(dur0), i)
		}
		avLabels = append(avLabels, fmt.Sprintf("[v%d][a%d]", i, i))
	}
	fmt.Fprintf(&fc, "%sconcat=n=%d:v=1:a=1[v][a]", strings.Join(avLabels, ""), len(clips))
	args = append(args,
		"-filter_complex", fc.String(),
		"-map", "[v]", "-map", "[a]",
		"-c:v", o.VCodec, "-b:v", o.Bitrate, "-r", strconv.Itoa(o.Fps),
		"-c:a", "aac", "-b:a", "192k",
		"-max_muxing_queue_size", "1024",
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
