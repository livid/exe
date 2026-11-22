package macos9

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Solaris 9 on a Sun SPARCstation 5, emulated in software: QEMU's sun4m board
// (SS-5) with 256 MB, its most, a TCX display at 1024×768 in 256 colours, the
// on-board Lance Ethernet, and the ESP SCSI bus with the hard disk at target 0
// and the CD drive at target 2. The firmware is QEMU's own OpenBIOS for
// SPARC32, which boots the disk by itself; Sun's OpenBoot PROM, which the
// image's bundle also carries (ss5.bin), stops at "ok" and is never used.
//
// The disk comes installed: UTM's "Sun Solaris 9" from its gallery
// (github.com/utmapp/vm-downloads, release sun-solaris-9), a zip of a UTM
// bundle whose Images/disk-0.qcow2 holds the system (/ on c0t0d0s0, /usr on
// s6 and /export/home on s7, with 5.9 GB free), CDE, and root with no
// password. Setup downloads it, checks it, and unpacks that one file as the
// SPARCstation's hard disk; the bundle's other files stay in the zip.
//
// Its keyboard and mouse are Sun's, on the serial controller. The mouse
// moves by steps (QEMU has no absolute pointer for this board), and the
// viewer puts the arrow where the browser's pointer is: it homes the arrow
// in a corner and moves it from there in steps the guest does not
// accelerate (core/rfb.js, relativeMotion). `init 5` in the guest turns the
// machine off, and the emulator ends, as when a Mac shuts down; QEMU's power
// button does nothing to it.
var solaris = &system{
	name: "Solaris", version: "9", process: "exe-solaris", noun: "SPARCstation",
	mediaURL:      "https://github.com/utmapp/vm-downloads/releases/download/sun-solaris-9/sun-solaris-9-utm.zip",
	mediaSHA1:     "4e7e414fa3fdfcf13e7bab9107872b0d4af1147d",
	mediaSize:     457514772,
	media:         "sun-solaris-9-utm.zip",
	downloading:   "Downloading the 436 MiB Solaris 9 disk image from UTM’s gallery on GitHub…",
	maxCD:         9 << 30,
	disk:          "solaris.qcow2",
	diskEntry:     "Sun Solaris 9.utm/Images/disk-0.qcow2",
	diskEntrySize: 1644560384,
	diskReady:     "Your 8 GB hard disk is saved on this computer.",
	diskStep:      "Unpack the hard disk",
	lastStep:      "Log in to Solaris",
	shutDown:      "Shut down Solaris first: type init 5 as root in a terminal.",
	setup:         2 * time.Hour,
	// Solaris answers both from the start, for accounts other than root.
	forwards: []forward{{"ssh", 22}, {"telnet", 23}},
	ethernet: "08:00:20:05:09:00", // Sun's own prefix, as a SPARCstation's
	sparc:    true,
	emulator: "qemu-system-sparc",
	checking: "Checking for a SPARC emulator…",
	ready:    "SPARC emulator ready.",
	starting: "Starting your SPARCstation 5…",
	cdDrive:  "scsi0-cd2",
	cdLocked: "Solaris holds this CD. Eject it in Solaris first (eject cdrom in a terminal). Leave /cdrom and close programs using it before Force eject; a restart of Solaris may be needed.",
}

// NewSolaris is the SPARCstation that runs Solaris 9. Its runtime is its
// own, in its root: the Macs' is exe's PowerPC emulator, which has no SPARC.
func NewSolaris(root string) *Manager { return newManager(solaris, root, root) }

// The runtime where the system has no QEMU for SPARC, from Ubuntu's
// packages, with the libraries QEMU needs that a desktop may lack.
var sparcPackages = []string{"qemu-system-sparc", "qemu-system-common", "qemu-system-data", "qemu-utils",
	"libfdt1", "libslirp0", "liburing2", "libpmem1", "libndctl6", "libdaxctl1", "librdmacm1t64", "libibverbs1"}

