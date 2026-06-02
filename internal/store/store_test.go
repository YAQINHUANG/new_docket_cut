package store

import "testing"

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestProjectCreateAndList(t *testing.T) {
	s := newTestStore(t)
	p, err := s.CreateProject("My Project")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.ID == 0 || p.Name != "My Project" {
		t.Fatalf("bad project: %+v", p)
	}
	list, err := s.ListProjects()
	if err != nil || len(list) != 1 || list[0].Name != "My Project" {
		t.Fatalf("list: %v %+v", err, list)
	}
}

func TestSourceAndClipFlow(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, err := s.CreateSource(p.ID, "/media/a.mp4")
	if err != nil || src.Status != "pending" {
		t.Fatalf("create source: %v %+v", err, src)
	}
	if err := s.UpdateSourceProxy(src.ID, "/data/proxy/1.mp4", 5.0, "ready"); err != nil {
		t.Fatalf("update: %v", err)
	}
	got, _ := s.GetSource(src.ID)
	if got.Status != "ready" || got.DurationSec != 5.0 || got.ProxyPath != "/data/proxy/1.mp4" {
		t.Fatalf("source after update: %+v", got)
	}
	c0, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	c1, _ := s.AppendClip(p.ID, src.ID, 0, 150)
	if c0.SortOrder != 0 || c1.SortOrder != 1 {
		t.Fatalf("sort order: %d %d", c0.SortOrder, c1.SortOrder)
	}
	clips, _ := s.ListClips(p.ID)
	if len(clips) != 2 || clips[0].ID != c0.ID {
		t.Fatalf("clips: %+v", clips)
	}
}

func TestSourceMetaAndFindByHash(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	src, _ := s.CreateSource(p.ID, "/m/a.mp4")
	err := s.UpdateSourceMeta(src.ID, SourceMeta{
		QuickHash: "abc", Codec: "h264", Width: 1920, Height: 1080,
		Fps: 30, Rotation: 90, IsHDR: false, DurationSec: 8,
		Proxy720: "/d/720/1.mp4", Proxy480: "/d/480/1.mp4", StripDir: "/d/strip/1",
		Status: "ready",
	})
	if err != nil {
		t.Fatalf("update meta: %v", err)
	}
	got, _ := s.GetSource(src.ID)
	if got.QuickHash != "abc" || got.Width != 1920 || got.Rotation != 90 || got.Proxy480 == "" {
		t.Fatalf("meta: %+v", got)
	}
	found, _ := s.FindSourceByHash(p.ID, "abc")
	if found == nil || found.ID != src.ID {
		t.Fatalf("find by hash failed")
	}
	none, _ := s.FindSourceByHash(p.ID, "zzz")
	if none != nil {
		t.Fatal("unknown hash should be nil")
	}
}

func TestClipTransformPersist(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.CreateProject("P")
	s.ReplaceClips(p.ID, []ClipInput{{SourceID: 1, InFrame: 0, OutFrame: 50,
		TX: 0.1, TY: -0.2, Scale: 1.5, Rotation: 90, FitMode: "cover", FlipH: true}})
	cs, _ := s.ListClips(p.ID)
	if cs[0].Scale != 1.5 || cs[0].Rotation != 90 || cs[0].FitMode != "cover" || !cs[0].FlipH {
		t.Fatalf("transform not persisted: %+v", cs[0])
	}
	s.SetAspectRatio(p.ID, "9:16")
	pr, _ := s.GetProject(p.ID)
	if pr.AspectRatio != "9:16" {
		t.Fatalf("aspect: %+v", pr)
	}
}
