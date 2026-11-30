package media

import (
	"context"
	"os/exec"
	"time"
)

const SoftwareEncoder = "libx264"

type Encoders struct {
	Export   string
	Export4K string
	Proxy    string
}

// SelectEncoders 实际编码两帧，确认驱动、设备权限和编码器均可用。
func SelectEncoders(ctx context.Context, ffmpeg, configured string) Encoders {
	if configured != "" && configured != "auto" {
		selected := Encoders{Export: configured, Export4K: configured, Proxy: configured}
		if configured == "h264_qsv" && testEncoder(ctx, ffmpeg, "hevc_qsv") {
			selected.Export4K = "hevc_qsv"
		}
		return selected
	}
	selected := Encoders{Export: SoftwareEncoder, Export4K: SoftwareEncoder, Proxy: SoftwareEncoder}
	if testEncoder(ctx, ffmpeg, "h264_qsv") {
		selected.Export = "h264_qsv"
		selected.Proxy = "h264_qsv"
	}
	if testEncoder(ctx, ffmpeg, "hevc_qsv") {
		selected.Export4K = "hevc_qsv"
	}
	return selected
}

func testEncoder(ctx context.Context, ffmpeg, codec string) bool {
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, ffmpeg, "-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "color=size=256x256:rate=30", "-frames:v", "2",
		"-c:v", codec, "-f", "null", "-").Run() == nil
}
