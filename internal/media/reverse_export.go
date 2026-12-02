package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const reversePCMBytesPerSample = 4 // s16le stereo

// ReverseExportTemporaryBytes estimates one uncompressed pass and the largest
// overlapping chunk. The final mux uses actual sizes once the chunks exist.
func ReverseExportTemporaryBytes(clips []ExportClipV2, opts ExportOpts) int64 {
	grid := exportFrameGrid(clips, opts.Fps)
	var total, overlap int64
	for i, clip := range clips {
		frames := grid[i].frames()
		if !clip.Reverse || clip.FreezeDurationSec > 0 || frames == 0 {
			continue
		}
		width, height := reverseClipDimensions(clip, opts)
		frameBytes := int64(width) * int64(height) * 3 / 2
		chunkFrames := reverseChunkFrames(opts.Fps, width, height)
		bytes := reverseForwardVideoBytes(frames, frameBytes, chunkFrames)
		chunkBytes := min(frames, int64(chunkFrames)) * frameBytes
		if clip.HasAudio && !clip.Muted {
			pcmBytes := grid[i].samples(opts.Fps) * reversePCMBytesPerSample
			bytes += pcmBytes
			chunkBytes = max(chunkBytes, pcmBytes)
		}
		total += bytes
		overlap = max(overlap, chunkBytes)
	}
	return total + overlap
}

func reverseForwardVideoBytes(frames, frameBytes int64, chunkFrames int) int64 {
	chunks := (frames + int64(chunkFrames) - 1) / int64(chunkFrames)
	// Raw I420 frames have a fixed size. Leave room for container headers, packet
	// headers and indexes in each of the independently muxed chunks.
	return frames*(frameBytes+64) + chunks*(64<<10)
}

func reverseClipDimensions(clip ExportClipV2, opts ExportOpts) (int, int) {
	if clip.SrcW <= 0 || clip.SrcH <= 0 {
		return clampDims(opts.OutW, opts.OutH, maxIntermediateDim)
	}
	return clampDims(clip.SrcW, clip.SrcH, maxIntermediateDim)
}

func reverseChunkFrames(fps, width, height int) int {
	return min(fps*2, max(1, (256<<20)/(width*height*4)))
}

// PrepareReverseExport reverses clips on the same video and audio grids as
// the final export. The temporary video is lossless at source resolution.
func PrepareReverseExport(ctx context.Context, ffmpeg, ffprobe string, clips []ExportClipV2, opts ExportOpts, workDir string, checkSpace func(int64) error) error {
	grid := exportFrameGrid(clips, opts.Fps)
	for i, clip := range clips {
		if !clip.Reverse || grid[i].frames() == 0 {
			continue
		}
		if clip.FreezeDurationSec > 0 {
			clips[i].Reverse = false
			continue
		}
		dir := filepath.Join(workDir, fmt.Sprintf("reverse-%d", i))
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		path, err := prepareReverseClip(ctx, ffmpeg, ffprobe, clip, grid[i], opts, dir, checkSpace)
		if err != nil {
			return err
		}
		clips[i].SrcPath = path
		clips[i].reversePrepared = true
	}
	return nil
}

