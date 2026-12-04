package media

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// ExportKeyframe 是导出用的关键帧数据（与 store.Keyframe 对应，去除 DB 字段）(L-20)。
type ExportKeyframe struct {
	Property string // tx/ty/scale/rotation/brightness/contrast/saturation
	TimeSec  float64
	Value    float64
	Easing   string
}

// ExportClipV2 是成片导出的单个片段：从源按时间裁剪 + 应用变换。
type ExportClipV2 struct {
	SrcPath         string
	SrcW, SrcH      int
	Color           VideoColor
	LeadingFrameSec *float64
	InSec, OutSec   float64
	TX, TY          float64
	Scale           float64
	Rotation        float64
	FitMode         string
	FlipH, FlipV    bool
	HasAudio        bool
	Speed           float64
	Volume          float64
	Muted           bool
	// 色彩调色 (L-02)
	Brightness  float64
	Contrast    float64
	Saturation  float64
	Temperature float64
	Tint        float64
	// 音频淡入淡出 (L-10)
	FadeInSec  float64
	FadeOutSec float64
	// 倒放 (L-15)
	Reverse            bool
	reversePrepared    bool
	preserveVideoState bool
	colorChanges       []exportColorChange
	FreezeDurationSec  float64
	// 关键帧动画 (L-20)
	Keyframes []ExportKeyframe
	CmdFile   string // sendcmd 命令文件路径（有色彩关键帧时由 GenerateSendcmdFiles 设置）
}

func (clip ExportClipV2) DurationSec() float64 {
	if clip.FreezeDurationSec > 0 {
		return clip.FreezeDurationSec
	}
	return (clip.OutSec - clip.InSec) / clip.playbackSpeed()
}

func (clip ExportClipV2) playbackSpeed() float64 {
	if clip.FreezeDurationSec > 0 {
		return 1
	}
	return nz(clip.Speed, 1)
}

func (clip ExportClipV2) writeVideoTiming(fc *strings.Builder, fps float64, frames int64) {
	rate := trimNum(fps)
	if clip.FreezeDurationSec > 0 {
		// Repeat the selected image for the span allocated on the project grid.
		fmt.Fprintf(fc, ",trim=end_frame=1,loop=loop=%d:size=1:start=0", frames-1)
	} else {
		if speed := clip.playbackSpeed(); speed != 1 {
			fmt.Fprintf(fc, ",setpts=PTS/%s", trimNum(speed))
		}
		// Keep the moving frames, filling only a short EOF on the output grid.
		fmt.Fprintf(fc, ",fps=%s:round=up:eof_action=pass", rate)
		if frames > 0 {
			fmt.Fprintf(fc, ",tpad=stop_mode=clone:stop=%d,trim=end_frame=%d", frames, frames)
		}
	}
	fmt.Fprintf(fc, ",settb=expr=1/%s,setpts=N", rate)
}

func (clip ExportClipV2) writeVideoInput(fc *strings.Builder, input, fps int, frames int64, label string) {
	if clip.reversePrepared {
		fmt.Fprintf(fc, "[%d:v]settb=expr=1/%d,setpts=N", input, fps)
		return
	}
	if len(clip.colorChanges) > 0 && clip.FreezeDurationSec == 0 {
		clip.writeColorSpans(fc, input, float64(fps), frames, label)
		return
	}
	fmt.Fprintf(fc, "[%d:v]", input)
	clip.writeVisibleVideo(fc)
	clip.writeVideoTiming(fc, float64(fps), frames)
}

func (clip ExportClipV2) writeVisibleVideo(fc *strings.Builder) {
	if clip.LeadingFrameSec != nil {
		fmt.Fprintf(fc, "trim=start=%s:end=%s,settb=AVTB,setpts='max(PTS-%s/TB,0)'",
			trimNum(*clip.LeadingFrameSec), trimNum(clip.OutSec), trimNum(clip.InSec))
	} else {
		fmt.Fprintf(fc, "trim=start=%s:end=%s,setpts=PTS-STARTPTS", trimNum(clip.InSec), trimNum(clip.OutSec))
	}
	if filters := clip.Color.sdrFilters(); filters != "" {
		fc.WriteByte(',')
		fc.WriteString(filters)
	}
}

