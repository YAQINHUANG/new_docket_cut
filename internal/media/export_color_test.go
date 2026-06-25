package media

import (
	"strings"
	"testing"
)

func TestExportArgsV2ColorEq(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: false,
			Brightness: 0.2, Contrast: 1.5, Saturation: 1.2},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if !strings.Contains(fc, "eq=brightness=") {
		t.Errorf("should contain eq filter with brightness, got: %s", fc)
	}
	if !strings.Contains(fc, "contrast=") {
		t.Errorf("should contain contrast, got: %s", fc)
	}
	if !strings.Contains(fc, "saturation=") {
		t.Errorf("should contain saturation, got: %s", fc)
	}
}

func TestExportArgsV2ColorBalance(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: false,
			Temperature: 0.5, Tint: -0.3},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if !strings.Contains(fc, "colorbalance=") {
		t.Errorf("should contain colorbalance for temperature/tint, got: %s", fc)
	}
}

func TestExportArgsV2AudioFade(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 10, FitMode: "contain", HasAudio: true,
			FadeInSec: 1.0, FadeOutSec: 2.0},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if !strings.Contains(fc, "afade=t=in") {
		t.Errorf("should contain afade=t=in, got: %s", fc)
	}
	if !strings.Contains(fc, "afade=t=out") {
		t.Errorf("should contain afade=t=out, got: %s", fc)
	}
}

func TestExportArgsV2BlurBackground(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "blur", HasAudio: false},
	}
	opts := ExportOpts{OutW: 1080, OutH: 1920, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if !strings.Contains(fc, "boxblur") {
		t.Errorf("blur mode should use boxblur, got: %s", fc)
	}
	if strings.Contains(fc, "color=c=black") {
		t.Errorf("blur mode should not use color=black, got: %s", fc)
	}
}

func TestExportArgsV2NoColorNoEq(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: false,
			Contrast: 1.0, Saturation: 1.0},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if strings.Contains(fc, "eq=") {
		t.Errorf("default color values should not add eq filter, got: %s", fc)
	}
	if strings.Contains(fc, "colorbalance") {
		t.Errorf("default temp/tint should not add colorbalance, got: %s", fc)
	}
}
