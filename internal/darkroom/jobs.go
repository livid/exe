package darkroom

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Job is one trial encode of a Workspace video, or the preview copy of
// one the browser cannot play.
type Job struct {
	ID       string    `json:"id"`
	Path     string    `json:"path"` // the original, in the Workspace
	Preset   string    `json:"preset"`
	Options  Options   `json:"options"`
	State    string    `json:"state"` // queued, running, done, failed
	Phase    string    `json:"phase,omitempty"`
	Progress float64   `json:"progress"`
	Created  time.Time `json:"created"`
	Started  time.Time `json:"started,omitzero"`
	Finished time.Time `json:"finished,omitzero"`
	Error    string    `json:"error,omitempty"`
	SrcSize  int64     `json:"srcSize"`
	SrcMod   time.Time `json:"srcMod"`
	Kept     string    `json:"kept,omitempty"` // where Keep saved it in the Workspace

	// the result
	File     string  `json:"file,omitempty"` // the trial's name, as Keep saves it
	Size     int64   `json:"size,omitempty"`
	Bitrate  int64   `json:"bitrate,omitempty"`
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	Duration float64 `json:"duration,omitempty"`
	SSIM     float64 `json:"ssim,omitempty"` // 0: not measured
	Measured float64 `json:"measured,omitempty"`
	Encoder  string  `json:"encoder,omitempty"` // ffmpeg's name of what ran
	Label    string  `json:"label,omitempty"`   // and the window's
	Hardware bool    `json:"hardware,omitempty"`
	Note     string  `json:"note,omitempty"`

	attempt int
}

// Options are what Compress… asks besides the preset.
type Options struct {
	Size     int     `json:"size,omitempty"`     // MB, for "size": 10, 25, 100
	Height   int     `json:"height,omitempty"`   // the shorter side at most; 0 is the preset's own
	NoAudio  bool    `json:"noAudio,omitempty"`  // leave the sound out
	KeepMeta bool    `json:"keepMeta,omitempty"` // keep the location, camera and dates
	Start    float64 `json:"start,omitempty"`    // seconds into the original
	End      float64 `json:"end,omitempty"`      // 0: to its end
	Software bool    `json:"software,omitempty"` // the CPU's encoder even where a GPU's runs
	Loop     string  `json:"loop,omitempty"`     // "webp" or "gif"
	// Codec is a preview's: "av1" for a browser with no H.264 (some
	// Linux builds of Chromium and Firefox), else H.264
	Codec string `json:"codec,omitempty"`
}

type preset struct {
	codec  string // h264, hevc, av1; "" for a loop
	short  int    // the shorter side at most, unless the options say
	suffix string // what the trial's name says: "kite (Web).mp4"
}

var presets = map[string]preset{
	"web":     {"h264", 1080, "Web"},
	"size":    {"h264", 1080, ""},
	"hevc":    {"hevc", 2160, "HEVC"},
	"av1":     {"av1", 1080, "AV1"},
	"loop":    {"", 480, "Loop"},
	"preview": {"h264", 2160, "Preview"},
}

var sizes = map[int]bool{10: true, 25: true, 100: true}

func (o *Options) check(p string) error {
	if p == "size" && !sizes[o.Size] {
		return errors.New("a size of 10, 25 or 100 MB")
	}
	if o.Height < 0 || o.Height > 4320 {
		return errors.New("height out of range")
	}
	if o.Start < 0 || o.End < 0 || (o.End > 0 && o.End <= o.Start) {
		return errors.New("the end comes before the start")
	}
	if p == "loop" && o.Loop != "" && o.Loop != "webp" && o.Loop != "gif" {
		return errors.New("a loop is WebP or GIF")
	}
	if o.Codec != "" && (p != "preview" || (o.Codec != "h264" && o.Codec != "av1")) {
		return errors.New("a preview is H.264 or AV1")
	}
	return nil
}

// result is what a run made
type result struct {
	file           string
	size, bitrate  int64
	width, height  int
	duration       float64
	ssim, measured float64
	enc            Encoder
	note           string
}

