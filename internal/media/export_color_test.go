package media

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrepareExportColorsOnlyReadsRetainedIntervals(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX ffprobe substitute")
	}
	probe := filepath.Join(t.TempDir(), "ffprobe")
	script := `#!/bin/sh
case " $* " in
  *" -show_streams "*)
    printf '%s' '{"streams":[{"codec_type":"video","codec_name":"h264"}],"format":{"duration":"2000"}}' ;;
  *" 1200%1205 "*|*" 1900%1903 "*)
    printf '%s' '{"frames":[]}' ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(probe, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	clips := []ExportClipV2{
		{SrcPath: "source.mp4", InSec: 1900, OutSec: 1902},
		{SrcPath: "source.mp4", InSec: 1200, OutSec: 1203},
		{SrcPath: "source.mp4", InSec: 1202, OutSec: 1204},
	}
	if err := PrepareExportColors(t.Context(), probe, clips); err != nil {
		t.Fatalf("color probing must seek over unretained parts: %v", err)
	}
	for _, clip := range clips {
		if !clip.preserveVideoState {
			t.Error("unretained frames must not reset the timeline")
		}
	}
}
