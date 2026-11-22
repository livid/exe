package macos9

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Every pixel of Tiger's screen is reached, in the middle: CGEventGetLocation in the guest puts
// tablet value v at (v - 0.075×32767) × width / (0.85×32767). Through VNC's whole pixels column
// 512 could not be, the nearest landing at 511.97 and 513.16.
func TestTabletValuesReachEveryPixel(t *testing.T) {
	land := func(v, size int, trim float64) float64 {
		return (float64(v) - trim/2*32767) * float64(size) / ((1 - trim) * 32767)
	}
	for _, trim := range []float64{0, 0.15} {
		for _, size := range []int{640, 768, 800, 1024} {
			for px := 0; px < size; px++ {
				if got := land(tabletValue(px, size, trim), size, trim); got < float64(px)+0.4 || got > float64(px)+0.6 {
					t.Fatalf("trim %v, size %d: pixel %d lands at %.3f", trim, size, px, got)
				}
			}
		}
	}
	if v := tabletValue(512, 1024, 0.15); v != 16397 {
		t.Errorf("column 512 of Tiger's 1024 is tablet value %d, want 16397", v)
	}
	// VNC's way, which the daemon falls back to: s = 512 is tablet value 16383, short of 512
	if s := trimmedPixel(512, 1024, 0.15); s != 512 || land(s*32767/1024, 1024, 0.15) >= 512 {
		t.Errorf("the VNC way puts column 512 at s = %d", s)
	}
	if tabletValue(-5, 1024, 0) != 0 || tabletValue(5000, 1024, 0) != 32767 {
		t.Error("tablet values beyond the range")
	}
}

// fakeMonitor is a QMP monitor on a socket that keeps the input events it is sent.
type fakeMonitor struct {
	l      net.Listener
	events chan []map[string]any
	conns  chan net.Conn
}

// stop is the monitor's QEMU ending: its socket and its connections go.
func (f *fakeMonitor) stop() {
	f.l.Close()
	for {
		select {
		case c := <-f.conns:
			c.Close()
		default:
			return
		}
	}
}

func newFakeMonitor(t *testing.T, sock string) *fakeMonitor {
	t.Helper()
	l, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeMonitor{l: l, events: make(chan []map[string]any, 64), conns: make(chan net.Conn, 16)}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			f.conns <- c
			go func() {
				defer c.Close()
				c.Write([]byte(`{"QMP": {"version": {}, "capabilities": []}}` + "\n"))
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadBytes('\n')
					if err != nil {
						return
					}
					var cmd struct {
						Execute   string `json:"execute"`
						Arguments struct {
							Events []map[string]any `json:"events"`
						} `json:"arguments"`
					}
					json.Unmarshal(line, &cmd)
					if cmd.Execute == "input-send-event" {
						f.events <- cmd.Arguments.Events
					}
					c.Write([]byte(`{"event": "SOMETHING", "data": {}}` + "\n" + `{"return": {}}` + "\n"))
				}
			}()
		}
	}()
	t.Cleanup(func() { l.Close() })
	return f
}

func (f *fakeMonitor) next(t *testing.T) string {
	t.Helper()
	select {
	case ev := <-f.events:
		b, _ := json.Marshal(ev)
		return string(b)
	case <-time.After(3 * time.Second):
		t.Fatal("nothing reached the monitor")
		return ""
	}
}

// A session places the pointer in tablet values with the trim the Mac keeps, presses and lets
// go of buttons with it, types by keycode, and lets go of what it holds when it ends. Without
// the monitor it falls back to VNC's whole pixels, as the viewer used to send them.
func TestExactInputPlacesThePointerOverTheMonitor(t *testing.T) {
	root, err := os.MkdirTemp("", "exe-input-") // a socket path short enough for AF_UNIX
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	m := NewMacOSX(root, t.TempDir())
	if err := m.SetPointerTrim(0.15); err != nil {
		t.Fatal(err)
	}

	// no monitor yet: VNC, with the trim applied
	e := m.ExactInput()
	if m.HasExactPointer() {
		t.Fatal("exact without a monitor")
	}
	b := e.Pointer(0, 512, 384, 1024, 768)
	if len(b) != 6 || b[0] != 5 || binary.BigEndian.Uint16(b[2:]) != 512 || binary.BigEndian.Uint16(b[4:]) != 384 {
		t.Fatalf("the fallback event %v", b)
	}
	if e.Key(true, 0x2a) {
		t.Fatal("a key taken while the monitor is out of reach")
	}

	f := newFakeMonitor(t, filepath.Join(root, "input.sock"))
	if !m.HasExactPointer() {
		t.Fatal("not exact with a monitor")
	}
	e = m.ExactInput()
	if b := e.Pointer(0, 512, 384, 1024, 768); b != nil {
		t.Fatalf("sent by VNC: %v", b)
	}
	if got := f.next(t); got != `[{"data":{"axis":"x","value":16397},"type":"abs"},{"data":{"axis":"y","value":16402},"type":"abs"}]` {
		t.Errorf("placed by %s", got)
	}
	e.Pointer(1, 512, 384, 1024, 768)
	if got := f.next(t); !strings.Contains(got, `{"data":{"button":"left","down":true},"type":"btn"}`) {
		t.Errorf("pressed by %s", got)
	}
	if !e.Key(true, 0x2a) {
		t.Fatal("the key went by VNC")
	}
	if got := f.next(t); got != `[{"data":{"down":true,"key":{"data":42,"type":"number"}},"type":"key"}]` {
		t.Errorf("typed by %s", got)
	}
	e.Close()
	got := f.next(t)
	if !strings.Contains(got, `"down":false,"key":{"data":42`) || !strings.Contains(got, `{"data":{"button":"left","down":false},"type":"btn"}`) {
		t.Errorf("let go by %s", got)
	}

	// the Mac starts again: a new monitor, and the session finds it
	f.stop()
	os.Remove(filepath.Join(root, "input.sock"))
	f = newFakeMonitor(t, filepath.Join(root, "input.sock"))
	e = m.ExactInput()
	if b := e.Pointer(0, 0, 0, 1024, 768); b != nil {
		t.Fatalf("after a restart, sent by VNC: %v", b)
	}
	f.next(t)

	// the SPARCstation has no such way in
	if NewSolaris(t.TempDir()).ExactInput() != nil {
		t.Error("an exact pointer for a mouse that moves by steps")
	}
}
