package media

import (
	"strings"
	"testing"
)

func TestProxyArgs(t *testing.T) {
	args := ProxyArgs("/in/a.mp4", "/out/p.mp4")
	joined := strings.Join(args, " ")
	for _, want := range []string{"-i /in/a.mp4", "h264_qsv", "scale=-2:720", "/out/p.mp4"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("proxy args missing %q: %s", want, joined)
		}
	}
}

func TestProxyVariantArgs(t *testing.T) {
	a := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 720, 30, false, "h264_qsv"), " ")
	if !strings.Contains(a, "scale=-2:720") || !strings.Contains(a, "h264_qsv") {
		t.Fatalf("720 args: %s", a)
	}
	if !strings.Contains(a, "-r 30") || !strings.Contains(a, "cfr") {
		t.Fatalf("must force CFR: %s", a)
	}
	if !strings.Contains(a, "-movflags +faststart") {
		t.Fatalf("720 代理缺少 faststart: %s", a)
	}
	b := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 480, 30, false, SoftwareEncoder), " ")
	if !strings.Contains(b, "scale=-2:480") || !strings.Contains(b, "800k") {
		t.Fatalf("480 args: %s", b)
	}
	if !strings.Contains(b, "-movflags +faststart") {
		t.Fatalf("480 代理缺少 faststart: %s", b)
	}
	c := strings.Join(ProxyVariantArgs("/in.mp4", "/o.mp4", 720, 30, true, SoftwareEncoder), " ")
	if !strings.Contains(c, "tonemap") || !strings.Contains(c, "zscale") {
		t.Fatalf("HDR tonemap missing: %s", c)
	}
	if !strings.Contains(c, "-movflags +faststart") {
		t.Fatalf("HDR 代理缺少 faststart: %s", c)
	}
}

func TestExportArgsConcatVideoOnly(t *testing.T) {
	clips := []ExportClip{
		{ProxyPath: "/p/0.mp4", InSec: 0, OutSec: 2},
		{ProxyPath: "/p/1.mp4", InSec: 1, OutSec: 3},
	}
	args := ExportArgs(clips, "/out/final.mp4")
	joined := strings.Join(args, " ")
	if strings.Count(joined, "-i ") != 2 {
		t.Fatalf("want 2 inputs: %s", joined)
	}
	if !strings.Contains(joined, "trim=start=0:end=2") || !strings.Contains(joined, "trim=start=1:end=3") {
		t.Fatalf("trim missing: %s", joined)
	}
	if !strings.Contains(joined, "concat=n=2:v=1:a=0") {
		t.Fatalf("concat missing: %s", joined)
	}
	if !strings.Contains(joined, "h264_qsv") || !strings.Contains(joined, "/out/final.mp4") {
		t.Fatalf("encoder/out missing: %s", joined)
	}
}

func TestStripArgs(t *testing.T) {
	a := strings.Join(StripArgs("/in.mp4", "/o/strip_%03d.jpg", 10, 10, 160, 1.0), " ")
	if !strings.Contains(a, "fps=1/1") || !strings.Contains(a, "tile=10x10") || !strings.Contains(a, "scale=160:-1") {
		t.Fatalf("strip args: %s", a)
	}
}

func TestFrameArgs(t *testing.T) {
	a := strings.Join(FrameArgs("/in.mp4", "/o.jpg", 3.5), " ")
	if !strings.Contains(a, "-ss 3.5") || !strings.Contains(a, "-frames:v 1") || !strings.Contains(a, "/o.jpg") {
		t.Fatalf("frame args: %s", a)
	}
}
