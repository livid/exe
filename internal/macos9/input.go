package macos9

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"sync"
	"time"
)

// The Macs' pointer, placed to the pixel. A VNC pointer event carries whole
// guest pixels, and QEMU turns pixel s into the tablet value
// floor(s × 32767 / width). Where the guest spreads the screen over less than
// the tablet's whole range (Tiger 10.4.11 leaves 15% unused, system.trims),
// one VNC pixel then moves the arrow more than one screen pixel: 1.18 for
// Tiger, so about 15% of the columns and rows could not be reached. Read in
// the guest with CGEventGetLocation, Tiger maps the tablet exactly as the trim
// says, to a hundredth of a pixel: tablet value 16384 lands at (512.02,
// 384.01). So the daemon places the pointer itself, in tablet values aimed at
// the middle of the pixel the viewer means, over a QMP monitor of the Mac's
// own (input.sock, beside the qmp.sock that the CD drive and tools use). The
// viewer sends plain guest pixels when the status says so (Status.Exact) and
// it asked for this in its session (vncpace.EncExactPointer). Keys go the
// same way, so that a Shift-click or a Command-drag keeps its order.

// inputSocket is the QMP monitor the daemon places the pointer and types through.
const inputSocket = "input.sock"

// tabletValue is the tablet value that puts the pointer in the middle of guest
// pixel px of size pixels, on a guest that leaves trim of the range unused.
func tabletValue(px, size int, trim float64) int {
	if size < 1 {
		return 0
	}
	v := int(math.Round(32767 * (trim/2 + (1-trim)*(float64(px)+0.5)/float64(size))))
	return max(0, min(32767, v))
}

// trimmedPixel is the whole VNC pixel the viewer used to send for guest pixel
// px: the place inside the range the guest uses, rounded. It is what a session
// falls back to while the input monitor cannot be reached.
func trimmedPixel(px, size int, trim float64) int {
	if trim == 0 {
		return px
	}
	return int(math.Round(float64(size)*trim/2 + (1-trim)*(float64(px)+0.5)))
}

// HasExactPointer: the running Mac has the input monitor, so the daemon can
// place its pointer to the pixel. A Mac started by an older daemon has not,
// until its next start.
func (m *Manager) HasExactPointer() bool {
	if m.sys.sparc {
		return false
	}
	_, err := os.Lstat(m.path(inputSocket))
	return err == nil
}

// The input monitor's one connection, shared by the viewers of this Mac. It
// is opened when first needed and again after it fails.
type qmpInput struct {
	mu   sync.Mutex
	conn net.Conn
	r    *bufio.Reader
}

func (m *Manager) inputCall(events []map[string]any) error {
	q := &m.input
	q.mu.Lock()
	defer q.mu.Unlock()
	err := q.call(m.path(inputSocket), events)
	if err != nil && !errors.Is(err, errQMPRefused) {
		// a connection left from a Mac that has since restarted: once more, anew
		err = q.call(m.path(inputSocket), events)
	}
	return err
}

// errQMPRefused: the monitor answered, with an error.
var errQMPRefused = errors.New("QMP refused the command")

func (q *qmpInput) call(sock string, events []map[string]any) error {
	if q.conn == nil {
		c, err := net.DialTimeout("unix", sock, 2*time.Second)
		if err != nil {
			return err
		}
		q.conn, q.r = c, bufio.NewReader(c)
		c.SetDeadline(time.Now().Add(3 * time.Second))
		if _, err = q.r.ReadBytes('\n'); err == nil { // the greeting
			err = q.send(map[string]any{"execute": "qmp_capabilities"})
		}
		if err != nil {
			q.drop()
			return err
		}
	}
	q.conn.SetDeadline(time.Now().Add(3 * time.Second))
	err := q.send(map[string]any{"execute": "input-send-event", "arguments": map[string]any{"events": events}})
	if err != nil && !errors.Is(err, errQMPRefused) {
		q.drop()
	}
	return err
}

// send writes one command and reads to its answer, past any event.
func (q *qmpInput) send(cmd map[string]any) error {
	b, _ := json.Marshal(cmd)
	if _, err := q.conn.Write(append(b, '\n')); err != nil {
		return err
	}
	for {
		line, err := q.r.ReadBytes('\n')
		if err != nil {
			return err
		}
		var reply struct {
			Return json.RawMessage `json:"return"`
			Error  *struct {
				Desc string `json:"desc"`
			} `json:"error"`
		}
		if json.Unmarshal(line, &reply) != nil {
			continue
		}
		if reply.Error != nil {
			return fmt.Errorf("%w: %s", errQMPRefused, reply.Error.Desc)
		}
		if reply.Return != nil {
			return nil
		}
	}
}

