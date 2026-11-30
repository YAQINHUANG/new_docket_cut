package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// TestProxyVariantFaststartRealFFmpeg 验证生产代理参数生成的真实 MP4 可在目标位置解码。
func TestProxyVariantFaststartRealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 FFmpeg")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Fatalf("未运行真实 FFmpeg 测试：缺少 %s: %v", bin, err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	if err := Run(ctx, "ffmpeg", []string{
		"-y", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=4",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=4",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source,
	}); err != nil {
		t.Fatalf("生成音视频源失败: %v", err)
	}

	for _, height := range []int{480, 720} {
		t.Run(strconv.Itoa(height), func(t *testing.T) {
			out := filepath.Join(dir, fmt.Sprintf("proxy_%d.mp4", height))
			args := ProxyVariantArgs(source, out, height, 30, false, SoftwareEncoder)
			// 测试环境没有 QSV；仅替换编码器，其他参数保持生产路径原样。
			foundCodec := false
			for i := 0; i+1 < len(args); i++ {
				if args[i] == "-c:v" && args[i+1] == "h264_qsv" {
					args[i+1] = "libx264"
					foundCodec = true
					break
				}
			}
			if !foundCodec {
				t.Fatalf("未找到预期的 QSV 视频编码参数: %v", args)
			}
			if err := Run(ctx, "ffmpeg", args); err != nil {
				t.Fatalf("生成 %dp 代理失败: %v", height, err)
			}
			moov, mdat, err := proxyAtomOffsets(out)
			if err != nil {
				t.Fatalf("解析 MP4 atom 失败: %v", err)
			}
			if moov >= mdat {
				t.Errorf("%dp 代理 moov 未在 mdat 前: moov=%d mdat=%d", height, moov, mdat)
			}

			probe, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", out).Output()
			if err != nil {
				t.Fatalf("ffprobe 失败: %v", err)
			}
			var info struct {
				Streams []struct {
					CodecType string `json:"codec_type"`
					CodecName string `json:"codec_name"`
					Width     int    `json:"width"`
					Height    int    `json:"height"`
					FrameRate string `json:"avg_frame_rate"`
				} `json:"streams"`
				Format struct {
					Duration string `json:"duration"`
				} `json:"format"`
			}
			if err := json.Unmarshal(probe, &info); err != nil {
				t.Fatalf("解析 ffprobe 结果失败: %v", err)
			}
			var videoCount, audioCount int
			for _, stream := range info.Streams {
				switch stream.CodecType {
				case "video":
					videoCount++
					if stream.CodecName != "h264" || stream.Height != height || stream.Width != height*4/3 || stream.FrameRate != "30/1" {
						t.Errorf("%dp 视频规格异常: %+v", height, stream)
					}
				case "audio":
					audioCount++
					if stream.CodecName != "aac" {
						t.Errorf("%dp 音频编码异常: %s", height, stream.CodecName)
					}
				}
			}
			if videoCount != 1 || audioCount != 1 {
				t.Errorf("%dp 流数量异常: video=%d audio=%d", height, videoCount, audioCount)
			}
			duration, err := strconv.ParseFloat(info.Format.Duration, 64)
			if err != nil || math.Abs(duration-4) > 0.25 {
				t.Errorf("%dp 时长异常: %q, err=%v", height, info.Format.Duration, err)
			}
			if output, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", out,
				"-map", "0:v:0", "-an", "-f", "null", "-").CombinedOutput(); err != nil {
				t.Errorf("%dp 完整视频解码失败: %v: %s", height, err, output)
			}

			frame, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-ss", "3.108", "-i", out,
				"-map", "0:v:0", "-frames:v", "1", "-vf", "scale=16:16", "-pix_fmt", "gray", "-f", "rawvideo", "-").Output()
			if err != nil || len(frame) != 16*16 {
				t.Errorf("%dp 定位 3.108 秒后未解码出一帧: bytes=%d err=%v", height, len(frame), err)
			}
			pcm, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", out,
				"-map", "0:a:0", "-ac", "1", "-f", "s16le", "-acodec", "pcm_s16le", "-").Output()
			if err != nil {
				t.Errorf("%dp 音频解码失败: %v", height, err)
			} else {
				var audible bool
				for i := 0; i+1 < len(pcm); i += 2 {
					v := int16(binary.LittleEndian.Uint16(pcm[i:]))
					if v > 100 || v < -100 {
						audible = true
						break
					}
				}
				if !audible {
					t.Errorf("%dp 解码音频为空或无有效振幅", height)
				}
			}
		})
	}
}

// proxyAtomOffsets 只读取顶层 box 头，按声明长度跳过数据，避免误认媒体载荷中的文本。
func proxyAtomOffsets(path string) (moov, mdat int64, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	stat, err := f.Stat()
	if err != nil {
		return 0, 0, err
	}
	moov, mdat = -1, -1
	for offset := int64(0); offset < stat.Size(); {
		var header [16]byte
		if stat.Size()-offset < 8 {
			return 0, 0, fmt.Errorf("不完整的 MP4 box 头: offset=%d", offset)
		}
		if _, err := f.ReadAt(header[:8], offset); err != nil {
			return 0, 0, err
		}
		size := int64(binary.BigEndian.Uint32(header[:4]))
		headerSize := int64(8)
		if size == 1 {
			if stat.Size()-offset < 16 {
				return 0, 0, fmt.Errorf("不完整的扩展 MP4 box 头: offset=%d", offset)
			}
			if _, err := f.ReadAt(header[8:], offset+8); err != nil {
				return 0, 0, err
			}
			extended := binary.BigEndian.Uint64(header[8:])
			if extended > math.MaxInt64 {
				return 0, 0, fmt.Errorf("MP4 box 长度超限: offset=%d", offset)
			}
			size = int64(extended)
			headerSize = 16
		} else if size == 0 {
			size = stat.Size() - offset
		}
		if size < headerSize || size > stat.Size()-offset {
			return 0, 0, fmt.Errorf("MP4 box 长度无效: offset=%d size=%d", offset, size)
		}
		switch string(header[4:8]) {
		case "moov":
			moov = offset
		case "mdat":
			mdat = offset
		}
		offset += size
	}
	if moov < 0 || mdat < 0 {
		return 0, 0, fmt.Errorf("缺少 moov 或 mdat: moov=%d mdat=%d", moov, mdat)
	}
	return moov, mdat, nil
}
