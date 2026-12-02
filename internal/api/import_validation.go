package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"os/exec"
	"strconv"
)

// 成功退出、非空普通文件和可解码的视频元数据缺一不可。
func (s *server) validateImportProxy(ctx context.Context, path string) error {
	_, err := s.inspectImportProxy(ctx, path)
	return err
}

func (s *server) inspectImportProxy(ctx context.Context, path string) (float64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return 0, errors.New("proxy output unavailable")
	}
	bin := s.d.FFprobe
	if bin == "" {
		bin = "ffprobe"
	}
	var diagnostics bytes.Buffer
	cmd := exec.CommandContext(ctx, bin, "-v", "error", "-select_streams", "v:0", "-count_frames",
		"-show_entries", "stream=width,height,nb_frames,nb_read_frames,duration:format=duration", "-of", "json", path)
	cmd.Stderr = &diagnostics
	output, err := cmd.Output()
	if err != nil || diagnostics.Len() != 0 {
		return 0, errors.New("proxy output invalid")
	}
	var probe struct {
		Streams []struct {
			Width    int    `json:"width"`
			Height   int    `json:"height"`
			Declared string `json:"nb_frames"`
			Decoded  string `json:"nb_read_frames"`
			Duration string `json:"duration"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(output, &probe); err != nil || len(probe.Streams) != 1 {
		return 0, errors.New("proxy video stream unavailable")
	}
	video := probe.Streams[0]
	decoded, _ := strconv.ParseInt(video.Decoded, 10, 64)
	declared, _ := strconv.ParseInt(video.Declared, 10, 64)
	duration, _ := strconv.ParseFloat(probe.Format.Duration, 64)
	if video.Width <= 0 || video.Height <= 0 || decoded <= 0 || (declared > 0 && decoded != declared) ||
		duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0, errors.New("proxy output has invalid video metadata")
	}
	videoDuration, _ := strconv.ParseFloat(video.Duration, 64)
	if !(videoDuration > 0) || math.IsInf(videoDuration, 0) {
		videoDuration = 0
	}
	return videoDuration, ctx.Err()
}
