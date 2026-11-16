package darkroom

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Encoder is one way to write a codec: a GPU's or the CPU's.
type Encoder struct {
	Name     string   `json:"name"`  // ffmpeg's: "h264_nvenc"
	Codec    string   `json:"codec"` // "h264", "hevc", "av1"
	Label    string   `json:"label"` // what the window calls it: "NVIDIA NVENC"
	Hardware bool     `json:"hardware"`
	family   string   // "nvenc", "vaapi"…: how its rate is said
	init     []string // before the input: the device it encodes on
	upload   string   // after the scale: how frames reach it
	extra    []string // after -c:v
}

// the GPU encoders worth trying, best first; a computer has one or two
var hardware = []struct {
	family, label string
	init          func() []string
	upload        string
	extra         []string
}{
	{"nvenc", "NVIDIA NVENC", nil, "", nil},
	{"videotoolbox", "Apple VideoToolbox", nil, "", []string{"-allow_sw", "0"}},
	{"qsv", "Intel Quick Sync", nil, "format=nv12", nil},
	{"amf", "AMD AMF", nil, "format=nv12", nil},
	{"vaapi", "VA-API", vaapiDevice, "format=nv12,hwupload", nil},
	{"vulkan", "Vulkan Video", func() []string {
		return []string{"-init_hw_device", "vulkan=vk", "-filter_hw_device", "vk"}
	}, "format=nv12,hwupload", nil},
	{"mf", "Media Foundation", nil, "format=nv12", []string{"-hw_encoding", "1"}},
}

var software = map[string]Encoder{
	"h264": {Name: "libx264", Codec: "h264", Label: "x264", family: "x264"},
	"hevc": {Name: "libx265", Codec: "hevc", Label: "x265", family: "x265"},
	"av1":  {Name: "libsvtav1", Codec: "av1", Label: "SVT-AV1", family: "svtav1"},
}

// vaapiDevice is the first render node, or nil when there is none
func vaapiDevice() []string {
	if runtime.GOOS != "linux" {
		return nil
	}
	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	if len(nodes) == 0 {
		return nil
	}
	return []string{"-init_hw_device", "vaapi=va:" + nodes[0], "-filter_hw_device", "va"}
}

// Encoders lists, for each codec, the encoders that run on this computer,
// the GPU's first and the CPU's last. It is found out once, by a short
// test encode with each one the build has: a build lists NVENC on a
// computer with no NVIDIA card, and a card can lack a codec (AV1 on older
// ones).
func (m *Manager) Encoders(ctx context.Context) map[string][]Encoder {
	m.encOnce.Do(func() {
		go func() {
			defer close(m.encDone)
			tctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
			defer cancel()
			t, err := m.tools.wait(tctx)
			if err != nil {
				m.encFound = map[string][]Encoder{}
				return
			}
			m.encFound = m.findEncoders(tctx, t)
		}()
	})
	select {
	case <-m.encDone:
		return m.encFound
	case <-ctx.Done():
		return nil
	}
}

// EncodersKnown is Encoders without waiting: nil while the test runs.
func (m *Manager) EncodersKnown() map[string][]Encoder {
	m.Encoders(doneCtx)
	select {
	case <-m.encDone:
		return m.encFound
	default:
		return nil
	}
}

var doneCtx = func() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}()

func (m *Manager) findEncoders(ctx context.Context, t Tool) map[string][]Encoder {
	built := m.builtEncoders(ctx, t)
	found := map[string][]Encoder{}
	for _, codec := range []string{"h264", "hevc", "av1"} {
		for _, h := range hardware {
			name := codec + "_" + h.family
			if !built[name] {
				continue
			}
			e := Encoder{Name: name, Codec: codec, Label: h.label, Hardware: true,
				family: h.family, upload: h.upload, extra: h.extra}
			if h.init != nil {
				if e.init = h.init(); e.init == nil {
					continue
				}
			}
			if err := m.tryEncoder(ctx, t, e); err != nil {
				m.log("darkroom: %s does not run here: %v", name, err)
				continue
			}
			found[codec] = append(found[codec], e)
		}
		if sw := software[codec]; built[sw.Name] {
			found[codec] = append(found[codec], sw)
		}
	}
	var says []string
	for _, codec := range []string{"h264", "hevc", "av1"} {
		for _, e := range found[codec] {
			says = append(says, e.Name)
		}
	}
	m.log("darkroom: encoders: %s", strings.Join(says, " "))
	return found
}

// builtEncoders is what this ffmpeg was built with: the build says so in
// EXE-FFMPEG.json, and a system's ffmpeg is asked.
func (m *Manager) builtEncoders(ctx context.Context, t Tool) map[string]bool {
	have := map[string]bool{}
	if t.Source == "exe" {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Dir(t.ffmpeg)), "EXE-FFMPEG.json"))
		var info struct {
			Encoders []string `json:"encoders"`
		}
		if err == nil && json.Unmarshal(b, &info) == nil {
			for _, e := range info.Encoders {
				have[e] = true
			}
			return have
		}
	}
	out, err := exec.CommandContext(ctx, t.ffmpeg, "-hide_banner", "-encoders").Output()
	if err != nil {
		return have
	}
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) >= 2 && len(f[0]) == 6 && (f[0][0] == 'V' || f[0][0] == 'A') {
			have[f[1]] = true
		}
	}
	return have
}

// tryEncoder writes three small frames with e, or says why it cannot
func (m *Manager) tryEncoder(ctx context.Context, t Tool, e Encoder) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error"}
	args = append(args, e.init...)
	args = append(args, "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=30", "-frames:v", "3")
	vf := "format=yuv420p"
	if e.upload != "" {
		vf = e.upload
	}
	args = append(args, "-vf", vf, "-c:v", e.Name)
	args = append(args, e.extra...)
	args = append(args, "-f", "null", "-")
	return m.runQuiet(ctx, t.ffmpeg, args)
}
