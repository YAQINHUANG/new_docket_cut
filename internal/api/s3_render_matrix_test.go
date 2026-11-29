package api

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

func TestS3OutputPresetAndRetryOptions(t *testing.T) {
	root := t.TempDir()
	st, err := store.OpenWithProjectFPS(filepath.Join(root, "test.db"), 60)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hash, err := bcrypt.GenerateFromPassword([]byte("history-test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	encoderArgs := make(chan []string, 1)
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30, SessionLocker: session.New(), DataDir: root,
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{Codec: "h264", Width: 320, Height: 180, Fps: 30, DurationSec: 1}, nil
		},
		RunExportFn: func(_ context.Context, _, _ int64, args []string, _ float64, _ chan struct{}) error {
			encoderArgs <- args
			return nil
		},
	})
	defer func() {
		server.BeginShutdown()
		if !server.WaitBackgroundTimeout(5 * time.Second) {
			t.Error("模拟编码任务未在时限内结束")
		}
	}()
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := historyTestClient(t, httpServer)
	base, _, _ := seededHistoryProject(t, httpServer, st, client, 1)
	for _, tc := range []struct {
		name, query, request, resolution, bitrate string
		shortSide, width                          int
	}{
		{"defaults", "", `{}`, "", "8000k", 1080, 1920},
		{"480p", "", `{"resolution":"480p","bitrate":"1000000"}`, "480p", "1000000", 480, 854},
		{"720p", "", `{"resolution":"720p","bitrate":"1000k"}`, "720p", "1000k", 720, 1280},
		{"1080p", "", `{"resolution":"1080p"}`, "1080p", "8000k", 1080, 1920},
		{"2k", "", `{"resolution":"2k","bitrate":"50000K"}`, "2k", "50000K", 1440, 2560},
		{"4k", "", `{"resolution":"4k","fps":60}`, "4k", "35000k", 2160, 3840},
		{"custom", "", `{"resolution":"custom","short_side":702,"bitrate":"50M"}`, "custom", "50M", 702, 1248},
		{"downscale-retry", "?downscale=1080", `{"resolution":"4k","bitrate":"20M"}`, "1080p", "20M", 1080, 1920},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status, body := historyRequest(t, client, http.MethodPost, base+"/export"+tc.query, tc.request)
			var started struct {
				ID int64 `json:"export_id"`
			}
			if status != http.StatusAccepted || json.Unmarshal(body, &started) != nil || started.ID == 0 {
				t.Fatalf("启动导出: %d %s", status, body)
			}
			if !server.WaitBackgroundTimeout(5 * time.Second) {
				t.Fatal("模拟编码未完成")
			}
			record, err := st.GetExport(started.ID)
			if err != nil || record == nil || record.Status != "done" {
				t.Fatalf("导出记录: %+v, %v", record, err)
			}
			var options struct {
				Resolution string `json:"resolution"`
				ShortSide  int    `json:"short_side"`
				Width      int    `json:"out_w"`
				Height     int    `json:"out_h"`
				FPS        int    `json:"fps"`
				Bitrate    string `json:"bitrate"`
			}
			if err := json.Unmarshal([]byte(record.Params), &options); err != nil {
				t.Fatal(err)
			}
			if options.Resolution != tc.resolution || options.ShortSide != tc.shortSide || options.Width != tc.width || options.Height != tc.shortSide || options.FPS != 60 || options.Bitrate != tc.bitrate {
				t.Fatalf("任务参数 %+v 不符合 %+v", options, tc)
			}
			args := <-encoderArgs
			for _, pair := range [][2]string{{"-r", "60"}, {"-b:v", tc.bitrate}} {
				index := slices.Index(args, pair[0])
				if index < 0 || index+1 >= len(args) || args[index+1] != pair[1] {
					t.Fatalf("编码器参数缺少 %v", pair)
				}
			}
		})
	}
}

