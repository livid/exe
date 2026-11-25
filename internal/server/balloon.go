package server

import (
	"context"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"exe/internal/vmm"
)

// The memory balloon (macOS). A VM there keeps every page its guest has
// ever touched: Apple's Virtualization framework gives nothing back by
// itself, so a guest's old file cache stays in the Mac's memory, and when
// the Mac runs short macOS compresses it or writes it to swap. While the
// Mac's memory pressure is warn or critical, the daemon asks each running
// VM to keep what its guest uses plus room, and the VM's balloon hands the
// rest back. Once the pressure has been normal for balloonCalm, every VM
// gets all its memory again; until then a lowered VM is still read, and
// raised if its guest grows. Under normal pressure no other VM is read.
//
// The room is what a guest can take at once without waiting. One that
// takes more while its VM is lowered kills nothing, but it waits: a little
// over the room, it pulls pages back out of the balloon itself (the
// device's deflate-on-OOM) at guest speed; on a Mac Studio a guest that
// took 500 MB with 256 MB of room stopped for up to 3 s. Far over it, the
// guest, which has no swap, never reaches OOM: it evicts its own programs'
// pages and reads them back, and answers nothing, not even SSH, until its
// VM gets memory back. So the room is half the guest's use, at least
// 512 MB; a lowered guest is read every balloonWatch; and one that does
// not answer gets all its memory back at once and is left alone until the
// pressure has been normal for balloonCalm, so that a guest that keeps
// growing (a build) is not squeezed again after every burst.

const (
	balloonPoll    = 5 * time.Second  // how often the Mac's pressure is read
	balloonRecheck = 30 * time.Second // how often a guest is read while it lasts
	balloonWatch   = 10 * time.Second // how often a lowered guest is read
	balloonRead    = 5 * time.Second  // a guest that takes longer does not answer
	balloonCalm    = 5 * time.Minute  // normal for this long gives the memory back
	balloonRoom    = 512 << 20        // the least room left over what a guest uses
	balloonStep    = 64 << 20         // smaller changes are not made
)

// macOS's memory pressure levels (kern.memorystatus_vm_pressure_level).
const (
	pressureNormal   = 1
	pressureWarn     = 2
	pressureCritical = 4
)

func pressureName(level int) string {
	switch level {
	case pressureNormal:
		return "normal"
	case pressureWarn:
		return "warn"
	case pressureCritical:
		return "critical"
	}
	return strconv.Itoa(level)
}

// guestMemCmd prints a Linux guest's memory, its balloon's size, and
// whether its balloon driver is bound. With the balloon's deflate-on-OOM
// feature, which Apple's device offers, the guest counts ballooned pages as
// used rather than taking them off its total, so they are counted from
// vmstat and subtracted.
const guestMemCmd = `grep -E '^(MemTotal|MemAvailable):' /proc/meminfo; grep -E '^balloon_(inflate|deflate) ' /proc/vmstat; echo "pagesize $(getconf PAGESIZE 2>/dev/null || echo 4096)"; echo "driver $(ls /sys/bus/virtio/drivers/virtio_balloon 2>/dev/null | grep -c '^virtio')"`

type guestMem struct {
	total, avail uint64 // bytes, as the guest's /proc/meminfo says
	ballooned    uint64 // bytes the balloon holds now
	counted      bool   // whether the guest's vmstat has the balloon counters
	driver       bool   // whether a balloon driver is bound to the device
}

func parseGuestMem(out string) (guestMem, bool) {
	var g guestMem
	var inflate, deflate, page uint64
	var haveTotal, haveAvail bool
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			g.total, haveTotal = n<<10, true
		case "MemAvailable:":
			g.avail, haveAvail = n<<10, true
		case "balloon_inflate":
			inflate, g.counted = n, true
		case "balloon_deflate":
			deflate = n
		case "pagesize":
			page = n
		case "driver":
			g.driver = n > 0
		}
	}
	if !haveTotal || !haveAvail || g.avail > g.total {
		return g, false
	}
	if page == 0 {
		page = 4096
	}
	if inflate > deflate {
		g.ballooned = (inflate - deflate) * page
	}
	return g, true
}

// guestUsed is the memory the guest uses, less what its balloon holds.
func guestUsed(g guestMem) uint64 {
	if used := g.total - g.avail; used > g.ballooned {
		return used - g.ballooned
	}
	return 0
}

// balloonTarget is how much of its full memory a VM is asked to keep: what
// its guest uses, the part of the VM's memory the guest never sees as its
// own (firmware, the kernel's reservations), and room of half the use, at
// least balloonRoom.
func balloonTarget(full uint64, g guestMem) uint64 {
	used := guestUsed(g)
	var hidden uint64
	if full > g.total {
		hidden = full - g.total
	}
	room := max(uint64(balloonRoom), used/2)
	return min(used+hidden+room, full) &^ (1<<20 - 1)
}

type balloonPolicy struct {
	vms      vmm.Manager
	b        vmm.Ballooner
	pressure func() (int, error)
	guest    func(context.Context, *vmm.Info) (string, error)
	now      func() time.Time

	calmSince time.Time            // when the pressure went back to normal; zero while it is up
	checked   map[string]time.Time // when each guest was last read
	lowered   map[string]bool      // VMs asked to keep less than all their memory
	spared    map[string]bool      // VMs that did not answer, left alone until the calm
	unable    map[string]bool      // VMs already said to be left alone
}

func newBalloonPolicy(vms vmm.Manager, b vmm.Ballooner) *balloonPolicy {
	return &balloonPolicy{
		vms: vms, b: b, now: time.Now,
		checked: map[string]time.Time{},
		lowered: map[string]bool{},
		spared:  map[string]bool{},
		unable:  map[string]bool{},
	}
}

