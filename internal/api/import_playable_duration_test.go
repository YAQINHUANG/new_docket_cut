package api

import (
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImportedTimelineUsesTheVideoDuration(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real video with a twenty minute audio stream")
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "short-picture.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "testsrc2=s=160x90:r=30:d=3.2",
		"-f", "lavfi", "-i", "anullsrc=channel_layout=mono:sample_rate=8000:d=1203",
		"-threads:v", "1", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", path)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	project, err := st.CreateProject("音轨长于画面")
	if err != nil {
		t.Fatal(err)
	}
	client := historyTestClient(t, srv)
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	s3Edit(t, client, base, http.MethodPost, "/sources/import", fmt.Sprintf(`{"path":%q}`, path), http.StatusAccepted)
	if !s.WaitImportsTimeout(40 * time.Second) {
		t.Fatal("import did not finish")
	}
	sources, err := st.ListSources(project.ID)
	if err != nil || len(sources) != 1 || sources[0].Status != "ready" {
		t.Fatalf("healthy source not imported: %+v (%v)", sources, err)
	}
	src := sources[0]
	if math.Abs(src.DurationSec-3.2) > 0.001 || src.FrameCount != 96 {
		t.Errorf("playable picture = %.3f s, %d frames; want 3.2 s, 96 frames", src.DurationSec, src.FrameCount)
	}
	if src.ProcessingDuration() < 1203 {
		t.Errorf("a later verified read must still allow for all 1203 seconds: %v", src.ProcessingDuration())
	}
	s3Edit(t, client, base, http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, src.ID), http.StatusCreated)
	clips, err := st.ListClips(project.ID)
	if err != nil || len(clips) != 1 || clips[0].OutFrame != 96 {
		t.Errorf("appended timeline must end at video frame 96: %+v (%v)", clips, err)
	}
}

func TestImportRejectsTruncatedRecordingBeforePublishing(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a truncated recording and actual FFmpeg")
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "interrupted.mkv")
	s3FFmpeg(t, "-f", "lavfi", "-i", "testsrc2=s=160x90:r=30:d=8",
		"-threads:v", "1", "-c:v", "libx264", "-preset", "ultrafast", "-g", "30", "-cluster_time_limit", "1000", path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, info.Size()/2); err != nil {
		t.Fatal(err)
	}
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	project, err := st.CreateProject("录制复制中断")
	if err != nil {
		t.Fatal(err)
	}
	client := historyTestClient(t, srv)
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	s3Edit(t, client, base, http.MethodPost, "/sources/import", fmt.Sprintf(`{"path":%q}`, path), http.StatusAccepted)
	if !s.WaitImportsTimeout(25 * time.Second) {
		t.Fatal("import did not finish")
	}
	sources, err := st.ListSources(project.ID)
	if err != nil || len(sources) != 1 || sources[0].Status != "failed" || sources[0].ProxyPath != "" {
		t.Fatalf("truncated recording must fail without published media: %+v (%v)", sources, err)
	}
}