func (r *result) apply(j *Job) {
	j.File, j.Size, j.Bitrate = r.file, r.size, r.bitrate
	j.Width, j.Height, j.Duration = r.width, r.height, r.duration
	j.SSIM, j.Measured, j.Note = r.ssim, r.measured, r.note
	j.Encoder, j.Label, j.Hardware = r.enc.Name, r.enc.Label, r.enc.Hardware
}

// TrialName is what Keep calls the trial beside its original:
// "kite (Web).mp4", "kite (10 MB).mp4".
func TrialName(orig, presetName string, o Options) string {
	base := strings.TrimSuffix(filepath.Base(orig), filepath.Ext(orig))
	p := presets[presetName]
	tag := p.suffix
	if presetName == "size" {
		tag = fmt.Sprintf("%d MB", o.Size)
	}
	ext := ".mp4"
	if presetName == "loop" {
		ext = ".webp"
		if o.Loop == "gif" {
			ext = ".gif"
		}
	}
	return base + " (" + tag + ")" + ext
}

// plan is a run's arithmetic: what is read, at what size, for how long
type plan struct {
	src        string
	info       *Info
	start, dur float64 // the part of the original read
	w, h       int     // the output's size
	fps        float64 // the output's rate (0: the original's)
	audio      bool
	keepMeta   bool
}

// Fit scales w×h so its shorter side is at most short and its longer at
// most long (0: no limit), never enlarged, to even sides.
func Fit(w, h, short, long int) (int, int) {
	f := 1.0
	if short > 0 {
		f = math.Min(f, float64(short)/float64(min(w, h)))
	}
	if long > 0 {
		f = math.Min(f, float64(long)/float64(max(w, h)))
	}
	even := func(v float64) int { return max(2, int(math.Round(v/2))*2) }
	return even(float64(w) * f), even(float64(h) * f)
}