func (clip ExportClipV2) writeAudioInput(fc *strings.Builder, input int) {
	if clip.reversePrepared {
		fmt.Fprintf(fc, "[%d:a]asetpts=N/SR/TB", input)
		return
	}
	fmt.Fprintf(fc, "[%d:a]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS", input, trimNum(clip.InSec), trimNum(clip.OutSec))
	// atempo 仅支持 0.5–2.0，超出时串接。
	tempo := clip.playbackSpeed()
	for tempo > 2 {
		fc.WriteString(",atempo=2.0")
		tempo /= 2
	}
	for tempo < 0.5 {
		fc.WriteString(",atempo=0.5")
		tempo /= 0.5
	}
	if tempo != 1 {
		fmt.Fprintf(fc, ",atempo=%s", trimNum(tempo))
	}
}

// ExportOpts 是导出输出参数。
type ExportOpts struct {
	OutW, OutH int
	Fps        int
	Bitrate    string
	VCodec     string // h264_qsv | hevc_qsv | libx264 ...
	Out        string
	CmdDir     string // sendcmd 命令文件临时目录（有关键帧时使用）(L-20)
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
	// v4.4 P1-1: -nostats 抑制每秒统计行输出，避免 stderr strings.Builder 积累 3.6-15MB
	args := []string{"-y", "-hide_banner", "-nostats"}
	boundedThreads := slices.ContainsFunc(clips, func(clip ExportClipV2) bool { return clip.reversePrepared })
	const scaleColor = ":out_color_matrix=bt709:out_range=tv"
	if boundedThreads {
		args = append(args, "-filter_complex_threads", "2")
	}
	grid := exportFrameGrid(clips, o.Fps)
	inputColors := make(map[string]VideoColor)
	mixedColorInputs := make(map[string]bool)
	for i, clip := range clips {
		if grid[i].frames() == 0 {
			continue
		}
		if first, ok := inputColors[clip.SrcPath]; ok && first != clip.Color {
			mixedColorInputs[clip.SrcPath] = true
		}
		inputColors[clip.SrcPath] = clip.Color
	}
	for i, c := range clips {
		if grid[i].frames() > 0 {
			if boundedThreads {
				args = append(args, "-threads", "2")
			}
			if c.preserveVideoState || mixedColorInputs[c.SrcPath] {
				// Color changes in the ignored part of an input must not reset
				// the trim and concat filters for the retained clips.
				args = append(args, "-reinit_filter:v", "0")
			}
			args = append(args, "-i", c.SrcPath)
		}
	}
	// v4.3 BE-2: 预分配 filter_complex 字符串容量（每片段约 400-500 字符）
	var fc strings.Builder
	fc.Grow(len(clips) * 512)
	var videoLabels, audioLabels []string
	for i, c := range clips {
		frames := grid[i].frames()
		if frames == 0 {
			continue
		}
		samples := grid[i].samples(o.Fps)
		input := len(videoLabels)
		srcW, srcH := c.SrcW, c.SrcH
		if srcW <= 0 || srcH <= 0 {
			srcW, srcH = o.OutW, o.OutH
		}
		animation := keyframeGeometry(c.Keyframes)
		scale := nz(c.Scale, 1)
		if c.CmdFile != "" && animation.scale {
			scale = 1
		}
		base := fitScaleGo(srcW, srcH, o.OutW, o.OutH, c.FitMode) * scale
		sw, sh := clampDims(int(float64(srcW)*base), int(float64(srcH)*base), maxIntermediateDim)
		dur0 := c.DurationSec() // Fade timing is in local playback seconds.
		// 背景：blur 模式用源视频模糊版，否则用黑底
		if c.FitMode == "blur" {
			// 模糊背景沿用预览的等比覆盖，略放大后从中心裁切。
			// 背景层有意不应用 flip/eq/rotate，因模糊后视觉差异不可见 (P2-7)。
			c.writeVideoInput(&fc, input, o.Fps, frames, fmt.Sprintf("blur%d", i))
			// scale 移到 reverse 之前：reverse 滤镜会缓冲整段片段到内存，
			// 先 scale 到输出分辨率可避免 4K 源倒放时 OOM（4K 41s ≈ 15GB）
			bgW, bgH := int(math.Ceil(float64(o.OutW)*0.55))*2, int(math.Ceil(float64(o.OutH)*0.55))*2
			fmt.Fprintf(&fc, ",scale=%d:%d:force_original_aspect_ratio=increase:force_divisible_by=2%s,crop=%d:%d",
				bgW, bgH, scaleColor, o.OutW, o.OutH)
			// 倒放：模糊背景也需 reverse，与前景保持一致 (L-15 H-3 修复)
			if c.Reverse && !c.reversePrepared {
				fc.WriteString(",reverse")
			}
			fmt.Fprintf(&fc, ",boxblur=20:1[bg%d];", i)
		} else {
			fmt.Fprintf(&fc, "color=c=black:s=%dx%d:r=%d,trim=end_frame=%d[bg%d];", o.OutW, o.OutH, o.Fps, frames, i)
		}
		// 视频链：trim → setpts(归零) → setpts(调速) → fps → flip → scale → reverse → eq(色彩) → rotate
		c.writeVideoInput(&fc, input, o.Fps, frames, fmt.Sprintf("front%d", i))
		if c.FlipH {
			fc.WriteString(",hflip")
		}
		if c.FlipV {
			fc.WriteString(",vflip")
		}
		// scale 移到 reverse 之前：reverse 滤镜会缓冲整段片段到内存，
		// 先 scale 到输出分辨率可避免 4K 源倒放时 OOM（4K 41s ≈ 15GB）
		fmt.Fprintf(&fc, ",scale=%d:%d%s", sw, sh, scaleColor)
		// 倒放：reverse 滤镜需要整段片段载入内存 (L-15)
		if c.Reverse && !c.reversePrepared {
			fc.WriteString(",reverse")
		}
		// 色彩调色 eq 滤镜 (L-02)
		// contrast/saturation 的 DB 默认值为 1；从 DB 读出的 0 表示用户显式设为 0（合法值）
		brightness := c.Brightness
		contrast := c.Contrast
		saturation := c.Saturation
		if c.CmdFile != "" {
			fmt.Fprintf(&fc, ",sendcmd=f=%s", escapeFilterFilename(c.CmdFile))
		}
		if c.CmdFile != "" && hasColorKeyframes(c.Keyframes) {
			// 有关键帧动画：用 sendcmd 动态修改 eq 参数 (L-20)
			// eq 初始值用片段静态值，sendcmd 在运行时按帧覆盖
			fmt.Fprintf(&fc, ",%s=brightness=%s:contrast=%s:saturation=%s",
				dynamicEqTarget(i), trimNum(brightness), trimNum(contrast), trimNum(saturation))
		} else if brightness != 0 || contrast != 1.0 || saturation != 1.0 {
			fmt.Fprintf(&fc, ",eq=brightness=%s:contrast=%s:saturation=%s",
				trimNum(brightness), trimNum(contrast), trimNum(saturation))
		}
		// 色温/色调用 colorbalance 近似 (L-02)
		temp := nz(c.Temperature, 0)
		tint := nz(c.Tint, 0)
		if temp != 0 || tint != 0 {
			fmt.Fprintf(&fc, ",colorbalance=rs=%s:bs=%s:gs=%s",
				trimNum(temp*0.3), trimNum(-temp*0.3), trimNum(tint*0.3))
		}
		if c.CmdFile != "" && animation.rotation {
			const diagonal = "ceil(sqrt(iw*iw+ih*ih)/2)*2"
			fmt.Fprintf(&fc, ",format=yuva420p,%s=a=%s:ow=%s:oh=%s:c=none",
				dynamicGeometryTarget("rotate", i), trimNum(c.Rotation*math.Pi/180), diagonal, diagonal)
		} else {
			angle := math.Mod(c.Rotation, 360)
			if angle < 0 {
				angle += 360
			}
			switch angle {
			case 0:
			case 90:
				fc.WriteString(",transpose=1")
			case 180:
				fc.WriteString(",transpose=2,transpose=2")
			case 270:
				fc.WriteString(",transpose=2")
			default:
				// 预览按画布裁边，自由旋转的前景先保留扩展边界与透明边角。
				radians := trimNum(angle * math.Pi / 180)
				fmt.Fprintf(&fc, ",format=yuva420p,rotate=a=%s:ow=ceil(rotw(%s)/2)*2:oh=ceil(roth(%s)/2)*2:c=none",
					radians, radians, radians)
			}
		}
		if c.CmdFile != "" && animation.scale {
			fmt.Fprintf(&fc, ",%s=w=iw:h=-2:eval=frame,setsar=1", dynamicGeometryTarget("scale", i))
		}
		fmt.Fprintf(&fc, "[fg%d];", i)
		overlay := "overlay"
		if c.CmdFile != "" && animation.position {
			overlay = dynamicGeometryTarget("overlay", i)
		}
		fmt.Fprintf(&fc, "[bg%d][fg%d]%s=x=(W-w)/2+%s*W:y=(H-h)/2+%s*H:shortest=1[v%d];",
			i, i, overlay, trimNum(c.TX), trimNum(c.TY), i)
		// 音频链：有音频且未静音 → atrim → asetpts → atempo(调速) → volume(音量) → aresample
		// 无音频或静音 → anullsrc 静音占位（时长用调速后 dur0）
		if c.HasAudio && !c.Muted && c.FreezeDurationSec == 0 {
			c.writeAudioInput(&fc, input)
			// 倒放音频：areverse 需要整段音频载入内存 (L-15)
			if c.Reverse && !c.reversePrepared {
				fc.WriteString(",areverse")
			}
			vol := c.Volume
			if vol != 1.0 {
				fmt.Fprintf(&fc, ",volume=%s", trimNum(vol))
			}
			fmt.Fprintf(&fc, ",aresample=%d:async=1,aformat=channel_layouts=stereo", exportAudioRate)
			// 音频淡入淡出 (L-10)
			fadeIn := nz(c.FadeInSec, 0)
			fadeOut := nz(c.FadeOutSec, 0)
			if fadeIn > 0 {
				fmt.Fprintf(&fc, ",afade=t=in:st=0:d=%s", trimNum(fadeIn))
			}
			if fadeOut > 0 {
				fadeOutStart := dur0 - fadeOut
				if fadeOutStart < 0 {
					fadeOutStart = 0
				}
				fmt.Fprintf(&fc, ",afade=t=out:st=%s:d=%s", trimNum(fadeOutStart), trimNum(fadeOut))
			}
			fmt.Fprintf(&fc, ",apad=whole_len=%d", samples)
		} else {
			fmt.Fprintf(&fc, "anullsrc=channel_layout=stereo:sample_rate=%d", exportAudioRate)
		}
		fmt.Fprintf(&fc, ",atrim=end_sample=%d,asetpts=N/SR/TB[a%d];", samples, i)
		videoLabels = append(videoLabels, fmt.Sprintf("[v%d]", i))
		audioLabels = append(audioLabels, fmt.Sprintf("[a%d]", i))
	}
	// Join each grid independently so fractional audio timestamps cannot shift video cuts.
	fmt.Fprintf(&fc, "%sconcat=n=%d:v=1:a=0,settb=expr=1/%d,setpts=N,"+
		"setparams=range=limited:color_primaries=bt709:color_trc=bt709:colorspace=bt709[v];",
		strings.Join(videoLabels, ""), len(videoLabels), o.Fps)
	fmt.Fprintf(&fc, "%sconcat=n=%d:v=0:a=1,asetpts=N/SR/TB[a]",
		strings.Join(audioLabels, ""), len(audioLabels))
	if boundedThreads {
		args = append(args, "-threads:v", "2")
	}
	if o.VCodec == "hevc_qsv" || o.VCodec == "libx265" {
		args = append(args, "-tag:v", "hvc1")
	}
	args = append(args, "-color_range", "tv", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709")
	args = append(args,
		"-filter_complex", fc.String(),
		"-map", "[v]", "-map", "[a]",
		"-c:v", o.VCodec, "-b:v", o.Bitrate, "-r", strconv.Itoa(o.Fps),
		"-c:a", "aac", "-b:a", "192k",
		"-max_muxing_queue_size", "1024",
		// v4.3 BE-5: faststart 将 moov atom 移到文件开头，Web 播放无需全量下载即可开始
		"-movflags", "+faststart",
		o.Out,
	)
	return args
}

// dynamicEqTarget 返回关键帧链路共用的唯一 eq 实例名。
type geometryKeyframes struct {
	position, scale, rotation bool
}

func keyframeGeometry(kfs []ExportKeyframe) geometryKeyframes {
	var geometry geometryKeyframes
	for _, frame := range kfs {
		switch frame.Property {
		case "tx", "ty":
			geometry.position = true
		case "scale":
			geometry.scale = true
		case "rotation":
			geometry.rotation = true
		}
	}
	return geometry
}

func dynamicGeometryTarget(filter string, clipIndex int) string {
	return fmt.Sprintf("%s@%s_clip_%d", filter, filter, clipIndex)
}

func dynamicEqTarget(clipIndex int) string {
	return fmt.Sprintf("eq@eq_clip_%d", clipIndex)
}

// escapeFilterFilename 将文件路径编码为 FFmpeg filtergraph 中 sendcmd=f 的值。
// filter_complex 通过 argv 直接传给 FFmpeg，不经过 shell；这里使用 filtergraph
// 的单引号和反斜杠规则，避免路径被误解析为多个选项或滤镜。
func escapeFilterFilename(path string) string {
	normalized := filepath.ToSlash(path)
	if isWindowsPath(path) {
		normalized = strings.ReplaceAll(path, `\`, "/")
	}

	var b strings.Builder
	b.Grow(len(normalized) + len(normalized)/8 + 2)
	b.WriteByte('\'')
	for _, r := range normalized {
		switch r {
		case '\\':
			// 外层单引号保留反斜杠，内层选项解析还会消费一次。
			b.WriteString(`\\`)
		case ':':
			// sendcmd 的选项层使用冒号分隔 key/value。
			b.WriteString(`\:`)
		case '\'':
			// FFmpeg 的 av_get_token 不在单引号内部处理引号；关闭当前
			// 引号，用三层反斜杠让下一层得到字面引号，再重新开启引号。
			b.WriteByte('\'')
			b.WriteString(strings.Repeat(`\`, 3))
			b.WriteString("''")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// isWindowsPath 识别盘符和 UNC 路径，使 Windows 路径在 Linux 容器中做测试时
// 也能统一转换为 FFmpeg 可解析的斜杠形式。
func isWindowsPath(path string) bool {
	if len(path) >= 2 && path[1] == ':' {
		return (path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')
	}
	return strings.HasPrefix(path, `\\`)
}

// fitScaleGo 计算 contain/cover/blur 的基础缩放系数（blur 与 contain 相同：前景 contain 缩放，背景用模糊覆盖）。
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
	// contain 和 blur 都用 contain 缩放（blur 的背景另外处理）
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

// ---- 关键帧插值 (L-20) ----

// InterpolateKeyframes evaluates keys already ordered by time.
func InterpolateKeyframes(kfs []ExportKeyframe, t float64) (float64, bool) {
	return interpolateSortedKeyframes(kfs, t)
}

// interpolateSortedKeyframes 对已按 TimeSec 排序的关键帧切片进行插值。
// v4.2 4.1: 提取此函数使 GenerateSendcmdFiles 可预排序一次、每帧零分配插值。
// v4.4 R1: 线性扫描改 sort.Search 二分搜索，O(N)→O(log N)，导出热路径 F×K→F×log K。
func interpolateSortedKeyframes(kfs []ExportKeyframe, t float64) (float64, bool) {
	if len(kfs) == 0 {
		return 0, false
	}
	if len(kfs) == 1 {
		return kfs[0].Value, true
	}
	if t <= kfs[0].TimeSec {
		return kfs[0].Value, true
	}
	if t >= kfs[len(kfs)-1].TimeSec {
		return kfs[len(kfs)-1].Value, true
	}
	// 二分搜索第一个 TimeSec > t 的索引；区间为 [idx-1, idx)
	idx := sort.Search(len(kfs), func(i int) bool { return kfs[i].TimeSec > t })
	if idx == 0 {
		return kfs[0].Value, true
	}
	i := idx - 1
	denom := kfs[i+1].TimeSec - kfs[i].TimeSec
	if denom == 0 {
		return kfs[i].Value, true
	}
	progress := (t - kfs[i].TimeSec) / denom
	switch kfs[i].Easing {
	case "ease_in":
		progress = progress * progress
	case "ease_out":
		progress = 1 - (1-progress)*(1-progress)
	case "ease_in_out":
		if progress < 0.5 {
			progress = 2 * progress * progress
		} else {
			progress = 1 - math.Pow(-2*progress+2, 2)/2
		}
	}
	return kfs[i].Value + (kfs[i+1].Value-kfs[i].Value)*progress, true
}

// hasColorKeyframes 检查关键帧列表中是否包含 brightness/contrast/saturation 属性。
func hasColorKeyframes(kfs []ExportKeyframe) bool {
	for _, kf := range kfs {
		switch kf.Property {
		case "brightness", "contrast", "saturation":
			return true
		}
	}
	return false
}

// GenerateSendcmdFiles 为有色彩关键帧的片段生成 sendcmd 命令文件，设置 CmdFile 字段。
// 调用方在 ExportArgsV2 之前调用此函数，并传入临时目录 cmdDir 和输出 fps。
// 无关键帧或无有效时长的片段不受影响，命令目录仅在确实需要写入时创建。
func GenerateSendcmdFiles(clips []ExportClipV2, cmdDir string, fps int) error {
	if cmdDir == "" || fps <= 0 {
		return nil
	}
	grid := exportFrameGrid(clips, fps)
	cmdDirReady := false
	for i := range clips {
		c := &clips[i]
		geometry := keyframeGeometry(c.Keyframes)
		if !hasColorKeyframes(c.Keyframes) && !geometry.position && !geometry.scale && !geometry.rotation {
			continue
		}
		dur0 := c.DurationSec() // 调速后实际时长（sendcmd 时间轴）
		if grid[i].frames() == 0 {
			continue
		}
		if !cmdDirReady {
			if err := os.MkdirAll(cmdDir, 0o755); err != nil {
				return fmt.Errorf("create cmd dir: %w", err)
			}
			cmdDirReady = true
		}
		totalFrames := int(grid[i].frames())
		// v4.2 D1: 上限保护，防止超长视频（如 24h@60fps=5.18M 帧）导致 sb.Grow 分配 ~311MB OOM
		const maxSendcmdFrames = 200000 // ~55min@60fps，色彩关键帧精度足够
		if totalFrames > maxSendcmdFrames {
			totalFrames = maxSendcmdFrames
		}
		// v4.2 4.1: 预分区+预排序关键帧，避免每帧 filter+sort+分配（3 属性 × N 帧 = 3N 次分配）
		kfByProp := make(map[string][]ExportKeyframe)
		for _, kf := range c.Keyframes {
			kfByProp[kf.Property] = append(kfByProp[kf.Property], kf)
		}
		for prop := range kfByProp {
			// v4.4 P2-6: slices.SortFunc 替代 sort.Slice，泛型零反射
			slices.SortFunc(kfByProp[prop], func(a, b ExportKeyframe) int { return cmp.Compare(a.TimeSec, b.TimeSec) })
		}
		txKFs, tyKFs := kfByProp["tx"], kfByProp["ty"]
		scaleKFs, rotationKFs := kfByProp["scale"], kfByProp["rotation"]
		brightnessKFs := kfByProp["brightness"]
		contrastKFs := kfByProp["contrast"]
		saturationKFs := kfByProp["saturation"]
		var sb strings.Builder
		// v4.2 P2-MEM-3: 预分配估计容量，避免循环内扩容拷贝
		sb.Grow(totalFrames * 60)
		target := dynamicEqTarget(i)
		for frame := 0; frame <= totalFrames; frame++ {
			outTime := float64(frame) / float64(fps) // sendcmd 滤镜处的时间戳
			if outTime > dur0 {
				outTime = dur0
			}
			// 关键帧 TimeSec 基准为输出时间（与前端 PreviewPlayer 一致），无需乘 speed
			// 对每个色彩属性插值；无关键帧的属性跳过（保持静态值）
			stamp := trimNum(outTime)
			if v, ok := interpolateSortedKeyframes(txKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s x (W-w)/2+%s*W;\n", stamp, dynamicGeometryTarget("overlay", i), trimNum(v))
			}
			if v, ok := interpolateSortedKeyframes(tyKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s y (H-h)/2+%s*H;\n", stamp, dynamicGeometryTarget("overlay", i), trimNum(v))
			}
			if v, ok := interpolateSortedKeyframes(scaleKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s w max(2\\,floor(iw*min(%s\\,%d/max(iw\\,ih))/2)*2);\n",
					stamp, dynamicGeometryTarget("scale", i), trimNum(math.Max(0.1, math.Min(10, v))), maxIntermediateDim)
			}
			if v, ok := interpolateSortedKeyframes(rotationKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s angle %s;\n", stamp, dynamicGeometryTarget("rotate", i), trimNum(v*math.Pi/180))
			}
			if v, ok := interpolateSortedKeyframes(brightnessKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s brightness %s;\n", trimNum(outTime), target, trimNum(v))
			}
			if v, ok := interpolateSortedKeyframes(contrastKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s contrast %s;\n", trimNum(outTime), target, trimNum(v))
			}
			if v, ok := interpolateSortedKeyframes(saturationKFs, outTime); ok {
				fmt.Fprintf(&sb, "%s %s saturation %s;\n", trimNum(outTime), target, trimNum(v))
			}
		}
		fpath := filepath.Join(cmdDir, fmt.Sprintf("clip_%d.cmd", i))
		// v4.3 BE-3: 用 os.OpenFile + WriteString 替代 os.WriteFile([]byte(sb.String()))，
		// 避免 string→[]byte 的额外 12MB 内存拷贝；显式 0o644 保持原权限（对抗性复审：os.Create 用 0666，umask=000 时不安全）
		f, err := os.OpenFile(fpath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return fmt.Errorf("create sendcmd file for clip %d: %w", i, err)
		}
		if _, err := io.WriteString(f, sb.String()); err != nil {
			f.Close()
			return fmt.Errorf("write sendcmd file for clip %d: %w", i, err)
		}
		if err := f.Close(); err != nil {
			return fmt.Errorf("close sendcmd file for clip %d: %w", i, err)
		}
		clips[i].CmdFile = fpath
	}
	return nil
}
