package darkroom

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFit(t *testing.T) {
	for _, c := range []struct{ w, h, short, long, ww, wh int }{
		{3840, 2160, 1080, 0, 1920, 1080},
		{2160, 3840, 1080, 0, 1080, 1920}, // a portrait phone video keeps its shape
		{1280, 720, 1080, 0, 1280, 720},   // never enlarged
		{1920, 1080, 480, 640, 640, 360},  // a loop: the longer side's limit wins
		{1001, 563, 0, 0, 1002, 564},      // even sides
	} {
		if w, h := Fit(c.w, c.h, c.short, c.long); w != c.ww || h != c.wh {
			t.Errorf("Fit(%d,%d,%d,%d) = %d×%d, want %d×%d", c.w, c.h, c.short, c.long, w, h, c.ww, c.wh)
		}
	}
}

func TestTrialName(t *testing.T) {
	for _, c := range []struct {
		preset string
		o      Options
		want   string
	}{
		{"web", Options{}, "kite (Web).mp4"},
		{"size", Options{Size: 25}, "kite (25 MB).mp4"},
		{"hevc", Options{}, "kite (HEVC).mp4"},
		{"loop", Options{}, "kite (Loop).webp"},
		{"loop", Options{Loop: "gif"}, "kite (Loop).gif"},
	} {
		if got := TrialName("Videos/kite.mov", c.preset, c.o); got != c.want {
			t.Errorf("%s: %q, want %q", c.preset, got, c.want)
		}
	}
}

func TestOptionsCheck(t *testing.T) {
	bad := map[string]Options{
		"size":    {Size: 7},
		"web":     {Start: 5, End: 3},
		"loop":    {Loop: "apng"},
		"hevc":    {Height: -1},
		"av1":     {Start: -1},
		"web\x00": {},
	}
	for p, o := range bad {
		if _, ok := presets[p]; ok {
			if o.check(p) == nil {
				t.Errorf("%s %+v passed", p, o)
			}
		}
	}
	if (&Options{Size: 10}).check("size") != nil || (&Options{Start: 1, End: 2}).check("web") != nil {
		t.Error("good options refused")
	}
}

func TestInputNamesTheFormat(t *testing.T) {
	for name, want := range map[string]string{"a.MOV": "mov", "b.webm": "matroska", "c.png": "image2", "d.heic": "mov"} {
		args, err := input(name)
		if err != nil || args[3] != want {
			t.Errorf("%s: %v %v", name, args, err)
		}
	}
	if _, err := input("list.m3u8"); err == nil {
		t.Error("a playlist was taken")
	}
	if KindOf("x.txt") != "" || KindOf("x.JPG") != Picture || KindOf("x.mkv") != Video {
		t.Error("KindOf")
	}
	if BrowserShows("x.heic") || !BrowserShows("x.webp") {
		t.Error("BrowserShows")
	}
}

func TestParseProbe(t *testing.T) {
	doc := `{"format":{"format_name":"mov,mp4","duration":"12.5","bit_rate":"30000000",
	  "tags":{"com.apple.quicktime.location.ISO6709":"+37.7-122.4/","com.apple.quicktime.make":"Apple","com.apple.quicktime.model":"iPhone"}},
	 "streams":[{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"pix_fmt":"yuv420p10le",
	   "color_transfer":"arib-std-b67","avg_frame_rate":"30000/1001","side_data_list":[{"rotation":-90}]},
	  {"codec_type":"audio","codec_name":"aac","channels":2}]}`
	inf, err := parseProbe([]byte(doc), Video)
	if err != nil {
		t.Fatal(err)
	}
	if inf.Width != 2160 || inf.Height != 3840 || inf.Rotation != 90 || !inf.HDR || inf.Bits != 10 ||
		!inf.Location || inf.Camera != "Apple iPhone" || inf.Audio != "aac" || inf.FPS != 29.97 {
		t.Errorf("%+v", inf)
	}
}

func TestUntarStaysInside(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
	tw.Write([]byte("x"))
	tw.Close()
	gz.Close()
	dir := t.TempDir()
	if err := untarGz(&buf, filepath.Join(dir, "in")); err == nil {
		t.Error("a path out of the folder was unpacked")
	}
	if _, err := os.Stat(filepath.Join(dir, "evil")); err == nil {
		t.Error("evil written")
	}
}