// TestS3RealExportMatrix 使用经过认证的编辑和导出入口，然后直接读取成片的像素和 PCM。
func TestS3RealExportMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 FFmpeg")
	}
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("缺少 %s", tool)
		}
	}
	oldCodec := media.VideoCodec
	media.VideoCodec = "libx264"
	t.Cleanup(func() { media.VideoCodec = oldCodec })

	root := t.TempDir()
	st, err := store.Open(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	hash, err := bcrypt.GenerateFromPassword([]byte("history-test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	server, handler := NewWithServer(Deps{
		Store: st, Auth: auth.New("admin", string(hash)), FPS: 30, SessionLocker: session.New(),
		FFmpegBin: "ffmpeg", FFprobe: "ffprobe", DataDir: root, MediaRoots: []string{root},
	})
	defer func() {
		server.BeginShutdown()
		if !server.WaitImportsTimeout(30 * time.Second) {
			t.Error("导入任务未在时限内结束")
		}
		if !server.WaitBackgroundTimeout(30 * time.Second) {
			t.Error("编码任务未在时限内结束")
		}
	}()
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()
	client := historyTestClient(t, httpServer)

	create := func(t *testing.T) (string, int64) {
		t.Helper()
		endpoint := httpServer.URL + "/api/projects"
		status, body := historyRequest(t, client, http.MethodPost, endpoint, fmt.Sprintf(`{"name":%q}`, t.Name()))
		var project store.Project
		if status != http.StatusCreated || json.Unmarshal(body, &project) != nil {
			t.Fatalf("创建项目 %d %s", status, body)
		}
		base := fmt.Sprintf("%s/%d", endpoint, project.ID)
		s3Edit(t, client, base, http.MethodPut, "/fps", `{"fps":25}`, 200)
		return base, project.ID
	}
	add := func(t *testing.T, pid int64, base, path string) store.Clip {
		t.Helper()
		meta, err := media.Probe(t.Context(), "ffprobe", path)
		if err != nil {
			t.Fatal(err)
		}
		source, err := st.CreateSource(pid, path)
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{
			Codec: meta.Codec, Width: meta.Width, Height: meta.Height, Fps: meta.Fps, DurationSec: meta.DurationSec, Status: "ready",
			ContentHash: fmt.Sprintf("%x", sha256.Sum256(content)),
		}); err != nil {
			t.Fatal(err)
		}
		s3Edit(t, client, base, http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, source.ID), 201)
		current := readHistoryHTTP(t, client, base+"/clips").Clips
		return current[len(current)-1]
	}
	render := func(t *testing.T, base string, pid int64, width, height int, duration float64) string {
		t.Helper()
		// 新版允许省略导出请求的 fps，编码器从同一时间线快照取得项目帧率。
		status, payload := historyRequest(t, client, http.MethodPost, base+"/export", `{"resolution":"custom","short_side":480,"vcodec":"libx264","bitrate":"1M"}`)
		var start struct {
			ExportID int64 `json:"export_id"`
		}
		if status != http.StatusAccepted || json.Unmarshal(payload, &start) != nil || start.ExportID == 0 {
			t.Fatalf("启动导出 %d %s", status, payload)
		}
		if !server.WaitBackgroundTimeout(30 * time.Second) {
			t.Fatal("等待编码超时")
		}
		exported, err := st.GetExport(start.ExportID)
		if err != nil || exported == nil || exported.Status != "done" || exported.ProjectID != pid {
			t.Fatalf("成片记录 %+v, %v", exported, err)
		}
		path := filepath.Join(root, strings.TrimPrefix(exported.File, "/files/"))
		meta, err := media.Probe(t.Context(), "ffprobe", path)
		if err != nil || meta.Width != width || meta.Height != height || meta.Fps != 25 || !meta.HasAudio ||
			math.Abs(meta.DurationSec-duration) > 0.075 {
			t.Fatalf("成片元数据 %+v, %v; 期望 %dx%d 25fps, %.3fs 和音轨", meta, err, width, height, duration)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%dx%d %.3fs 25fps %d 帧，SHA256 %x", width, height, meta.DurationSec, meta.FrameCount, sha256.Sum256(content))
		return path
	}

	grid := filepath.Join(root, "quadrants.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=s=320x180:r=30:d=1,drawbox=x=0:y=0:w=160:h=90:color=red:t=fill,drawbox=x=160:y=0:w=160:h=90:color=blue:t=fill,drawbox=x=0:y=90:w=160:h=90:color=lime:t=fill,drawbox=x=160:y=90:w=160:h=90:color=yellow:t=fill", "-c:v", "libx264", "-pix_fmt", "yuv420p", grid)
	scene := filepath.Join(root, "timed.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=320x180:r=25:d=2,drawbox=color=blue:t=fill:enable='gte(t,1)',drawbox=color=yellow:t=fill:enable='eq(n,24)'",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=48000:duration=2", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", scene)
	gray := filepath.Join(root, "gray.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=gray:s=320x180:r=25:d=1", "-c:v", "libx264", "-pix_fmt", "yuv420p", gray)

	type sample struct {
		x, y int
		want string
	}
	for _, tc := range []struct {
		name, ratio, transform string
		width, height          int
		pixels                 []sample
	}{
		{"landscape-contain", "16:9", `{"fit_mode":"contain"}`, 854, 480, []sample{{20, 20, "red"}, {80, 20, "blue"}}},
		{"portrait-contain", "9:16", `{"fit_mode":"contain"}`, 480, 854, []sample{{20, 10, "black"}, {20, 41, "red"}, {80, 58, "yellow"}}},
		{"classic-cover", "4:3", `{"fit_mode":"cover"}`, 640, 480, []sample{{10, 10, "red"}, {90, 90, "yellow"}}},
		{"portrait-custom-turn-and-mirror", "3:4", `{"fit_mode":"custom","scale":0.5,"rotation":90,"flip_h":true,"flip_v":true}`, 480, 640, []sample{{20, 20, "black"}, {43, 40, "blue"}, {57, 40, "yellow"}, {43, 60, "red"}, {57, 60, "lime"}}},
		{"square-vertical-mirror", "1:1", `{"fit_mode":"contain","flip_v":true}`, 480, 480, []sample{{25, 35, "lime"}, {75, 35, "yellow"}, {25, 65, "red"}}},
		{"landscape-free-rotation", "16:9", `{"fit_mode":"custom","scale":0.5,"rotation":30}`, 854, 480, []sample{{37, 11, "red"}, {63, 89, "yellow"}, {15, 15, "black"}}},
		{"wide-blur", "21:9", `{"fit_mode":"blur"}`, 1120, 480, []sample{{4, 24, "red"}, {70, 20, "blue"}}},
		{"tall-custom-offset", "9:21", `{"fit_mode":"custom","scale":0.5,"ty":0.17}`, 480, 1120, []sample{{50, 50, "black"}, {38, 64, "red"}, {62, 69, "yellow"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, pid := create(t)
			s3Edit(t, client, base, http.MethodPut, "/aspect", fmt.Sprintf(`{"ratio":%q}`, tc.ratio), 200)
			clip := add(t, pid, base, grid)
			s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/transform", clip.ID), tc.transform, 200)
			path := render(t, base, pid, tc.width, tc.height, 1)
			frame := s3RGB(t, path, "0.20")
			for _, pixel := range tc.pixels {
				s3AssertColor(t, frame, pixel.x, pixel.y, pixel.want)
			}
			if rms := s3RMS(t, path, "0.20", "0.25"); rms > 3 {
				t.Fatalf("无音源应输出静音占位，RMS %.2f", rms)
			}
		})
	}

	t.Run("speed-reverse-fades-volume-and-mute", func(t *testing.T) {
		base, pid := create(t)
		first := add(t, pid, base, scene)
		second := add(t, pid, base, scene)
		a, b := fmt.Sprintf("/clips/%d", first.ID), fmt.Sprintf("/clips/%d", second.ID)
		s3Edit(t, client, base, http.MethodPatch, a+"/speed", `{"speed":2}`, 200)
		s3Edit(t, client, base, http.MethodPatch, a+"/reverse", `{"reverse":true}`, 200)
		s3Edit(t, client, base, http.MethodPatch, a+"/volume", `{"volume":0.5}`, 200)
		s3Edit(t, client, base, http.MethodPatch, a+"/transform", `{"fade_in_sec":0.25,"fade_out_sec":0.25}`, 200)
		s3Edit(t, client, base, http.MethodPatch, b+"/volume", `{"volume":1,"muted":true}`, 200)
		path := render(t, base, pid, 854, 480, 3)
		s3AssertColor(t, s3RGB(t, path, "0.24"), 50, 50, "blue")
		s3AssertColor(t, s3RGB(t, path, "0.76"), 50, 50, "red")
		s3AssertColor(t, s3RGB(t, path, "2.30"), 50, 50, "blue")
		start, middle, end, mute := s3RMS(t, path, "0.02", "0.08"), s3RMS(t, path, "0.37", "0.2"), s3RMS(t, path, "0.90", "0.08"), s3RMS(t, path, "1.25", "0.3")
		t.Logf("淡入/中段/淡出/静音 RMS %.1f/%.1f/%.1f/%.1f", start, middle, end, mute)
		if middle < 700 || middle > 1900 || start > middle*0.55 || end > middle*0.55 || mute > 3 {
			t.Fatalf("音量与淡入淡出不匹配: %.1f %.1f %.1f %.1f", start, middle, end, mute)
		}
	})

	t.Run("color-keyframes-freeze-marker-and-batch-delete", func(t *testing.T) {
		base, pid := create(t)
		first := add(t, pid, base, scene)
		discard := add(t, pid, base, grid)
		c := add(t, pid, base, gray)
		s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/freeze", first.ID), `{"frame":24}`, 200)
		s3Edit(t, client, base, http.MethodPost, "/clips/batch-delete", fmt.Sprintf(`{"ids":[%d]}`, discard.ID), 200)
		s3Edit(t, client, base, http.MethodPost, "/markers", `{"position_sec":0.96,"label":"合成定格点"}`, 201)
		s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/transform", c.ID), `{"brightness":-0.15}`, 200)
		for _, keyframe := range []string{
			`{"property":"brightness","time_sec":0,"value":-0.15,"easing":"linear"}`,
			`{"property":"brightness","time_sec":0.75,"value":0.25,"easing":"ease_in"}`,
		} {
			s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/keyframes", c.ID), keyframe, 201)
		}
		path := render(t, base, pid, 854, 480, 3)
		s3AssertColor(t, s3RGB(t, path, "0.96"), 50, 50, "yellow")
		s3AssertColor(t, s3RGB(t, path, "1.08"), 50, 50, "blue")
		dark, bright := s3RGB(t, path, "2.16"), s3RGB(t, path, "2.80")
		if int(bright[(50*100+50)*3])-int(dark[(50*100+50)*3]) < 50 {
			t.Fatal("成片亮度未按关键帧变化")
		}
	})

	t.Run("geometry-keyframes-actual-pixels", func(t *testing.T) {
		base, pid := create(t)
		clip := add(t, pid, base, grid)
		route := fmt.Sprintf("/clips/%d/keyframes", clip.ID)
		for _, row := range []struct {
			key         string
			first, last float64
		}{{"tx", 0, 0.2}, {"ty", 0, 0.1}, {"scale", 0.45, 0.8}, {"rotation", 0, 90}} {
			s3Edit(t, client, base, http.MethodPost, route, fmt.Sprintf(`{"property":%q,"time_sec":0,"value":%g,"easing":"ease_in_out"}`, row.key, row.first), 201)
			s3Edit(t, client, base, http.MethodPost, route, fmt.Sprintf(`{"property":%q,"time_sec":0.8,"value":%g}`, row.key, row.last), 201)
		}
		path := render(t, base, pid, 854, 480, 1)
		first, last := s3RGB(t, path, "0.04"), s3RGB(t, path, "0.88")
		s3AssertColor(t, first, 35, 35, "red")
		s3AssertColor(t, first, 82, 40, "black")
		s3AssertColor(t, last, 65, 40, "lime")
		s3AssertColor(t, last, 82, 40, "red")
	})

	t.Run("freeze-adjust-undo-redo-and-silent-render", func(t *testing.T) {
		base, pid := create(t)
		clip := add(t, pid, base, scene)
		s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/freeze", clip.ID), `{"frame":24,"duration_sec":0.6}`, 200)
		state := readHistoryHTTP(t, client, base+"/clips")
		if len(state.Clips) != 3 || state.Clips[1].InFrame != 24 || state.Clips[1].FreezeDurationSec != 0.6 {
			t.Fatalf("freeze clips %+v", state.Clips)
		}
		hold := fmt.Sprintf("/clips/%d/freeze", state.Clips[1].ID)
		s3Edit(t, client, base, http.MethodPost, hold, `{"frame":24,"duration_sec":0.8}`, 200)
		submitFreshHistory(t, client, base, "undo", "s3-adjust-freeze-time-undo").Body.Close()
		if state = readHistoryHTTP(t, client, base+"/clips"); state.Clips[1].FreezeDurationSec != 0.6 {
			t.Fatalf("undo freeze duration %+v", state.Clips[1])
		}
		submitFreshHistory(t, client, base, "redo", "s3-adjust-freeze-time-redo").Body.Close()
		if state = readHistoryHTTP(t, client, base+"/clips"); state.Clips[1].FreezeDurationSec != 0.8 {
			t.Fatalf("redo freeze duration %+v", state.Clips[1])
		}
		path := render(t, base, pid, 854, 480, 2.76)
		for _, sec := range []string{"1.08", "1.68"} {
			s3AssertColor(t, s3RGB(t, path, sec), 50, 50, "yellow")
		}
		s3AssertColor(t, s3RGB(t, path, "1.88"), 50, 50, "blue")
		if got := s3RMS(t, path, "1.12", "0.44"); got > 3 {
			t.Fatalf("held audio RMS %.1f", got)
		}
	})

	t.Run("split-2x-hold-preserves-the-export-cut-frame", func(t *testing.T) {
		base, pid := create(t)
		source := add(t, pid, base, scene)
		s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/freeze", source.ID), `{"frame":30,"duration_sec":1}`, 200)
		parts := readHistoryHTTP(t, client, base+"/clips").Clips
		s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/delete", parts[0].ID), "", 200)
		s3Edit(t, client, base, http.MethodPost, fmt.Sprintf("/clips/%d/delete", parts[2].ID), "", 200)
		s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/speed", parts[1].ID), `{"speed":2}`, 200)
		s3Edit(t, client, base, http.MethodPost, "/clips/split", fmt.Sprintf(`{"clip_id":%d,"offset":15}`, parts[1].ID), 200)
		s3Edit(t, client, base, http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, source.SourceID), 201)
		result := readHistoryHTTP(t, client, base+"/clips").Clips
		s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/speed", result[2].ID), `{"speed":2}`, 200)
		path := render(t, base, pid, 854, 480, 2)
		meta, err := media.Probe(t.Context(), "ffprobe", path)
		if err != nil || meta.FrameCount != 50 {
			t.Fatalf("2-second render must contain 50 frames: %+v %v", meta, err)
		}
		for _, sample := range []struct{ at, color string }{
			{"0.00", "blue"}, {"0.56", "blue"}, {"0.60", "blue"}, {"0.96", "blue"},
			{"1.00", "red"}, {"1.32", "red"}, {"1.76", "blue"},
		} {
			s3AssertColor(t, s3RGB(t, path, sample.at), 50, 50, sample.color)
		}
	})

	t.Run("reverse-preview-product-and-export", func(t *testing.T) {
		base, pid := create(t)
		mediaPath := filepath.Join(root, "reverse-colors.mp4")
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=320x180:r=25:d=6,drawbox=color=blue:t=fill:enable='gte(t,3)'",
			"-f", "lavfi", "-i", "sine=frequency=330:sample_rate=48000:duration=3",
			"-f", "lavfi", "-i", "sine=frequency=660:sample_rate=48000:duration=3",
			"-filter_complex", "[1:a][2:a]concat=n=2:v=0:a=1[a]", "-map", "0:v", "-map", "[a]", "-c:v", "libx264", "-c:a", "aac", mediaPath)
		clip := add(t, pid, base, mediaPath)
		if err := st.UpdateSourceProxy(clip.SourceID, mediaPath, 6, "ready"); err != nil {
			t.Fatal(err)
		}
		s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/reverse", clip.ID), `{"reverse":true}`, 200)
		status, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/clips/%d/reverse-preview", base, clip.ID), "")
		if status != http.StatusOK {
			t.Fatalf("reverse preview %d %s", status, body)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			stageEntries, stageErr := os.ReadDir(filepath.Join(root, "export-staging"))
			if stageErr == nil && len(stageEntries) == 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("reverse preview staging was not cleaned: %v, %v", stageEntries, stageErr)
			}
			time.Sleep(10 * time.Millisecond)
		}
		preview := filepath.Join(root, "reverse-preview-response.mp4")
		if err := os.WriteFile(preview, body, 0600); err != nil {
			t.Fatal(err)
		}
		path := render(t, base, pid, 854, 480, 6)
		for _, output := range []string{preview, path} {
			meta, err := media.Probe(t.Context(), "ffprobe", output)
			if err != nil || math.Abs(meta.DurationSec-6) > 0.06 || meta.FrameCount != 150 {
				t.Fatalf("reverse duration/count: %+v %v", meta, err)
			}
			s3AssertColor(t, s3RGB(t, output, "0.35"), 50, 50, "blue")
			s3AssertColor(t, s3RGB(t, output, "3.30"), 50, 50, "red")
			for _, point := range []struct {
				sec string
				hz  int
			}{{"0.40", 660}, {"3.45", 330}, {"4.45", 330}, {"5.45", 330}} {
				s3AssertTone(t, output, point.sec, point.hz)
			}
		}
	})

	t.Run("vfr-h264-mp4-and-hevc-mov-mixed-audio", func(t *testing.T) {
		base, pid := create(t)
		vfr := filepath.Join(root, "variable-h264.mp4")
		mov := filepath.Join(root, "fixed-hevc.mov")
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=red:s=320x180:r=30:d=2,drawbox=color=lime:t=fill:enable='gte(t,1)',select='gte(t,1)+not(mod(n,2))'",
			"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=2",
			"-fps_mode", "vfr", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", vfr)
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=320x180:r=25:d=1",
			"-f", "lavfi", "-i", "sine=frequency=880:sample_rate=48000:duration=1",
			"-c:v", "libx265", "-x265-params", "pools=1:frame-threads=1:wpp=0:log-level=error",
			"-tag:v", "hvc1", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", mov)
		var imported []store.Source
		for _, fixture := range []struct{ path, codec string }{{vfr, "h264"}, {mov, "hevc"}} {
			status, body := historyRequest(t, client, http.MethodPost, base+"/sources/import", fmt.Sprintf(`{"path":%q}`, fixture.path))
			var source store.Source
			if (status != http.StatusOK && status != http.StatusCreated && status != http.StatusAccepted) || json.Unmarshal(body, &source) != nil || source.ID == 0 || !server.WaitImportsTimeout(30*time.Second) {
				t.Fatalf("产品导入 %d %s", status, body)
			}
			ready, err := st.GetSource(source.ID)
			if err != nil || ready == nil || ready.Status != "ready" || ready.Codec != fixture.codec || ready.ProxyPath == "" {
				t.Fatalf("实际导入/代理 %+v %v", ready, err)
			}
			imported = append(imported, *ready)
			s3Edit(t, client, base, http.MethodPost, "/clips", fmt.Sprintf(`{"source_id":%d}`, source.ID), 201)
		}
		if imported[0].Fps < 20 || imported[0].Fps > 25 {
			t.Fatalf("expected measured average VFR cadence: %+v", imported[0])
		}
		s3AssertColor(t, s3RGB(t, imported[0].ProxyPath, "0.30"), 50, 50, "red")
		s3AssertColor(t, s3RGB(t, imported[0].ProxyPath, "1.30"), 50, 50, "lime")
		s3AssertColor(t, s3RGB(t, imported[1].ProxyPath, "0.30"), 50, 50, "blue")
		path := render(t, base, pid, 854, 480, 3)
		for _, point := range []struct {
			sec, color string
			hz         int
		}{{"0.30", "red", 440}, {"1.30", "lime", 440}, {"2.35", "blue", 880}} {
			s3AssertColor(t, s3RGB(t, path, point.sec), 50, 50, point.color)
			s3AssertTone(t, path, point.sec, point.hz)
		}
	})

	t.Run("missing-source-relink-and-render", func(t *testing.T) {
		base, pid := create(t)
		original := filepath.Join(root, "original.mp4")
		relocated := filepath.Join(root, "relocated.mp4")
		content, err := os.ReadFile(scene)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(original, content, 0600); err != nil {
			t.Fatal(err)
		}
		clip := add(t, pid, base, original)
		if err := os.Rename(original, relocated); err != nil {
			t.Fatal(err)
		}
		status, body := historyRequest(t, client, http.MethodGet, base+"/export/check", "")
		var check struct {
			Missing       int `json:"missing"`
			FallbackProxy int `json:"fallback_proxy"`
		}
		if status != http.StatusOK || json.Unmarshal(body, &check) != nil || check.Missing != 1 || check.FallbackProxy != 0 {
			t.Fatalf("导出前检查未识别丢失的源: %d %s", status, body)
		}
		status, body = historyRequest(t, client, http.MethodPost, base+"/export", `{"resolution":"custom","short_side":480,"vcodec":"libx264"}`)
		if status != http.StatusInternalServerError {
			t.Fatalf("源丢失时导出应失败: %d %s", status, body)
		}
		previous, err := st.ListExports(pid)
		if err != nil || len(previous) != 0 {
			t.Fatalf("预检失败不得留下导出任务: %+v, %v", previous, err)
		}
		status, body = historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/sources/%d/relink", base, clip.SourceID), fmt.Sprintf(`{"new_path":%q}`, relocated))
		if status != http.StatusOK || !server.WaitImportsTimeout(30*time.Second) {
			t.Fatalf("重链失败: %d %s", status, body)
		}
		source, err := st.GetSource(clip.SourceID)
		if err != nil || source == nil || source.Path != relocated || source.Status != "ready" || source.ProxyPath == "" {
			t.Fatalf("重链源/代理未就绪: %+v, %v", source, err)
		}
		status, body = historyRequest(t, client, http.MethodGet, base+"/export/check", "")
		if status != http.StatusOK || json.Unmarshal(body, &check) != nil || check.Missing != 0 || check.FallbackProxy != 0 {
			t.Fatalf("重链后预检未恢复: %d %s", status, body)
		}
		path := render(t, base, pid, 854, 480, 2)
		s3AssertColor(t, s3RGB(t, path, "0.96"), 50, 50, "yellow")
		if rms := s3RMS(t, path, "1.25", "0.3"); rms < 1000 {
			t.Fatalf("重链成片缺少源音频: %.2f", rms)
		}
	})
}

