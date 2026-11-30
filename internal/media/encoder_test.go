package media

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAutoEncoderTestsEachHardwareCodec(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 POSIX 命令替身")
	}
	bin := filepath.Join(t.TempDir(), "ffmpeg")
	for _, tc := range []struct {
		works string
		want  Encoders
	}{
		{"h264_qsv", Encoders{Export: "h264_qsv", Export4K: SoftwareEncoder, Proxy: "h264_qsv"}},
		{"hevc_qsv", Encoders{Export: SoftwareEncoder, Export4K: "hevc_qsv", Proxy: SoftwareEncoder}},
		{"no-hardware", Encoders{Export: SoftwareEncoder, Export4K: SoftwareEncoder, Proxy: SoftwareEncoder}},
	} {
		t.Run(tc.works, func(t *testing.T) {
			script := "#!/bin/sh\ncase \" $* \" in *\" -frames:v 2 -c:v " + tc.works + " -f null - \"*) exit 0;; esac\nexit 1\n"
			if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			if got := SelectEncoders(t.Context(), bin, "auto"); got != tc.want {
				t.Fatalf("selected %+v, want %+v", got, tc.want)
			}
		})
	}
}
