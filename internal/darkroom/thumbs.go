package darkroom

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// ThumbSize is the longest side of a thumbnail: a grid cell is about 120
// CSS pixels, so this is sharp at a device pixel ratio of 3.
const ThumbSize = 360

// cached is where a picture made from abs is kept, by what it is made of:
// a changed file is a new key, and the old one ages out (clean)
func (m *Manager) cached(kind, abs string, st os.FileInfo) string {
	h := sha256.Sum256([]byte(kind + "\x00" + abs + "\x00" + strconv.FormatInt(st.Size(), 10) + "\x00" +
		strconv.FormatInt(st.ModTime().UnixNano(), 10)))
	return filepath.Join(m.dir, "thumbs", hex.EncodeToString(h[:12])+".jpg")
}

// Thumb is a JPEG of the picture, or of a frame early in the video, that
// fits ThumbSize; made once and kept.
func (m *Manager) Thumb(ctx context.Context, abs string) (string, error) {
	return m.still(ctx, abs, "thumb")
}

// Full is a JPEG of a whole picture the browser cannot show (HEIC, TIFF).
func (m *Manager) Full(ctx context.Context, abs string) (string, error) {
	return m.still(ctx, abs, "full")
}

func (m *Manager) still(ctx context.Context, abs, kind string) (string, error) {
	st, err := os.Stat(abs)
	if err != nil || st.IsDir() {
		return "", os.ErrNotExist
	}
	out := m.cached(kind, abs, st)
	if _, err := os.Stat(out); err == nil {
		now := time.Now()
		os.Chtimes(out, now, now) // kept while it is asked for
		return out, nil
	}
	t, err := m.tools.wait(ctx)
	if err != nil {
		return "", err
	}
	// a few at once: a grid of five hundred asks for all of them together
	select {
	case m.thumbSem <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-m.thumbSem }()
	if _, err := os.Stat(out); err == nil {
		return out, nil
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		return "", err
	}
	in, err := input(abs)
	if err != nil {
		return "", err
	}
	vf := "format=yuvj420p"
	switch kind {
	case "thumb":
		vf = fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease:flags=lanczos,format=yuvj420p", ThumbSize, ThumbSize)
	case "tag":
		// what a model is shown: enough to read a screenshot, a few hundred KB
		// (never enlarged: an 8-pixel tile stays 8 pixels)
		vf = "scale='min(1024,iw)':'min(1024,ih)':force_original_aspect_ratio=decrease:flags=lanczos,format=yuvj420p"
	}
	var pre []string
	if KindOf(abs) == Video {
		inf, err := m.Probe(ctx, abs)
		if err != nil {
			return "", err
		}
		// a frame a little way in (the first is often black), the most
		// typical of the next few, tone-mapped if the video is HDR
		if inf.Duration > 2 {
			pre = []string{"-ss", ftoa(min(1, inf.Duration*0.1))}
		}
		tone := ""
		if inf.HDR {
			tone = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,"
		}
		vf = "thumbnail=8," + tone + vf
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	tmp := out + ".part"
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y"}
	args = append(args, pre...)
	args = append(args, in...)
	args = append(args, "-map", "0:v:0", "-frames:v", "1", "-vf", vf, "-q:v", "3", "-f", "image2", "-update", "1", tmp)
	if err := m.runQuiet(ctx, t.ffmpeg, args); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, out); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return out, nil
}
