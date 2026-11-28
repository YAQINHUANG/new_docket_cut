package api

import (
	"context"
	"errors"
	"math"
	"os"
	"videoeditor/internal/media"
)

// 成功退出、非空普通文件和可解码的视频元数据缺一不可。
func (s *server) validateImportProxy(ctx context.Context, path string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
		return errors.New("proxy output unavailable")
	}
	bin := s.d.FFprobe
	if bin == "" {
		bin = "ffprobe"
	}
	meta, err := media.Probe(ctx, bin, path)
	if err != nil {
		return errors.New("proxy output invalid")
	}
	if meta.Width <= 0 || meta.Height <= 0 || meta.DurationSec <= 0 || math.IsNaN(meta.DurationSec) || math.IsInf(meta.DurationSec, 0) {
		return errors.New("proxy output has invalid video metadata")
	}
	return ctx.Err()
}