func TestErrLineSkipsTrailers(t *testing.T) {
	s := "[h264_nvenc @ 0x1] OpenEncodeSessionEx failed: out of memory (10)\n" +
		"Error while opening encoder - maybe incorrect parameters\nConversion failed!\n"
	if got := errLine(s); !strings.Contains(got, "out of memory") || strings.Contains(got, "Conversion") {
		t.Errorf("%q", got)
	}
}

// TestRequeueOnStart: a trial the last daemon left running starts again.
func TestRequeueOnStart(t *testing.T) {
	state := t.TempDir()
	m := New(state, t.Logf)
	os.MkdirAll(m.dir, 0o700)
	jobs := []*Job{{ID: "a", Path: "v.mp4", Preset: "web", State: "running", Progress: 0.5, Created: time.Now()}}
	b, _ := json.Marshal(jobs)
	os.WriteFile(m.jobsFile(), b, 0o600)
	m.Resolve = func(string) (string, error) { return "", os.ErrNotExist }
	m.load()
	for _, j := range m.jobs {
		if j.State == "running" {
			j.State = "queued"
		}
	}
	if m.jobs[0].State != "queued" {
		t.Fatal("not requeued")
	}
}

// TestPresets runs every preset with a real ffmpeg: DARKROOM_FFMPEG names
// a build's folder (bin/ffmpeg, bin/ffprobe, EXE-FFMPEG.json), as
// deploy/ffmpeg stages it. Everything it writes is in t.TempDir().
func TestPresets(t *testing.T) {
	build := os.Getenv("DARKROOM_FFMPEG")
	if build == "" {
		t.Skip("DARKROOM_FFMPEG names an ffmpeg build to test with")
	}
	state := t.TempDir()
	ws := filepath.Join(state, "workspace")
	os.MkdirAll(filepath.Join(state, "ffmpeg"), 0o700)
	if err := os.Symlink(build, filepath.Join(state, "ffmpeg", ffmpegVersion)); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(ws, "Videos"), 0o755)
	src := filepath.Join(ws, "Videos", "kite.mp4")
	gen := exec.Command(filepath.Join(build, "bin", "ffmpeg"), "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30:duration=4",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=4",
		"-c:v", "libx264", "-crf", "12", "-c:a", "aac", "-metadata", "location=+37.7749-122.4194/",
		"-movflags", "+use_metadata_tags", src)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("make the test video: %v %s", err, out)
	}
	m := New(state, t.Logf)
	m.Resolve = func(rel string) (string, error) { return filepath.Join(ws, filepath.FromSlash(rel)), nil }
	done := make(chan Job, 16)
	m.OnDone = func(j *Job) { done <- *j }
	m.Start()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	inf, err := m.Probe(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if inf.Width != 1920 || inf.Audio != "aac" || !inf.Location || inf.Duration < 3.9 {
		t.Fatalf("probe: %+v", inf)
	}
	th, err := m.Thumb(ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(th); len(b) < 1000 || b[0] != 0xff || b[1] != 0xd8 {
		t.Fatalf("thumb is not a JPEG (%d bytes)", len(b))
	}
	encs := m.Encoders(ctx)
	for codec, list := range encs {
		var names []string
		for _, e := range list {
			names = append(names, e.Name)
		}
		t.Logf("%s: %s", codec, strings.Join(names, " "))
	}

	asks := []struct {
		preset string
		o      Options
	}{
		{"web", Options{}},
		{"web", Options{Software: true, Height: 480, NoAudio: true, Start: 1, End: 3}},
		{"size", Options{Size: 10}},
		{"hevc", Options{}},
		{"av1", Options{}},
		{"loop", Options{}},
		{"loop", Options{Loop: "gif"}},
		{"preview", Options{}},
	}
	for _, a := range asks {
		if _, err := m.Add("Videos/kite.mp4", a.preset, a.o); err != nil {
			t.Fatal(err)
		}
	}
	for range asks {
		var j Job
		select {
		case j = <-done:
		case <-ctx.Done():
			t.Fatal("timed out")
		}
		if j.State != "done" {
			t.Errorf("%s %+v: %s", j.Preset, j.Options, j.Error)
			continue
		}
		out := m.TrialFile(j)
		oi, err := m.Probe(ctx, out)
		if err != nil {
			t.Errorf("%s: %v", j.Preset, err)
			continue
		}
		t.Logf("%-7s %-16s %-11s %4d×%-4d %8d bytes  SSIM %.4f (%g s)  %s", j.Preset, j.File, j.Encoder,
			j.Width, j.Height, j.Size, j.SSIM, j.Measured, j.Note)
		switch j.Preset {
		case "web":
			if oi.Codec != "h264" || oi.Location {
				t.Errorf("web: %+v", oi)
			}
			if j.Options.Software {
				if j.Encoder != "libx264" || j.Height != 480 || oi.Audio != "" || j.Duration > 2.1 {
					t.Errorf("web, software, 480, silent, 1–3 s: %+v", j)
				}
			} else if oi.Audio != "aac" || j.Height != 1080 {
				t.Errorf("web: %+v", oi)
			}
			if j.SSIM < 0.9 {
				t.Errorf("web SSIM %.4f", j.SSIM)
			}
		case "size":
			if j.Size > 10_000_000 {
				t.Errorf("size: %d bytes", j.Size)
			}
		case "hevc":
			if oi.Codec != "hevc" {
				t.Errorf("hevc: %+v", oi)
			}
		case "av1":
			if oi.Codec != "av1" {
				t.Errorf("av1: %+v", oi)
			}
		case "loop":
			if j.Width != 640 {
				t.Errorf("loop: %d wide", j.Width)
			}
		case "preview":
			if j.File != "preview.mp4" || j.Height != 1080 {
				t.Errorf("preview: %+v", j)
			}
		}
	}
	// a clip too big for 10 MB at Web's quality: the ceiling holds it, at
	// the picture its rate carries (24 s → about 3 Mb/s → 720p)
	long := filepath.Join(ws, "Videos", "long.mp4")
	gen = exec.Command(filepath.Join(build, "bin", "ffmpeg"), "-hide_banner", "-loglevel", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30:duration=24", "-f", "lavfi", "-i", "anoisesrc=d=24",
		"-vf", "noise=alls=30:allf=t", "-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-c:a", "aac", long)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("make the long video: %v %s", err, out)
	}
	if _, err := m.Add("Videos/long.mp4", "size", Options{Size: 10}); err != nil {
		t.Fatal(err)
	}
	select {
	case j := <-done:
		t.Logf("%-7s %-16s %-11s %4d×%-4d %8d bytes  SSIM %.4f", j.Preset, j.File, j.Encoder, j.Width, j.Height, j.Size, j.SSIM)
		if j.State != "done" || j.Size > 10_000_000 || j.Height != 720 {
			t.Errorf("24 s in 10 MB: %+v", j)
		}
	case <-ctx.Done():
		t.Fatal("timed out")
	}
	// the same preview again is the one made
	j, err := m.Add("Videos/kite.mp4", "preview", Options{})
	if err != nil || j.State != "done" {
		t.Errorf("second preview: %+v %v", j, err)
	}
}