func prepareReverseClip(ctx context.Context, ffmpeg, ffprobe string, clip ExportClipV2, span exportFrameSpan, opts ExportOpts, dir string, checkSpace func(int64) error) (string, error) {
	fps := opts.Fps
	frames, samples := span.frames(), span.samples(fps)
	hasAudio := clip.HasAudio && !clip.Muted
	width, height := reverseClipDimensions(clip, opts)
	// Limit buffered pixels as well as time. Only one chunk is decoded into
	// the reverse filter, and it always uses a fixed, known pixel format.
	chunkFrames := reverseChunkFrames(fps, width, height)
	chunkSeconds := float64(chunkFrames) / float64(fps)
	frameBytes := int64(width) * int64(height) * 3 / 2
	if checkSpace != nil {
		required := reverseForwardVideoBytes(frames, frameBytes, chunkFrames)
		if hasAudio {
			required += samples * reversePCMBytesPerSample
		}
		if err := checkSpace(required); err != nil {
			return "", err
		}
	}

	common := []string{"-nostdin", "-y", "-loglevel", "error", "-filter_complex_threads", "2", "-filter_threads", "2", "-threads", "2"}
	encode := []string{"-c:v", "libx264", "-qp", "0", "-preset", "ultrafast", "-threads:v", "2", "-bf", "0", "-pix_fmt", "yuv420p", "-r", strconv.Itoa(fps), "-fps_mode", "cfr"}
	var graph strings.Builder
	clip.writeVideoInput(&graph, 0, fps, frames, "forward")
	fmt.Fprintf(&graph, ",scale=%d:%d[v]", width, height)
	if hasAudio {
		graph.WriteString(";")
		clip.writeAudioInput(&graph, 0)
		fmt.Fprintf(&graph, ",aresample=%d:async=1,aformat=channel_layouts=stereo,apad=whole_len=%d,atrim=end_sample=%d,asetpts=N/SR/TB[a]",
			exportAudioRate, samples, samples)
	}
	args := append([]string{}, common...)
	if clip.preserveVideoState {
		args = append(args, "-reinit_filter:v", "0")
	}
	args = append(args, "-i", clip.SrcPath, "-filter_complex", graph.String(), "-map", "[v]")
	// Matroska carries the matrix and range for raw YUV, including BT.709 full
	// range. AVI's I420 stream discarded both before the reverse pass.
	args = append(args, "-c:v", "rawvideo", "-pix_fmt", "yuv420p", "-tag:v", "I420", "-threads:v", "1", "-r", strconv.Itoa(fps), "-fps_mode", "cfr",
		"-f", "segment", "-segment_format", "matroska", "-segment_format_options", "allow_raw_vfw=1", "-segment_time", trimNum(chunkSeconds),
		"-segment_time_delta", trimNum(0.5/float64(fps)), "-reset_timestamps", "1", filepath.Join(dir, "forward-%08d.mkv"))
	forwardPCM := filepath.Join(dir, "forward.pcm")
	if hasAudio {
		args = append(args, "-map", "[a]", "-c:a", "pcm_s16le", "-f", "s16le", forwardPCM)
	}
	if err := Run(ctx, ffmpeg, args); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var pieces []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "forward-") && strings.HasSuffix(entry.Name(), ".mkv") {
			pieces = append(pieces, filepath.Join(dir, entry.Name()))
		}
	}
	var concat strings.Builder
	var counted, muxBytes int64
	for i := len(pieces) - 1; i >= 0; i-- {
		part, err := Probe(ctx, ffprobe, pieces[i])
		if err != nil {
			return "", err
		}
		if part.FrameCount < 1 || part.FrameCount > int64(chunkFrames) {
			return "", fmt.Errorf("倒放分段帧数无效")
		}
		if checkSpace != nil {
			// The forward chunk stays until its reverse copy is complete. A
			// lossless H.264 chunk can exceed its uncompressed input on noisy video.
			if err := checkSpace(2*part.FrameCount*frameBytes + (1 << 20)); err != nil {
				return "", err
			}
		}
		name := fmt.Sprintf("reversed-%08d.mov", i)
		args = append(append([]string{}, common...), "-i", pieces[i], "-an",
			"-vf", fmt.Sprintf("reverse,settb=expr=1/%d,setpts=N", fps))
		args = append(args, encode...)
		piecePath := filepath.Join(dir, name)
		if err := Run(ctx, ffmpeg, append(args, piecePath)); err != nil {
			return "", err
		}
		piece, err := os.Stat(piecePath)
		if err != nil {
			return "", err
		}
		muxBytes += piece.Size()
		_ = os.Remove(pieces[i])
		fmt.Fprintf(&concat, "file %s\nduration %s\n", name, trimNum(float64(part.FrameCount)/float64(fps)))
		counted += part.FrameCount
	}
	if counted != frames {
		return "", fmt.Errorf("倒放分段总帧数不一致：得到 %d 帧，预期 %d 帧", counted, frames)
	}
	if hasAudio {
		muxBytes += samples * reversePCMBytesPerSample
	}
	// The chunks and PCM remain on disk while the MOV muxer writes its own copy.
	if checkSpace != nil {
		if err := checkSpace(muxBytes + (1 << 20)); err != nil {
			return "", err
		}
	}
	list := filepath.Join(dir, "video.txt")
	if err := os.WriteFile(list, []byte(concat.String()), 0600); err != nil {
		return "", err
	}
	args = []string{"-nostdin", "-y", "-loglevel", "error", "-f", "concat", "-i", list}
	if hasAudio {
		pcm := filepath.Join(dir, "reversed.pcm")
		if err := reverseStereoPCM(ctx, forwardPCM, pcm, samples); err != nil {
			return "", err
		}
		_ = os.Remove(forwardPCM)
		args = append(args, "-f", "s16le", "-ar", strconv.Itoa(exportAudioRate), "-ac", "2", "-i", pcm)
	}
	args = append(args, "-map", "0:v:0", "-c:v", "copy")
	if hasAudio {
		args = append(args, "-map", "1:a:0", "-c:a", "copy")
	}
	output := filepath.Join(dir, "prepared.mov")
	if err := Run(ctx, ffmpeg, append(args, output)); err != nil {
		return "", err
	}
	for i := range pieces {
		_ = os.Remove(filepath.Join(dir, fmt.Sprintf("reversed-%08d.mov", i)))
	}
	_ = os.Remove(filepath.Join(dir, "reversed.pcm"))
	return output, nil
}

func reverseStereoPCM(ctx context.Context, in, out string, samples int64) (err error) {
	const bytesPerSample = reversePCMBytesPerSample
	src, err := os.Open(in)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	size := samples * bytesPerSample
	if info.Size() != size {
		return fmt.Errorf("倒放分段音频长度不一致")
	}
	dst, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := dst.Close(); err == nil {
			err = closeErr
		}
	}()
	buffer := make([]byte, 64<<10)
	for end := size; end > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		chunk := buffer[:min(end, int64(len(buffer)))]
		end -= int64(len(chunk))
		if _, err := src.ReadAt(chunk, end); err != nil {
			return err
		}
		for left, right := 0, len(chunk)-bytesPerSample; left < right; left, right = left+bytesPerSample, right-bytesPerSample {
			for b := range bytesPerSample {
				chunk[left+b], chunk[right+b] = chunk[right+b], chunk[left+b]
			}
		}
		if _, err := dst.Write(chunk); err != nil {
			return err
		}
	}
	return nil
}
