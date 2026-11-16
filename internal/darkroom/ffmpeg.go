// Package darkroom is the daemon's side of Darkroom, the desk's app for
// the pictures and videos in the Workspace: exe's own ffmpeg (fetched from
// exe-assets and pinned here), thumbnails, what a file is, which of the
// computer's encoders run, and the queue of trial encodes a video's
// Compress… makes.
package darkroom

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// exe's ffmpeg: FFmpeg with x264, x265, SVT-AV1, dav1d, libwebp and z.lib
// linked in, and every GPU encoder the system can have (NVENC, VAAPI,
// Vulkan, AMF, Quick Sync, Media Foundation, VideoToolbox). Built by
// deploy/ffmpeg for each system exe runs on and published on
// exe-assets.v2core.com with its source (docs/ffmpeg.md).
const ffmpegVersion = "9.0.2-exe.1"

// ffmpegBase is where the builds are; "" turns them off (EXE_FFMPEG_URL="").
var ffmpegBase = "https://exe-assets.v2core.com/ffmpeg/"

type build struct {
	sha256 string
	size   int64
}

// GOOS-GOARCH -> ffmpeg-VERSION-GOOS-GOARCH.tar.gz. A system with no
// build here uses the ffmpeg on its PATH, if it has one.
var ffmpegBuilds = map[string]build{
	"linux-arm64":   {"be0f6f0b189de0ea4ac9309d537f30d292f8af613a3bca4a5e3f395819c7a2ef", 31409524},
	"linux-amd64":   {"3ec1d03884a07615426fde07176cbfaf4b1809b4946facbf9f03e0ad4d188b41", 34465271},
	"darwin-arm64":  {"67868c577d08bd70d51f714d859513ac04d3bd77364e9e53d9e2b4a32c025f35", 29427305},
	"darwin-amd64":  {"50f07b5973678f45cecb2f9268d32e825f612508cbc67e6fd14282eb8283c2ff", 35199389},
	"windows-amd64": {"4166fb20a168aea1ea9ad45531ae20f7a7fa949be770a5d02fd5bb0158b75b65", 39781572},
}

func init() {
	if u, ok := os.LookupEnv("EXE_FFMPEG_URL"); ok {
		ffmpegBase = u
	}
}

// Tool is the ffmpeg Darkroom runs, and how it came to be there.
type Tool struct {
	State    string `json:"state"`              // "ready", "fetching", "missing", "failed"
	Source   string `json:"source,omitempty"`   // "exe" (the pinned build) or "system" (the PATH's)
	Version  string `json:"version,omitempty"`  // the build's version, or what the PATH's says
	Size     int64  `json:"size,omitempty"`     // the download's size, while fetching
	Done     int64  `json:"done,omitempty"`     // bytes fetched so far
	Error    string `json:"error,omitempty"`    // why the last fetch failed
	Platform string `json:"platform,omitempty"` // GOOS-GOARCH
	ffmpeg   string
	ffprobe  string
}

type tools struct {
	dir string // StateDir/ffmpeg: one directory a version
	log func(string, ...any)

	mu      sync.Mutex
	t       Tool
	failed  time.Time // when the last fetch failed: not again for a while
	waiters []chan struct{}
}

func plat() string { return runtime.GOOS + "-" + runtime.GOARCH }

func exeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// installed is the directory of this version's build, if it is unpacked
// and whole (EXE-FFMPEG.json is written last).
func (ts *tools) installed() (string, bool) {
	d := filepath.Join(ts.dir, ffmpegVersion)
	b, err := os.ReadFile(filepath.Join(d, "EXE-FFMPEG.json"))
	if err != nil {
		return d, false
	}
	var info struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(b, &info) != nil || info.Version != ffmpegVersion {
		return d, false
	}
	for _, p := range []string{"ffmpeg", "ffprobe"} {
		if _, err := os.Stat(filepath.Join(d, "bin", p+exeSuffix())); err != nil {
			return d, false
		}
	}
	return d, true
}

// status says where ffmpeg stands, and starts fetching it when it can be
// had and is not here yet.
func (ts *tools) status() Tool {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.settleLocked()
	return ts.t
}