func (q *qmpInput) drop() {
	if q.conn != nil {
		q.conn.Close()
	}
	q.conn, q.r = nil, nil
}

// The pointer buttons as a VNC button mask has them.
var maskButtons = []struct {
	bit  uint8
	name string
}{{1, "left"}, {2, "middle"}, {4, "right"}, {8, "wheel-up"}, {16, "wheel-down"}}

// ExactInput is one viewer session's pointer and keys, which the daemon puts
// into the Mac (vncpace.Input). It keeps what the session holds down, to let
// go of it when the session ends.
type ExactInput struct {
	m       *Manager
	buttons uint8
	keys    map[uint32]bool
	failed  time.Time // when the monitor last could not be reached: VNC for a while
}

// exact: the monitor is worth trying, none of it having failed in the last seconds
func (e *ExactInput) exact() bool { return time.Since(e.failed) > 5*time.Second }

// ExactInput is a session's way in, for a Mac with a tablet; nil for one
// without (the SPARCstation).
func (m *Manager) ExactInput() *ExactInput {
	if m.sys.sparc {
		return nil
	}
	return &ExactInput{m: m, keys: map[uint32]bool{}}
}

// Pointer places the pointer on guest pixel (x, y) of a width × height screen
// with the buttons of mask. It returns a VNC pointer event to send instead
// while the input monitor cannot be reached: the whole pixel the viewer used
// to send, as near as VNC gets.
func (e *ExactInput) Pointer(mask uint8, x, y, width, height uint16) []byte {
	trim := e.m.pointerTrim()
	if e.exact() {
		events := []map[string]any{
			{"type": "abs", "data": map[string]any{"axis": "x", "value": tabletValue(int(x), int(width), trim)}},
			{"type": "abs", "data": map[string]any{"axis": "y", "value": tabletValue(int(y), int(height), trim)}},
		}
		for _, b := range maskButtons {
			if (mask^e.buttons)&b.bit != 0 {
				events = append(events, map[string]any{"type": "btn", "data": map[string]any{"down": mask&b.bit != 0, "button": b.name}})
			}
		}
		err := e.m.inputCall(events)
		if err == nil {
			e.buttons = mask
			return nil
		}
		log.Printf("%s: the input monitor: %v; the pointer goes by VNC for now", e.m.sys.name, err)
		e.failed = time.Now()
	}
	b := make([]byte, 6)
	b[0], b[1] = 5, mask
	binary.BigEndian.PutUint16(b[2:], uint16(trimmedPixel(int(x), int(width), trim)))
	binary.BigEndian.PutUint16(b[4:], uint16(trimmedPixel(int(y), int(height), trim)))
	return b
}

// Key presses or lets go of the key with QEMU's number keycode (the
// scancode of noVNC's QEMU key event). False: send the event as it came.
func (e *ExactInput) Key(down bool, keycode uint32) bool {
	if !e.exact() || keycode == 0 {
		return false
	}
	err := e.m.inputCall([]map[string]any{{"type": "key", "data": map[string]any{"down": down,
		"key": map[string]any{"type": "number", "data": keycode}}}})
	if err != nil {
		e.failed = time.Now()
		return false
	}
	if down {
		e.keys[keycode] = true
	} else {
		delete(e.keys, keycode)
	}
	return true
}

// Close lets go of the keys and buttons the session still holds, as QEMU's
// VNC server does when a viewer goes.
func (e *ExactInput) Close() {
	var events []map[string]any
	for k := range e.keys {
		events = append(events, map[string]any{"type": "key", "data": map[string]any{"down": false,
			"key": map[string]any{"type": "number", "data": k}}})
	}
	for _, b := range maskButtons {
		if e.buttons&b.bit != 0 {
			events = append(events, map[string]any{"type": "btn", "data": map[string]any{"down": false, "button": b.name}})
		}
	}
	if len(events) > 0 {
		if err := e.m.inputCall(events); err != nil {
			log.Printf("%s: letting go of a viewer's keys: %v", e.m.sys.name, err)
		}
	}
	e.keys, e.buttons = map[uint32]bool{}, 0
}

// inputArgs is the input monitor's place in a Mac's launch.
func (m *Manager) inputArgs() []string {
	return []string{"-qmp", "unix:" + m.path(inputSocket) + ",server=on,wait=off"}
}
