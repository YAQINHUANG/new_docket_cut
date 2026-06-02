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