func (m *Manager) run(ctx context.Context, j Job, progress func(string, float64)) (*result, error) {
	t, err := m.tools.wait(ctx)
	if err != nil {
		return nil, err
	}
	src, err := m.Resolve(j.Path)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(src)
	if err != nil {
		return nil, errors.New("the original is no longer in the Workspace")
	}
	if st.Size() != j.SrcSize || !st.ModTime().Equal(j.SrcMod) {
		return nil, errors.New("the original changed after this was asked for")
	}
	inf, err := m.Probe(ctx, src)
	if err != nil {
		return nil, err
	}
	if inf.Duration <= 0 {
		return nil, errors.New("this video does not say how long it is")
	}
	if inf.Width <= 0 || inf.Height <= 0 || inf.Width*inf.Height > 8192*8192 {
		return nil, fmt.Errorf("a %d×%d picture is out of range", inf.Width, inf.Height)
	}
	o := j.Options
	p := presets[j.Preset]
	pl := plan{src: src, info: inf, start: o.Start, audio: inf.Audio != "" && !o.NoAudio, keepMeta: o.KeepMeta}
	if pl.start >= inf.Duration {
		return nil, errors.New("the start is past the end of the video")
	}
	end := inf.Duration
	if o.End > 0 && o.End < end {
		end = o.End
	}
	pl.dur = end - pl.start
	short := p.short
	if o.Height > 0 {
		short = o.Height
	}
	dir := m.trialDir(j.ID)
	os.RemoveAll(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := TrialName(j.Path, j.Preset, o)
	if j.Preset == "preview" {
		name = "preview.mp4"
	}
	out := filepath.Join(dir, name)
	unit := fmt.Sprintf("%s%s-%d", m.scope, j.ID, j.attempt)
	r := &result{file: name}
	switch j.Preset {
	case "loop":
		note := ""
		if pl.dur > 10 {
			pl.dur, note = 10, "the first 10 s"
		}
		pl.w, pl.h = Fit(inf.Width, inf.Height, short, 640)
		if err := m.loop(ctx, t, pl, o.Loop == "gif", out, unit, progress); err != nil {
			return nil, err
		}
		r.enc = Encoder{Name: "libwebp_anim", Label: "libwebp"}
		if o.Loop == "gif" {
			r.enc = Encoder{Name: "gif", Label: "GIF"}
		}
		r.note = note
	case "size":
		if err := m.fitSize(ctx, t, pl, o, short, out, unit, progress, r); err != nil {
			return nil, err
		}
	default:
		pl.w, pl.h = Fit(inf.Width, inf.Height, short, 0)
		codec := p.codec
		if j.Preset == "preview" && o.Codec == "av1" {
			codec = "av1"
		}
		encs := m.pick(ctx, codec, o.Software)
		var last error
		for i, e := range encs {
			abps := 128_000
			if j.Preset == "preview" {
				abps = 192_000
			}
			args := m.videoArgs(pl, e, rateQuality(e, j.Preset, pl), out, abps)
			last = m.ffmpeg(ctx, t, unit+strconv.Itoa(i), args, pl.dur, func(f float64) { progress("encoding", f*0.9) }, nil)
			if last == nil {
				r.enc = e
				break
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			m.log("darkroom: %s failed (%v); trying the next encoder", e.Name, last)
		}
		if last != nil {
			return nil, last
		}
	}
	outInf, err := m.Probe(ctx, out)
	if err != nil {
		return nil, fmt.Errorf("the trial does not read back: %v", err)
	}
	ost, err := os.Stat(out)
	if err != nil {
		return nil, err
	}
	r.size, r.width, r.height, r.duration = ost.Size(), outInf.Width, outInf.Height, outInf.Duration
	if r.duration > 0 {
		r.bitrate = int64(float64(r.size*8) / r.duration)
	}
	if j.Preset != "loop" && j.Preset != "preview" {
		progress("measuring", 0.9)
		pl.w, pl.h = r.width, r.height
		if s, n, err := m.ssim(ctx, t, pl, out, unit+"-ssim", func(f float64) { progress("measuring", 0.9+f*0.1) }); err == nil {
			r.ssim, r.measured = s, n
		} else if ctx.Err() == nil {
			m.log("darkroom: SSIM of %s: %v", j.Path, err)
		}
	}
	return r, nil
}

// pick is the encoders to try for a codec, best first: the GPU's, then
// the CPU's, which always runs
func (m *Manager) pick(ctx context.Context, codec string, softwareOnly bool) []Encoder {
	all := m.Encoders(ctx)[codec]
	var out []Encoder
	for _, e := range all {
		if softwareOnly && e.Hardware {
			continue
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		out = []Encoder{software[codec]}
	}
	return out
}

// rate is how an encoder is told the quality or the bit rate it aims for
type rate struct {
	args []string
}

// rateQuality is a quality target for the preset: the CPU's constant
// rate factor, NVENC's constant quality, and for the GPUs whose quality
// scales differ from vendor to vendor, a bit rate from the picture's size
func rateQuality(e Encoder, presetName string, pl plan) rate {
	preview := presetName == "preview"
	switch e.family {
	case "x264":
		crf, speed := "23", "medium"
		if preview {
			crf, speed = "16", "fast"
		}
		return rate{[]string{"-preset", speed, "-crf", crf, "-profile:v", "high"}}
	case "x265":
		return rate{[]string{"-preset", "medium", "-crf", "26", "-x265-params", "log-level=error"}}
	case "svtav1":
		if preview {
			return rate{[]string{"-preset", "8", "-crf", "24"}}
		}
		return rate{[]string{"-preset", "8", "-crf", "35"}}
	case "nvenc":
		cq := map[string]string{"h264": "25", "hevc": "28", "av1": "34"}[e.Codec]
		if preview {
			cq = map[string]string{"h264": "19", "hevc": "21", "av1": "24"}[e.Codec]
		}
		a := []string{"-preset", "p5", "-tune", "hq", "-rc", "vbr", "-cq", cq, "-b:v", "0"}
		if e.Codec == "h264" {
			a = append(a, "-profile:v", "high")
		}
		return rate{a}
	}
	fps := pl.info.FPS
	if fps <= 0 || fps > 60 {
		fps = 30
	}
	bpp := map[string]float64{"h264": 0.10, "hevc": 0.065, "av1": 0.05}[e.Codec]
	if preview {
		bpp = 0.25
	}
	return bitrate(e, int64(float64(pl.w*pl.h)*fps*bpp))
}

// bitrate aims an encoder at bps on average with room above it
func bitrate(e Encoder, bps int64) rate {
	b := strconv.FormatInt(bps, 10)
	a := []string{"-b:v", b, "-maxrate", strconv.FormatInt(bps*3/2, 10), "-bufsize", strconv.FormatInt(bps*2, 10)}
	switch e.family {
	case "nvenc":
		a = append([]string{"-preset", "p5", "-tune", "hq", "-rc", "vbr", "-multipass", "fullres"}, a...)
	case "x264":
		a = append([]string{"-preset", "medium"}, a...)
	}
	if e.Codec == "h264" && (e.family == "nvenc" || e.family == "x264" || e.family == "videotoolbox") {
		a = append(a, "-profile:v", "high")
	}
	return rate{a}
}

// filters is the picture's way from the original to the encoder: scaled
// (the original already turned upright: ffmpeg's autorotate), tone-mapped
// to SDR when it is HDR, at most 60 frames a second, and in the form the
// encoder takes
func filters(pl plan, e Encoder) string {
	vf := []string{fmt.Sprintf("scale=%d:%d:flags=lanczos", pl.w, pl.h)}
	if pl.info.HDR {
		vf = append(vf, "zscale=t=linear:npl=100", "format=gbrpf32le", "zscale=p=bt709",
			"tonemap=tonemap=hable:desat=0", "zscale=t=bt709:m=bt709:r=tv")
	}
	if pl.fps > 0 {
		vf = append(vf, fmt.Sprintf("fps=%g", pl.fps))
	}
	vf = append(vf, "setsar=1")
	if e.upload != "" {
		vf = append(vf, e.upload)
	} else {
		vf = append(vf, "format=yuv420p")
	}
	return strings.Join(vf, ",")
}

// head is the input side of a run: the device, the part of the original
func head(pl plan, e Encoder) ([]string, error) {
	in, err := input(pl.src)
	if err != nil {
		return nil, err
	}
	args := append([]string{}, e.init...)
	if pl.start > 0 {
		args = append(args, "-ss", ftoa(pl.start))
	}
	args = append(args, "-t", ftoa(pl.dur))
	return append(args, in...), nil
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'f', 3, 64) }

func (m *Manager) videoArgs(pl plan, e Encoder, rt rate, out string, abps int) []string {
	args, _ := head(pl, e)
	args = append(args, "-map", "0:v:0", "-vf", filters(pl, e), "-fpsmax", "60", "-c:v", e.Name)
	args = append(args, e.extra...)
	args = append(args, rt.args...)
	if e.Codec == "hevc" {
		args = append(args, "-tag:v", "hvc1") // what Safari asks of an HEVC mp4
	}
	return append(args, tail(pl, abps, out)...)
}

// tail is the sound, what is kept of the original's tags, and the mp4
func tail(pl plan, abps int, out string) []string {
	var args []string
	if pl.audio {
		args = append(args, "-map", "0:a:0", "-c:a", "aac", "-b:a", strconv.Itoa(abps), "-ac", "2")
	} else {
		args = append(args, "-an")
	}
	if pl.keepMeta {
		args = append(args, "-map_metadata", "0", "-movflags", "+faststart+use_metadata_tags")
	} else {
		// the phone's GPS, the camera's name and the dates stay behind
		args = append(args, "-map_metadata", "-1", "-map_metadata:s:v", "-1", "-map_metadata:s:a", "-1",
			"-movflags", "+faststart")
	}
	return append(args, "-map_chapters", "-1", "-sn", "-dn", "-f", "mp4", out)
}

// fitSize keeps the trial under its size: a quality target, as Web's,
// under a ceiling of the bit rate the size allows over the length (less
// the sound's), at the largest picture that rate carries well. An easy
// picture comes out well under the size; a hard one meets the ceiling. A
// miss is tried again with a lower ceiling, and a second miss by a GPU
// goes to x264 (NVENC will not go under a floor on grainy video).
func (m *Manager) fitSize(ctx context.Context, t Tool, pl plan, o Options, short int, out, unit string,
	progress func(string, float64), r *result) error {
	target := int64(o.Size) * 1_000_000
	budget := float64(target) * 8 * 0.95 / pl.dur
	abps := 0
	if pl.audio {
		switch {
		case budget >= 1_500_000:
			abps = 128_000
		case budget >= 600_000:
			abps = 96_000
		default:
			abps = 64_000
		}
	}
	vbps := int64(budget) - int64(abps)
	if vbps < 120_000 {
		return fmt.Errorf("%s does not fit in %d MB: trim it, or choose a larger size", clock(pl.dur), o.Size)
	}
	carry := 360
	switch {
	case vbps >= 4_500_000:
		carry = 1080
	case vbps >= 2_000_000:
		carry = 720
	case vbps >= 900_000:
		carry = 480
	}
	pl.w, pl.h = Fit(pl.info.Width, pl.info.Height, min(short, carry), 0)
	e := m.pick(ctx, "h264", o.Software)[0]
	for try := 0; ; try++ {
		args := m.videoArgs(pl, e, ceiling(rateQuality(e, "web", pl), e, vbps), out, abps)
		err := m.ffmpeg(ctx, t, unit+"-"+strconv.Itoa(try), args, pl.dur, func(f float64) { progress("encoding", f*0.9) }, nil)
		if err != nil {
			if ctx.Err() != nil || !e.Hardware {
				return err
			}
			m.log("darkroom: %s failed (%v); encoding with x264", e.Name, err)
			e = software["h264"]
			continue
		}
		st, err := os.Stat(out)
		if err != nil {
			return err
		}
		if st.Size() <= target {
			r.enc = e
			return nil
		}
		if try == 3 {
			return fmt.Errorf("could not fit this video in %d MB", o.Size)
		}
		vbps = int64(float64(vbps) * float64(target) / float64(st.Size()) * 0.92)
		if try >= 1 && e.Hardware {
			e = software["h264"]
		}
		m.log("darkroom: %d bytes over %d MB; again under %d b/s with %s", st.Size(), o.Size, vbps, e.Name)
	}
}

// ceiling holds a quality target under bps: the encoders that aim at a
// quality take a maximum rate; the ones aimed at a rate get bps itself
// when it is lower than theirs
func ceiling(rt rate, e Encoder, bps int64) rate {
	switch e.family {
	case "x264", "x265", "svtav1", "nvenc":
		return rate{append(append([]string{}, rt.args...), "-maxrate", strconv.FormatInt(bps, 10),
			"-bufsize", strconv.FormatInt(bps*2, 10))}
	}
	for i := 0; i+1 < len(rt.args); i++ {
		if rt.args[i] == "-b:v" {
			if have, err := strconv.ParseInt(rt.args[i+1], 10, 64); err == nil && have <= bps {
				return rt
			}
		}
	}
	return bitrate(e, bps*2/3)
}

// loop is an animation that plays by itself: animated WebP, or a GIF with
// a palette made for the clip
func (m *Manager) loop(ctx context.Context, t Tool, pl plan, gif bool, out, unit string, progress func(string, float64)) error {
	args, err := head(pl, Encoder{})
	if err != nil {
		return err
	}
	scale := fmt.Sprintf("scale=%d:%d:flags=lanczos", pl.w, pl.h)
	tone := ""
	if pl.info.HDR {
		tone = ",zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"
	}
	if gif {
		args = append(args, "-filter_complex",
			"[0:v:0]fps=12,"+scale+tone+",split[a][b];[a]palettegen=stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=4",
			"-loop", "0", "-f", "gif", out)
	} else {
		args = append(args, "-map", "0:v:0", "-vf", "fps=15,"+scale+tone, "-c:v", "libwebp_anim",
			"-quality", "70", "-compression_level", "4", "-loop", "0", "-an", "-f", "webp", out)
	}
	return m.ffmpeg(ctx, t, unit, args, pl.dur, func(f float64) { progress("encoding", f) }, nil)
}

var ssimLine = regexp.MustCompile(`SSIM .*All:([0-9.]+)`)

// ssim compares the trial with the original, frame by frame at the
// trial's size, over its first minute at most; it says the score and how
// many seconds it covered
func (m *Manager) ssim(ctx context.Context, t Tool, pl plan, trial, unit string, progress func(float64)) (float64, float64, error) {
	n := math.Min(pl.dur, 60)
	ref := pl
	ref.dur = n
	in, err := head(ref, Encoder{})
	if err != nil {
		return 0, 0, err
	}
	// the original's chain without its last step, at the trial's rate
	chain := fmt.Sprintf("scale=%d:%d:flags=lanczos", pl.w, pl.h)
	if pl.info.HDR {
		chain += ",zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"
	}
	if pl.info.FPS > 60.5 {
		chain += ",fps=60"
	}
	args := []string{"-protocol_whitelist", "file", "-f", "mp4", "-t", ftoa(n), "-i", trial}
	args = append(args, in...)
	args = append(args, "-lavfi", "[1:v:0]"+chain+",format=yuv420p,setsar=1[ref];[0:v:0]format=yuv420p,setsar=1[d];[d][ref]ssim=shortest=1",
		"-f", "null", "-")
	var said strings.Builder
	if err := m.ffmpeg(ctx, t, unit, args, n, progress, &said); err != nil {
		return 0, 0, err
	}
	mm := ssimLine.FindStringSubmatch(said.String())
	if mm == nil {
		return 0, 0, errors.New("ffmpeg gave no SSIM")
	}
	s, err := strconv.ParseFloat(mm[1], 64)
	return s, math.Round(n*10) / 10, err
}

// ffmpeg runs one encode, capped where it can be, telling progress how
// far through d seconds it is. said, when set, gets what ffmpeg prints
// at info level (the SSIM's line).
func (m *Manager) ffmpeg(ctx context.Context, t Tool, unit string, args []string, d float64,
	progress func(float64), said *strings.Builder) error {
	level := "error"
	if said != nil {
		level = "info"
	}
	full := append([]string{"-nostdin", "-hide_banner", "-loglevel", level, "-nostats", "-y", "-progress", "pipe:1"}, args...)
	name, full := capped(unit, t.ffmpeg, full)
	cmd := command(ctx, name, full...)
	var stderr strings.Builder
	cmd.Stderr = &limited{&stderr, 1 << 20}
	pr, pw := io.Pipe()
	cmd.Stdout = pw
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(pr)
		for sc.Scan() {
			if us, ok := strings.CutPrefix(sc.Text(), "out_time_us="); ok {
				if n, err := strconv.ParseInt(us, 10, 64); err == nil && d > 0 {
					progress(math.Max(0, math.Min(1, float64(n)/1e6/d)))
				}
			}
		}
		io.Copy(io.Discard, pr)
		close(done)
	}()
	defer func() { pw.Close(); <-done }()
	if err := cmd.Start(); err != nil {
		return err
	}
	lower(cmd)
	err := cmd.Wait()
	if said != nil {
		said.WriteString(stderr.String())
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("ffmpeg: %s", or(errLine(stderr.String()), err.Error()))
	}
	return nil
}

// limited keeps the first n bytes a program says
type limited struct {
	w *strings.Builder
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if room := l.n - l.w.Len(); room > 0 {
		l.w.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func clock(s float64) string {
	sec := int(math.Round(s))
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}
