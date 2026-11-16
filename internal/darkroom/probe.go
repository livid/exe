package darkroom

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Kinds of file the library shows.
const (
	Picture = "picture"
	Video   = "video"
)

// what each extension is, and the demuxer that reads it: ffmpeg is told
// the format, never left to guess it, so a playlist or a concat script
// dressed as a video cannot make it read other files (with file as the
// only protocol besides)
var mediaExt = map[string]struct{ kind, format string }{
	".jpg": {Picture, "image2"}, ".jpeg": {Picture, "image2"}, ".png": {Picture, "image2"},
	".gif": {Picture, "gif"}, ".webp": {Picture, "webp_pipe"}, ".bmp": {Picture, "image2"},
	".tif": {Picture, "image2"}, ".tiff": {Picture, "image2"},
	".heic": {Picture, "mov"}, ".heif": {Picture, "mov"}, ".avif": {Picture, "mov"},
	".mp4": {Video, "mov"}, ".m4v": {Video, "mov"}, ".mov": {Video, "mov"}, ".3gp": {Video, "mov"},
	".webm": {Video, "matroska"}, ".mkv": {Video, "matroska"},
	".avi": {Video, "avi"}, ".mts": {Video, "mpegts"}, ".m2ts": {Video, "mpegts"}, ".ts": {Video, "mpegts"},
	".mpg": {Video, "mpeg"}, ".mpeg": {Video, "mpeg"}, ".ogv": {Video, "ogg"},
}

// KindOf says what a file is by its name: Picture, Video or "".
func KindOf(name string) string {
	return mediaExt[strings.ToLower(filepath.Ext(name))].kind
}

// BrowserShows says whether a browser draws the picture itself; the rest
// (HEIC, TIFF) get a JPEG made from them.
func BrowserShows(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".heic", ".heif", ".tif", ".tiff":
		return false
	}
	return KindOf(name) == Picture
}

// input is the arguments that open a file through the whitelists
func input(path string) ([]string, error) {
	m, ok := mediaExt[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return nil, errors.New("not a picture or a video Darkroom reads")
	}
	format := m.format
	if strings.EqualFold(filepath.Ext(path), ".webp") {
		format = webpFormat(path)
	}
	args := []string{"-protocol_whitelist", "file", "-f", format}
	if format == "image2" {
		args = append(args, "-pattern_type", "none")
	}
	return append(args, "-i", path), nil
}

// webpFormat reads a WebP's header: an animation has a VP8X chunk first
// with its animation flag set, and only webp_anim reads it; a still is
// webp_pipe's
func webpFormat(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "webp_pipe"
	}
	defer f.Close()
	b := make([]byte, 21)
	if _, err := io.ReadFull(f, b); err == nil && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP" &&
		string(b[12:16]) == "VP8X" && b[20]&0x02 != 0 {
		return "webp_anim"
	}
	return "webp_pipe"
}

// Info is what ffprobe says about a file, for its Get Info and for the
// encoder's arithmetic.
type Info struct {
	Kind     string  `json:"kind"`
	Format   string  `json:"format"`
	Duration float64 `json:"duration,omitempty"` // seconds
	Bitrate  int64   `json:"bitrate,omitempty"`  // bits a second, the whole file
	Width    int     `json:"width,omitempty"`    // as shown, rotation applied
	Height   int     `json:"height,omitempty"`
	Codec    string  `json:"codec,omitempty"`
	Profile  string  `json:"profile,omitempty"`
	FPS      float64 `json:"fps,omitempty"`
	Rotation int     `json:"rotation,omitempty"` // degrees the stored picture turns to be shown
	HDR      bool    `json:"hdr,omitempty"`      // PQ or HLG
	Bits     int     `json:"bits,omitempty"`     // bits a sample
	Audio    string  `json:"audio,omitempty"`    // the first sound's codec
	Channels int     `json:"channels,omitempty"`
	Location bool    `json:"location,omitempty"` // the file says where it was made
	Made     string  `json:"made,omitempty"`     // the file's own creation time, as written
	Camera   string  `json:"camera,omitempty"`   // make and model, when written
}

// Probe reads a file's streams.
func (m *Manager) Probe(ctx context.Context, path string) (*Info, error) {
	t, err := m.tools.wait(ctx)
	if err != nil {
		return nil, err
	}
	in, err := input(path)
	if err != nil {
		return nil, err
	}
	// ffprobe takes the input as its last argument, not after -i
	args := []string{"-v", "error", "-of", "json", "-show_format", "-show_streams"}
	args = append(args, in[:len(in)-2]...)
	args = append(args, path)
	var stdout, stderr bytes.Buffer
	cmd := command(ctx, t.ffprobe, args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffprobe: %s", or(errLine(stderr.String()), err.Error()))
	}
	return parseProbe(stdout.Bytes(), KindOf(path))
}