// TestFetch: the build for this system is fetched, checked against its pin
// and unpacked; one that does not match its pin is refused.
func TestFetch(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	add := func(name string, mode int64, body string) {
		tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg})
		tw.Write([]byte(body))
	}
	add("bin/ffmpeg"+exeSuffix(), 0o755, "#!/bin/sh\n")
	add("bin/ffprobe"+exeSuffix(), 0o755, "#!/bin/sh\n")
	add("EXE-FFMPEG.json", 0o644, `{"version":"`+ffmpegVersion+`"}`)
	tw.Close()
	gz.Close()
	body := buf.Bytes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/ffmpeg-"+ffmpegVersion+"-"+plat()+".tar.gz") {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	oldBase, oldBuild := ffmpegBase, ffmpegBuilds[plat()]
	defer func() { ffmpegBase = oldBase; ffmpegBuilds[plat()] = oldBuild }()
	ffmpegBase = srv.URL + "/"
	sum := sha256.Sum256(body)

	ffmpegBuilds[plat()] = build{"00" + hex.EncodeToString(sum[1:]), int64(len(body))}
	bad := &tools{dir: t.TempDir(), log: t.Logf}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if tl, err := bad.wait(ctx); err == nil || tl.State != "failed" || !strings.Contains(tl.Error, "checksum") {
		t.Errorf("a download off its pin: %+v %v", tl, err)
	}

	ffmpegBuilds[plat()] = build{hex.EncodeToString(sum[:]), int64(len(body))}
	ts := &tools{dir: t.TempDir(), log: t.Logf}
	tl, err := ts.wait(ctx)
	if err != nil || tl.State != "ready" || tl.Source != "exe" {
		t.Fatalf("%+v %v", tl, err)
	}
	if _, err := os.Stat(tl.ffprobe); err != nil {
		t.Fatal(err)
	}
	if ents, _ := os.ReadDir(ts.dir); len(ents) != 1 {
		t.Errorf("left beside the build: %v", ents)
	}
}