func (p *balloonPolicy) tick(ctx context.Context) error {
	level, err := p.pressure()
	if err != nil {
		return err
	}
	now := p.now()
	up := level >= pressureWarn
	if up {
		p.calmSince = time.Time{}
	} else {
		if p.calmSince.IsZero() {
			p.calmSince = now
		}
		if now.Sub(p.calmSince) >= balloonCalm {
			p.release(ctx)
			return nil
		}
		if len(p.lowered) == 0 {
			return nil
		}
	}
	vms, err := p.vms.List(ctx)
	if err != nil {
		return err
	}
	for _, info := range vms {
		if info.State != "running" || info.IP == "" {
			continue
		}
		if !up && !p.lowered[info.Name] {
			continue // while it is calm only a lowered VM is watched
		}
		every := balloonRecheck
		if p.lowered[info.Name] {
			every = balloonWatch
		}
		if t, ok := p.checked[info.Name]; ok && now.Sub(t) < every {
			continue
		}
		p.checked[info.Name] = now
		p.fit(ctx, info, level, !up)
	}
	return nil
}

// release ends an episode of pressure: every lowered VM has all its memory
// again, and every VM may be read and lowered in the next one.
func (p *balloonPolicy) release(ctx context.Context) {
	for name := range p.lowered {
		info, err := p.vms.Get(ctx, name)
		if err != nil || info.State != "running" {
			delete(p.lowered, name) // a VM that stops gets all its memory at its next start
			continue
		}
		p.restore(info, fmt.Sprintf("the Mac's memory pressure has been normal for %s", balloonCalm))
	}
	clear(p.checked)
	clear(p.spared)
}

// restore gives one lowered VM all its memory again.
func (p *balloonPolicy) restore(info *vmm.Info, why string) {
	delete(p.lowered, info.Name)
	if err := p.b.SetMemoryTarget(info.Name, uint64(info.MemoryMB)<<20); err != nil {
		log.Printf("vm %s: memory balloon: %v", info.Name, err)
		return
	}
	log.Printf("vm %s: memory balloon: %s, so the VM has all its %d MB again", info.Name, why, info.MemoryMB)
}

// fit asks one running VM to keep what its guest needs now. raiseOnly is
// for the calm before a release: a guest may get more then, never less.
func (p *balloonPolicy) fit(ctx context.Context, info *vmm.Info, level int, raiseOnly bool) {
	if p.spared[info.Name] {
		return
	}
	full := uint64(info.MemoryMB) << 20
	cur, err := p.b.MemoryTarget(info.Name)
	if err != nil {
		p.leave(info.Name, err.Error())
		return
	}
	out, err := p.guest(ctx, info)
	if err != nil {
		if p.lowered[info.Name] {
			// Most likely it is short of memory and cannot even answer.
			p.spared[info.Name] = true
			p.restore(info, fmt.Sprintf("its guest does not answer (%v)", err))
		}
		return // one that was not lowered keeps what it has
	}
	g, ok := parseGuestMem(out)
	switch {
	case !ok:
		return
	case !g.driver:
		p.leave(info.Name, "its guest has no balloon driver, so the VM is left alone")
		return
	case !g.counted:
		p.leave(info.Name, "its guest does not count its balloon, so the VM is left alone")
		return
	}
	want := balloonTarget(full, g)
	if raiseOnly && want <= cur {
		return
	}
	if want+balloonStep > cur && cur+balloonStep > want {
		return
	}
	if err := p.b.SetMemoryTarget(info.Name, want); err != nil {
		log.Printf("vm %s: memory balloon: %v", info.Name, err)
		return
	}
	if want < full {
		p.lowered[info.Name] = true
	} else {
		delete(p.lowered, info.Name)
	}
	log.Printf("vm %s: memory balloon: keeps %d of its %d MB, %d MB back to the Mac (memory pressure %s, the guest uses %d MB)",
		info.Name, want>>20, info.MemoryMB, (full-want)>>20, pressureName(level), guestUsed(g)>>20)
}

// leave says once why a VM's memory is not touched.
func (p *balloonPolicy) leave(name, why string) {
	if !p.unable[name] {
		p.unable[name] = true
		log.Printf("vm %s: memory balloon: %s", name, why)
	}
}

// RunBalloon gives a VM's unused memory back to the Mac while the Mac's
// memory pressure is up (see the top of this file). It returns at once on a
// backend without a balloon, which is every one but macOS.
func (s *Server) RunBalloon(ctx context.Context) {
	b, ok := s.VMs.(vmm.Ballooner)
	if !ok {
		return
	}
	p := newBalloonPolicy(s.VMs, b)
	p.pressure = hostMemoryPressure
	p.guest = s.guestMem
	if _, err := p.pressure(); err != nil {
		log.Printf("memory balloon: off, this Mac's memory pressure cannot be read: %v", err)
		return
	}
	t := time.NewTicker(balloonPoll)
	defer t.Stop()
	failing := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		err := p.tick(ctx)
		if err != nil && !failing {
			log.Printf("memory balloon: %v", err)
		}
		failing = err != nil
	}
}

func (s *Server) guestMem(ctx context.Context, info *vmm.Info) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, balloonRead)
	defer cancel()
	out, code, err := s.vmTarget(info).Run(ctx, guestMemCmd, 4096)
	if err != nil {
		return "", err
	}
	if code != 0 {
		return "", fmt.Errorf("guest memory read exited %d", code)
	}
	return out, nil
}
