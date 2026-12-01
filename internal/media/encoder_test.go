package media

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAutoDefaultsToH264AtEveryResolution(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 POSIX 命令替身")
	}
	bin := filepath.Join(t.TempDir(), "ffmpeg")
	for _, tc := range []struct {
		works string
		want  Encoders
	}{
		{"h264_qsv", Encoders{Export: "h264_qsv", Export4K: "h264_qsv", Proxy: "h264_qsv"}},
		{"hevc_qsv", Encoders{Export: SoftwareEncoder, Export4K: SoftwareEncoder, Proxy: SoftwareEncoder}},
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

func TestExplicitEncoderIsPreservedFor4K(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 POSIX 命令替身")
	}
	bin := filepath.Join(t.TempDir(), "ffmpeg")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, codec := range []string{"h264_qsv", "libx264", "hevc_qsv", "libx265"} {
		if got := SelectEncoders(t.Context(), bin, codec); got != (Encoders{Export: codec, Export4K: codec, Proxy: codec}) {
			t.Errorf("explicit %s selected %+v", codec, got)
		}
	}
}
