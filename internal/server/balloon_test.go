package server

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"exe/internal/vmm"
)

const mb = 1 << 20

func TestParseGuestMem(t *testing.T) {
	// A 2048 MB Debian guest with half its memory in the balloon, as read
	// on a Mac on 2026-11-24.
	out := "MemTotal:        2023424 kB\nMemAvailable:      89088 kB\nballoon_inflate 262144\nballoon_deflate 0\npagesize 4096\ndriver 1\n"
	g, ok := parseGuestMem(out)
	if !ok {
		t.Fatal("not parsed")
	}
	if g.total != 1976*mb || g.avail != 87*mb || g.ballooned != 1024*mb || !g.counted || !g.driver {
		t.Fatalf("got %+v", g)
	}

	// The driver unloaded (its counters stay), and no getconf.
	g, ok = parseGuestMem("MemTotal: 2023424 kB\nMemAvailable: 1128448 kB\nballoon_inflate 5\nballoon_deflate 5\npagesize 4096\ndriver 0\n")
	if !ok || !g.counted || g.driver || g.ballooned != 0 {
		t.Fatalf("got %+v, %v", g, ok)
	}

	// A kernel without the counters.
	g, ok = parseGuestMem("MemTotal: 2023424 kB\nMemAvailable: 1128448 kB\npagesize 4096\ndriver 1\n")
	if !ok || g.counted {
		t.Fatalf("got %+v, %v", g, ok)
	}

	for _, bad := range []string{"", "MemTotal: 2023424 kB\n", "MemTotal: 10 kB\nMemAvailable: 20 kB\n"} {
		if _, ok := parseGuestMem(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestBalloonTarget(t *testing.T) {
	guest := func(total, used, ballooned uint64) guestMem {
		return guestMem{total: total * mb, avail: (total - used - ballooned) * mb, ballooned: ballooned * mb, counted: true, driver: true}
	}
	cases := []struct {
		name       string
		full, want uint64
		g          guestMem
	}{
		// 874 MB used of the 1976 the guest sees: + 72 hidden + 512 room.
		{"fresh", 2048, 1458, guest(1976, 874, 0)},
		// The same guest once the balloon holds the rest: the same target.
		{"ballooned", 2048, 1458, guest(1976, 874, 590)},
		// An idle guest keeps the least room.
		{"idle", 2048, 684, guest(1976, 100, 0)},
		// A busy one keeps all it has.
		{"full", 2048, 2048, guest(1976, 1600, 0)},
		// A big one keeps half its use as room.
		{"half", 8192, 4000 + 92 + 2000, guest(8100, 4000, 0)},
	}
	for _, c := range cases {
		if got := balloonTarget(c.full*mb, c.g); got != c.want*mb {
			t.Errorf("%s: target %d MB, want %d", c.name, got/mb, c.want)
		}
	}
}

// balloonVMs is a backend with a balloon whose guests meet their target at
// once: a guest's balloon holds what its target leaves out.
type balloonVMs struct {
	vmm.Manager
	vms      []*vmm.Info
	targets  map[string]uint64
	used     map[string]uint64 // MB each guest uses
	noDriver map[string]bool
	sets     []string
	reads    map[string]int
	readErr  error
}

func (f *balloonVMs) List(context.Context) ([]*vmm.Info, error) { return f.vms, nil }

func (f *balloonVMs) Get(_ context.Context, name string) (*vmm.Info, error) {
	for _, v := range f.vms {
		if v.Name == name {
			return v, nil
		}
	}
	return nil, errors.New("no such vm")
}

func (f *balloonVMs) MemoryTarget(name string) (uint64, error) { return f.targets[name], nil }

func (f *balloonVMs) SetMemoryTarget(name string, bytes uint64) error {
	f.targets[name] = bytes
	f.sets = append(f.sets, fmt.Sprintf("%s %d", name, bytes/mb))
	return nil
}

func (f *balloonVMs) guest(_ context.Context, info *vmm.Info) (string, error) {
	f.reads[info.Name]++
	if f.readErr != nil {
		return "", f.readErr
	}
	full := uint64(info.MemoryMB) * mb
	total := full - 72*mb
	ballooned := full - f.targets[info.Name]
	driver := 1
	if f.noDriver[info.Name] {
		ballooned, driver = 0, 0
	}
	avail := total - f.used[info.Name]*mb - ballooned
	return fmt.Sprintf("MemTotal: %d kB\nMemAvailable: %d kB\nballoon_inflate %d\nballoon_deflate 0\npagesize 4096\ndriver %d\n",
		total>>10, avail>>10, ballooned/4096, driver), nil
}

// policyRun drives a balloonPolicy over a balloonVMs on a clock of its own.
type policyRun struct {
	t     *testing.T
	f     *balloonVMs
	p     *balloonPolicy
	level int
	clock time.Time
	sets  []string
}

func newPolicyRun(t *testing.T, f *balloonVMs) *policyRun {
	r := &policyRun{t: t, f: f, level: pressureNormal, clock: time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)}
	r.p = newBalloonPolicy(f, f)
	r.p.guest = f.guest
	r.p.pressure = func() (int, error) { return r.level, nil }
	r.p.now = func() time.Time { return r.clock }
	return r
}

func (r *policyRun) step(d time.Duration) {
	r.t.Helper()
	r.clock = r.clock.Add(d)
	if err := r.p.tick(context.Background()); err != nil {
		r.t.Fatal(err)
	}
}

// want says which targets were set since the last want, in order.
func (r *policyRun) want(more ...string) {
	r.t.Helper()
	r.sets = append(r.sets, more...)
	if fmt.Sprint(r.f.sets) != fmt.Sprint(r.sets) {
		r.t.Fatalf("set %v, want %v", r.f.sets, r.sets)
	}
}

func (r *policyRun) reads(name string, n int) {
	r.t.Helper()
	if r.f.reads[name] != n {
		r.t.Fatalf("guest %s read %d times, want %d", name, r.f.reads[name], n)
	}
}

func TestBalloonPolicy(t *testing.T) {
	f := &balloonVMs{
		vms: []*vmm.Info{
			{Name: "a", State: "running", IP: "192.168.64.2", MemoryMB: 2048},
			{Name: "b", State: "running", IP: "192.168.64.3", MemoryMB: 2048},
			{Name: "off", State: "stopped", MemoryMB: 2048},
		},
		targets:  map[string]uint64{"a": 2048 * mb, "b": 2048 * mb, "off": 2048 * mb},
		used:     map[string]uint64{"a": 874, "b": 300},
		noDriver: map[string]bool{"b": true},
		reads:    map[string]int{},
	}
	r := newPolicyRun(t, f)

	// Under normal pressure no guest is read and nothing is asked.
	r.step(0)
	r.step(balloonPoll)
	r.reads("a", 0)
	r.want()

	// Warn: a keeps its use + hidden + room; b, whose guest has no driver,
	// and the stopped VM are left alone.
	r.level = pressureWarn
	r.step(balloonPoll)
	r.want("a 1458")
	if !r.p.unable["b"] {
		t.Fatal("b not left alone")
	}
	// A lowered guest is read again after balloonWatch, and a target that
	// moved less than balloonStep is not set again.
	r.step(balloonPoll)
	r.reads("a", 1)
	r.step(balloonWatch)
	r.reads("a", 2)
	r.want()
	// The guest needs more: the next read gives it room again.
	f.used["a"] = 1100
	r.step(balloonWatch)
	r.want("a 1722")

	// Normal again: until the release a lowered guest is still read, and
	// gets more if it needs it, never less.
	r.level = pressureNormal
	nb := f.reads["b"]
	f.used["a"] = 200
	r.step(balloonWatch)
	r.want()
	f.used["a"] = 1300
	r.step(balloonWatch)
	r.want("a 2022")
	r.reads("a", 5)
	if f.reads["b"] != nb {
		t.Fatal("b was read while it was calm; only a lowered VM is read then")
	}
	// A warn in between may lower it again, and starts the wait over.
	r.level = pressureCritical
	f.used["a"] = 200
	r.step(balloonWatch)
	r.want("a 784")
	r.level = pressureNormal
	r.step(balloonPoll)
	r.step(balloonCalm - balloonPoll)
	r.want()
	r.step(balloonPoll)
	r.want("a 2048")
	// And then nothing more.
	r.step(balloonCalm)
	r.step(balloonRecheck)
	r.want()
	r.reads("a", 7)
}

// A lowered guest that stops answering is most likely short of memory: it
// gets all its memory back at once, and is left alone until the pressure
// has been normal for balloonCalm, so a guest that keeps growing is not
// squeezed again after every burst.
func TestBalloonPolicySparesAGuestThatDidNotAnswer(t *testing.T) {
	f := &balloonVMs{
		vms:     []*vmm.Info{{Name: "a", State: "running", IP: "192.168.64.2", MemoryMB: 2048}},
		targets: map[string]uint64{"a": 2048 * mb},
		used:    map[string]uint64{"a": 874},
		reads:   map[string]int{},
	}
	r := newPolicyRun(t, f)
	r.level = pressureWarn
	r.step(0)
	r.want("a 1458")

	f.readErr = errors.New("ssh: handshake failed: i/o timeout")
	r.step(balloonWatch)
	r.want("a 2048")

	// It answers again, and is left alone for the rest of the episode,
	// through a short calm too.
	f.readErr = nil
	f.used["a"] = 300
	r.step(balloonRecheck)
	r.step(balloonRecheck)
	r.level = pressureNormal
	r.step(balloonPoll)
	r.level = pressureWarn
	r.step(balloonRecheck)
	r.want()

	// Once the pressure has been normal for balloonCalm, the next episode
	// may lower it again.
	r.level = pressureNormal
	r.step(balloonPoll)
	r.step(balloonCalm)
	r.level = pressureWarn
	r.step(balloonPoll)
	r.want("a 884")
}