// ensureSparcRuntime: a runtime here that works, else the system's QEMU,
// else Ubuntu's packages unpacked. exe has no SPARC build of its emulator.
func (m *Manager) ensureSparcRuntime(ctx context.Context) error {
	dir := m.runtimePath("runtime")
	if _, err := os.Stat(dir); err == nil {
		if validateSparcRuntime(ctx, dir) == nil {
			return nil
		}
	} else if os.IsNotExist(err) && m.command(ctx, m.sys.emulator, "--version") == nil && m.command(ctx, "qemu-img", "--version") == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return errors.New("Install QEMU for SPARC (qemu-system-sparc and qemu-img) on this computer, then Continue. On macOS: brew install qemu.")
	case "windows":
		return errors.New("Install QEMU for Windows from qemu.org and add its folder to PATH, so that qemu-system-sparc and qemu-img run, then Continue.")
	case "linux":
	default:
		return errors.New("Install QEMU for SPARC (qemu-system-sparc and qemu-img) on this computer, then Continue.")
	}
	release, _ := os.ReadFile("/etc/os-release")
	if !strings.Contains(string(release), "ID=ubuntu") || !strings.Contains(string(release), "VERSION_ID=\"24.04\"") {
		return errors.New("Install QEMU for SPARC (qemu-system-sparc and qemu-img) on this computer, then Continue. Automatic emulator setup supports Ubuntu 24.04.")
	}
	return m.unpackPackages(ctx, sparcPackages, validateSparcRuntime)
}

// validateSparcRuntime starts the machine the SPARCstation is, paused and
// without a disk: it needs the board, OpenBIOS and the TCX display's ROM.
func validateSparcRuntime(ctx context.Context, dir string) error {
	for _, name := range []string{"usr/bin/" + exeName("qemu-system-sparc"), "usr/bin/" + exeName("qemu-img"), "usr/share/qemu/openbios-sparc32", "usr/share/qemu/QEMU,tcx.bin"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("Incomplete emulator component: %s", name)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if out, err := runtimeCommand(ctx, dir, "usr/bin/"+exeName("qemu-img"), "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("qemu-img: %w: %.2000s", err, out)
	}
	args := []string{"-L", filepath.Join(dir, "usr/share/qemu"), "-M", "SS-5", "-m", "32", "-display", "none", "-nic", "none", "-S"}
	bin := filepath.Join(dir, "usr/bin", exeName("qemu-system-sparc"))
	if runtime.GOOS == "windows" {
		return probeOverSocket(ctx, bin, args, runtimeEnv(dir))
	}
	cmd := runtimeCommand(ctx, dir, "usr/bin/"+exeName("qemu-system-sparc"), append(args, "-qmp", "stdio")...)
	cmd.Stdin = strings.NewReader("{\"execute\":\"qmp_capabilities\"}\n{\"execute\":\"quit\"}\n")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("Emulator startup check: %w: %.2000s", err, out)
	}
	return nil
}

// prepareImage is setup for a system whose disk comes installed: download
// and check the zip, unpack its disk, and start the machine from it.
func (m *Manager) prepareImage(ctx context.Context) error {
	installed := m.installed()
	disk := m.path(m.sys.disk)
	if !installed {
		m.step(1, "working", m.sys.downloading)
		if err := m.download(ctx); err != nil {
			return err
		}
		m.step(1, "done", "Disk image downloaded.")
		m.step(2, "done", "The disk image matches its published checksum.")
		if !exists(disk) {
			if err := m.unpackDisk(ctx); err != nil {
				return err
			}
		}
		if err := os.WriteFile(m.path("installed.json"), []byte("{\"version\":\""+m.sys.version+"\"}\n"), 0600); err != nil {
			return err
		}
	} else {
		m.step(1, "done", "Using your saved hard disk.")
		m.step(2, "done", "No download needed.")
		if !exists(disk) {
			return errors.New("The " + m.noun() + "’s disk is missing. Restore " + m.sys.disk + " from a backup, or delete installed.json beside it to start again from a fresh copy of " + m.sys.name + ".")
		}
	}
	m.step(3, "done", m.sys.diskReady)
	m.step(4, "working", m.sys.starting)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := m.launch(ctx, false); err != nil {
		return err
	}
	m.step(4, "done", m.noun()+" display connected. "+m.sys.name+" takes about two minutes to start.")
	m.step(5, "done", "Log in as root. It has no password.")
	return nil
}