func (ts *tools) settleLocked() {
	ts.t.Platform = plat()
	if ts.t.State == "ready" || ts.t.State == "fetching" {
		return
	}
	if d, ok := ts.installed(); ok {
		ts.t = Tool{State: "ready", Source: "exe", Version: ffmpegVersion, Platform: plat(),
			ffmpeg: filepath.Join(d, "bin", "ffmpeg"+exeSuffix()), ffprobe: filepath.Join(d, "bin", "ffprobe"+exeSuffix())}
		return
	}
	if b, ok := ffmpegBuilds[plat()]; ok && ffmpegBase != "" {
		if !ts.failed.IsZero() && time.Since(ts.failed) < time.Minute {
			return
		}
		ts.t = Tool{State: "fetching", Size: b.size, Platform: plat()}
		go ts.fetch(b)
		return
	}
	// no build for this system: the PATH's ffmpeg, if there is one
	ff, err1 := exec.LookPath("ffmpeg")
	fp, err2 := exec.LookPath("ffprobe")
	if err1 == nil && err2 == nil {
		ts.t = Tool{State: "ready", Source: "system", Platform: plat(), ffmpeg: ff, ffprobe: fp, Version: systemVersion(ff)}
		return
	}
	ts.t = Tool{State: "missing", Platform: plat(),
		Error: "exe has no ffmpeg build for this system yet, and none is installed"}
}

// retry lets a failed fetch start again at once (the app's Try Again).
func (ts *tools) retry() {
	ts.mu.Lock()
	ts.failed = time.Time{}
	if ts.t.State == "failed" {
		ts.t.State = ""
	}
	ts.mu.Unlock()
}

// wait blocks until ffmpeg is ready (fetching it if need be) or ctx ends.
func (ts *tools) wait(ctx context.Context) (Tool, error) {
	for {
		ts.mu.Lock()
		ts.settleLocked()
		t := ts.t
		if t.State != "fetching" {
			ts.mu.Unlock()
			if t.State == "ready" {
				return t, nil
			}
			return t, errors.New(or(t.Error, "ffmpeg is not available"))
		}
		ch := make(chan struct{})
		ts.waiters = append(ts.waiters, ch)
		ts.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return t, ctx.Err()
		}
	}
}

func systemVersion(ff string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, ff, "-hide_banner", "-version").Output()
	if err != nil {
		return ""
	}
	f := strings.Fields(string(out))
	if len(f) >= 3 && f[0] == "ffmpeg" && f[1] == "version" {
		return f[2]
	}
	return ""
}

// fetch downloads this system's build, checks it against its pin and
// unpacks it beside the others; the old versions go.
func (ts *tools) fetch(b build) {
	err := ts.fetchOnce(b)
	ts.mu.Lock()
	if err != nil {
		ts.log("darkroom: ffmpeg %s: %v", ffmpegVersion, err)
		ts.t = Tool{State: "failed", Platform: plat(), Error: err.Error()}
		ts.failed = time.Now()
	} else {
		ts.t = Tool{}
		ts.settleLocked()
	}
	for _, ch := range ts.waiters {
		close(ch)
	}
	ts.waiters = nil
	ts.mu.Unlock()
}

func (ts *tools) fetchOnce(b build) error {
	url := ffmpegBase + ffmpegVersion + "/ffmpeg-" + ffmpegVersion + "-" + plat() + ".tar.gz"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	if err := os.MkdirAll(ts.dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(ts.dir, "ffmpeg-*.tar.gz")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h, counter{ts}), io.LimitReader(resp.Body, b.size+1))
	if err != nil {
		return err
	}
	if n != b.size || hex.EncodeToString(h.Sum(nil)) != b.sha256 {
		return fmt.Errorf("the download does not match its published checksum (%d bytes)", n)
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return err
	}
	final := filepath.Join(ts.dir, ffmpegVersion)
	staging := final + ".part"
	os.RemoveAll(staging)
	if err := untarGz(tmp, staging); err != nil {
		os.RemoveAll(staging)
		return err
	}
	os.RemoveAll(final)
	if err := os.Rename(staging, final); err != nil {
		return err
	}
	// one version is kept: the one pinned
	if ents, err := os.ReadDir(ts.dir); err == nil {
		for _, e := range ents {
			if e.IsDir() && e.Name() != ffmpegVersion {
				os.RemoveAll(filepath.Join(ts.dir, e.Name()))
			}
		}
	}
	return nil
}

// counter tells the status how far the download has come
type counter struct{ ts *tools }

func (c counter) Write(p []byte) (int, error) {
	c.ts.mu.Lock()
	c.ts.t.Done += int64(len(p))
	c.ts.mu.Unlock()
	return len(p), nil
}

// untarGz unpacks regular files and directories, and nothing outside dir
func untarGz(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		name := filepath.Clean(filepath.FromSlash(hdr.Name))
		if name == "." {
			continue
		}
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unexpected path in the ffmpeg archive: %q", hdr.Name)
		}
		path := filepath.Join(dir, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(path, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return err
			}
			mode := os.FileMode(0o600)
			if hdr.Mode&0o111 != 0 {
				mode = 0o700
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			if _, err := io.Copy(f, tr); err != nil {
				f.Close()
				return err
			}
			if err := f.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected entry in the ffmpeg archive: %q", hdr.Name)
		}
	}
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}