func parseProbe(b []byte, kind string) (*Info, error) {
	var doc struct {
		Format struct {
			Name     string            `json:"format_name"`
			Duration string            `json:"duration"`
			Bitrate  string            `json:"bit_rate"`
			Tags     map[string]string `json:"tags"`
		} `json:"format"`
		Streams []struct {
			Type        string            `json:"codec_type"`
			Codec       string            `json:"codec_name"`
			Profile     string            `json:"profile"`
			Width       int               `json:"width"`
			Height      int               `json:"height"`
			PixFmt      string            `json:"pix_fmt"`
			Bits        string            `json:"bits_per_raw_sample"`
			Transfer    string            `json:"color_transfer"`
			Rate        string            `json:"avg_frame_rate"`
			Duration    string            `json:"duration"`
			Channels    int               `json:"channels"`
			Tags        map[string]string `json:"tags"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
			SideData []struct {
				Rotation *float64 `json:"rotation"`
			} `json:"side_data_list"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, fmt.Errorf("ffprobe: %w", err)
	}
	inf := &Info{Kind: kind, Format: doc.Format.Name}
	inf.Duration, _ = strconv.ParseFloat(doc.Format.Duration, 64)
	inf.Bitrate, _ = strconv.ParseInt(doc.Format.Bitrate, 10, 64)
	tags := map[string]string{}
	for k, v := range doc.Format.Tags {
		tags[strings.ToLower(k)] = v
	}
	for _, st := range doc.Streams {
		switch {
		case st.Type == "audio" && inf.Audio == "":
			inf.Audio, inf.Channels = st.Codec, st.Channels
		case st.Type == "video" && st.Disposition.AttachedPic == 0 && inf.Codec == "":
			inf.Codec, inf.Profile = st.Codec, st.Profile
			inf.Width, inf.Height = st.Width, st.Height
			inf.HDR = st.Transfer == "smpte2084" || st.Transfer == "arib-std-b67"
			inf.Bits, _ = strconv.Atoi(st.Bits)
			if inf.Bits == 0 && (strings.Contains(st.PixFmt, "10") || strings.Contains(st.PixFmt, "p010")) {
				inf.Bits = 10
			}
			for _, sd := range st.SideData {
				if sd.Rotation != nil {
					// ffprobe's rotation turns the picture counter-clockwise;
					// what is shown is the picture turned the other way
					inf.Rotation = (-int(math.Round(*sd.Rotation))%360 + 360) % 360
				}
			}
			if n, d, ok := strings.Cut(st.Rate, "/"); ok {
				nf, _ := strconv.ParseFloat(n, 64)
				df, _ := strconv.ParseFloat(d, 64)
				if df > 0 {
					inf.FPS = math.Round(nf/df*1000) / 1000
				}
			}
			if inf.Duration == 0 {
				inf.Duration, _ = strconv.ParseFloat(st.Duration, 64)
			}
			for k, v := range st.Tags {
				if _, ok := tags[strings.ToLower(k)]; !ok {
					tags[strings.ToLower(k)] = v
				}
			}
		}
	}
	if inf.Rotation == 90 || inf.Rotation == 270 {
		inf.Width, inf.Height = inf.Height, inf.Width
	}
	// a picture's "duration" is one frame's, which says nothing
	if kind == Picture {
		inf.Duration, inf.Bitrate, inf.FPS = 0, 0, 0
	}
	for k := range tags {
		if strings.Contains(k, "location") || strings.HasPrefix(k, "gps") {
			inf.Location = true
		}
	}
	inf.Made = or(tags["com.apple.quicktime.creationdate"], tags["creation_time"])
	cam := strings.TrimSpace(tags["com.apple.quicktime.make"] + " " + tags["com.apple.quicktime.model"])
	inf.Camera = or(cam, strings.TrimSpace(tags["make"]+" "+tags["model"]))
	if inf.Codec == "" {
		return nil, errors.New("no picture in this file")
	}
	return inf, nil
}

// errLine is what ffmpeg's errors say, in a line: the last two distinct
// lines that name a cause. ffmpeg closes every failed run with the same
// trailers ("Conversion failed", "Error while opening encoder"…), which as
// the last line would hide the one that matters.
func errLine(s string) string {
	var lines []string
	var last string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "MESA:") || strings.HasPrefix(l, "TU:") || strings.HasPrefix(l, "Svt[info]") {
			continue
		}
		last = l
		if trailer(l) || (len(lines) > 0 && lines[len(lines)-1] == l) {
			continue
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return last
	}
	if len(lines) > 2 {
		lines = lines[len(lines)-2:]
	}
	return strings.Join(lines, "; ")
}

func trailer(l string) bool {
	for _, t := range []string{"Nothing was written into output file", "Error while filtering",
		"Error while opening encoder", "Conversion failed", "Error parsing global options",
		"Error opening output file", "Error opening output files"} {
		if strings.Contains(l, t) {
			return true
		}
	}
	return false
}