// unpackDisk takes the disk out of the downloaded zip, checks it, and puts it
// in place. Only that file is read, by its name and size; the zip's own
// checksum of it is checked as it is read, and qemu-img checks the result.
func (m *Manager) unpackDisk(ctx context.Context) error {
	z, err := zip.OpenReader(m.path("media/" + m.sys.media))
	if err != nil {
		return err
	}
	defer z.Close()
	var entry *zip.File
	for _, f := range z.File {
		if f.Name == m.sys.diskEntry && f.UncompressedSize64 == uint64(m.sys.diskEntrySize) {
			entry = f
		}
	}
	if entry == nil {
		return errors.New("The disk image has no " + m.sys.diskEntry + ". Delete " + m.sys.media + " in media/ and Continue to download it again.")
	}
	r, err := entry.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	disk := m.path(m.sys.disk)
	tmp := disk + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	m.step(3, "working", "Unpacking the hard disk…")
	var count int64
	last := time.Now()
	buf := make([]byte, 1<<20)
	for {
		if err = ctx.Err(); err != nil {
			f.Close()
			return err
		}
		n, e := r.Read(buf)
		if n > 0 {
			if count += int64(n); count > m.sys.diskEntrySize {
				f.Close()
				return errors.New("The hard disk in the image is larger than expected.")
			}
			if _, err = f.Write(buf[:n]); err != nil {
				f.Close()
				return err
			}
			if time.Since(last) > 2*time.Second {
				m.step(3, "working", fmt.Sprintf("Unpacking the hard disk… %d%%", count*100/m.sys.diskEntrySize))
				last = time.Now()
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			f.Close()
			return fmt.Errorf("Unpacking the hard disk: %w", e)
		}
	}
	if err = f.Close(); err != nil {
		return err
	}
	if count != m.sys.diskEntrySize {
		return errors.New("The hard disk in the image is shorter than expected.")
	}
	m.step(3, "working", "Checking the hard disk…")
	if err = m.command(ctx, m.binary("qemu-img"), "check", "-f", "qcow2", tmp); err != nil {
		return err
	}
	return os.Rename(tmp, disk)
}

// sparcLaunchArgs is the SPARCstation 5 (see solaris above). Solaris keeps
// universal time in the machine's clock. Its console and the OpenBIOS
// prompt are on the screen; the serial port's output goes to serial.log.
func (m *Manager) sparcLaunchArgs() []string {
	esc := func(s string) string { return strings.ReplaceAll(s, ",", ",,") }
	args := []string{"-name", m.sys.process}
	if dir := m.runtimePath("runtime/usr/share/qemu"); exists(dir) {
		args = append(args, "-L", dir)
	}
	return append(args, "-M", "SS-5", "-m", "256", "-g", "1024x768x8",
		"-drive", "file="+esc(m.path(m.sys.disk))+",if=scsi,bus=0,unit=0,format=qcow2,media=disk",
		"-drive", "if=scsi,bus=0,unit=2,media=cdrom",
		"-boot", "c", "-rtc", "base=utc",
		"-nic", "user,model=lance,mac="+m.sys.ethernet+",ipv6=off"+m.hostForwards(),
		"-display", "none", "-vnc", "unix:"+m.path("vnc.sock"), "-qmp", "unix:"+m.path("qmp.sock")+",server=on,wait=off",
		"-monitor", "none", "-serial", "file:"+m.path("serial.log"), "-pidfile", m.path("qemu.pid"), "-daemonize")
}