func s3Edit(t *testing.T, client *http.Client, base, method, suffix, body string, want int) {
	t.Helper()
	state := readHistoryHTTP(t, client, base+"/clips")
	status, result := writeAtEpoch(t, client, method, base+suffix, body, state.Epoch)
	if status != want {
		t.Fatalf("%s %s: %d %s", method, suffix, status, result)
	}
}

func s3FFmpeg(t *testing.T, args ...string) []byte {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "ffmpeg", append([]string{"-nostdin", "-v", "error", "-y"}, args...)...)
	output, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("ffmpeg: %v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	return output
}

func s3RGB(t *testing.T, path, timestamp string) []byte {
	t.Helper()
	frame := s3FFmpeg(t, "-ss", timestamp, "-i", path, "-frames:v", "1", "-vf", "scale=100:100", "-threads", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
	if len(frame) != 100*100*3 {
		t.Fatalf("取样帧不足: %d 字节", len(frame))
	}
	return frame
}

func s3AssertColor(t *testing.T, frame []byte, x, y int, want string) {
	t.Helper()
	palette := map[string][3]int{"black": {0, 0, 0}, "red": {255, 0, 0}, "blue": {0, 0, 255}, "lime": {0, 255, 0}, "yellow": {255, 255, 0}}
	expected := palette[want]
	p := frame[(y*100+x)*3:][:3]
	for i := range p {
		if math.Abs(float64(int(p[i])-expected[i])) > 45 {
			t.Fatalf("取样 (%d,%d) 得到 %v，期望 %s", x, y, p, want)
		}
	}
}

func s3AssertTone(t *testing.T, path, sec string, expectedHz int) {
	t.Helper()
	pcm := s3FFmpeg(t, "-ss", sec, "-i", path, "-t", "0.25", "-map", "0:a:0", "-ac", "1", "-ar", "48000", "-f", "s16le", "-")
	crossings := 0
	for i := 2; i+1 < len(pcm); i += 2 {
		if int16(binary.LittleEndian.Uint16(pcm[i-2:])) < 0 && int16(binary.LittleEndian.Uint16(pcm[i:])) >= 0 {
			crossings++
		}
	}
	if math.Abs(float64(crossings*4-expectedHz)) > 24 {
		t.Fatalf("audio at %s got %d Hz, want %d", sec, crossings*4, expectedHz)
	}
}

func s3RMS(t *testing.T, path, start, duration string) float64 {
	t.Helper()
	pcm := s3FFmpeg(t, "-ss", start, "-i", path, "-t", duration, "-map", "0:a:0", "-ac", "1", "-f", "s16le", "-")
	if len(pcm) < 480 {
		t.Fatalf("音频取样不足: %d 字节", len(pcm))
	}
	var sum float64
	for i := 0; i+1 < len(pcm); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(pcm)/2))
}
