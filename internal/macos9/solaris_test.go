package macos9

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The Solaris app's machine is a SPARCstation 5 of its own: QEMU's SS-5
// board with OpenBIOS (never Sun's PROM from the image's bundle), the disk
// at SCSI target 0, one CD drive, the on-board Lance with Sun's prefix and
// the two forwards, and none of the Macs' parts.
func TestSolarisIsASPARCstationOfItsOwn(t *testing.T) {
	root := t.TempDir()
	m := NewSolaris(root)
	if m.runtimeRoot != root {
		t.Fatalf("runtime in %q: the Macs' runtime has no SPARC, Solaris's is its own", m.runtimeRoot)
	}
	ports, err := m.pickPorts(false)
	if err != nil {
		t.Fatal(err)
	}
	m.ports = ports
	args := m.launchArgs(false)
	if !equalArgs(m.launchArgs(true), args) {
		t.Error("an installer boot of a machine that has no installer")
	}
	pairs := argPairs(args)
	for flag, want := range map[string]string{
		"-M": "SS-5", "-m": "256", "-g": "1024x768x8", "-name": "exe-solaris", "-boot": "c", "-rtc": "base=utc",
		"-vnc": "unix:" + filepath.Join(root, "vnc.sock"),
		"-qmp": "unix:" + filepath.Join(root, "qmp.sock") + ",server=on,wait=off",
	} {
		if len(pairs[flag]) != 1 || pairs[flag][0] != want {
			t.Errorf("%s is %q, want %q", flag, pairs[flag], want)
		}
	}
	drives := pairs["-drive"]
	if len(drives) != 2 || drives[0] != "file="+filepath.Join(root, "solaris.qcow2")+",if=scsi,bus=0,unit=0,format=qcow2,media=disk" ||
		drives[1] != "if=scsi,bus=0,unit=2,media=cdrom" {
		t.Errorf("drives %q", drives)
	}
	if m.sys.cdDrive != "scsi0-cd2" {
		t.Errorf("the CD drive is %q, the name QEMU gives target 2", m.sys.cdDrive)
	}
	nic := pairs["-nic"]
	if len(nic) != 1 || !strings.HasPrefix(nic[0], "user,model=lance,mac=08:00:20:") ||
		!strings.Contains(nic[0], ",hostfwd=tcp:127.0.0.1:") || strings.Count(nic[0], "hostfwd") != 2 ||
		!strings.Contains(nic[0], "-:22") || !strings.Contains(nic[0], "-:23") {
		t.Errorf("network %q", nic)
	}
	joined := " " + strings.Join(args, " ") + " "
	for _, part := range []string{"ss5.bin", "-bios", "usb", "mac99", "qemu-system-ppc", "nvramrc", "screamer", "qegl", "-cdrom"} {
		if strings.Contains(joined, part) {
			t.Errorf("launch has %q: %s", part, joined)
		}
	}
}

func equalArgs(a, b []string) bool {
	return strings.Join(a, "\x00") == strings.Join(b, "\x00")
}

// What setup and status say is about a SPARCstation and its disk image, not a
// Mac and its installer.
func TestSolarisSaysWhatItIs(t *testing.T) {
	m := NewSolaris(t.TempDir())
	var titles []string
	for _, s := range m.Status().Steps {
		titles = append(titles, s.Title)
	}
	if got, want := strings.Join(titles, "|"), "Prepare the emulator|Download Solaris|Verify the download|Unpack the hard disk|Start the SPARCstation|Log in to Solaris"; got != want {
		t.Errorf("steps %q, want %q", got, want)
	}
	if s := m.Status(); s.Message != "Your SPARCstation will be set up on this computer." {
		t.Errorf("message %q", s.Message)
	}
	writeFixture(t, m.path("installed.json"), "{}", 0600)
	if s := m.Status(); s.Phase != "stopped" || s.Message != "Your SPARCstation is shut down. Start it whenever you like." {
		t.Errorf("an installed, stopped SPARCstation: %q %q", s.Phase, s.Message)
	}
	if m.mediaNoun() != "disk image" || NewMacOSX(t.TempDir(), t.TempDir()).mediaNoun() != "installer" {
		t.Error("the download's name")
	}
	if err := m.errCDLocked(); err == ErrCDLocked || !strings.Contains(err.Error(), "eject cdrom") {
		t.Errorf("a locked CD: %v", err)
	}
	if !errors.Is(m.errCDLocked(), ErrCDLocked) {
		t.Error("Solaris's locked CD is not ErrCDLocked to the server")
	}
}

// Setup downloads the zip, checks it, and takes out the one file that is the
// hard disk, by its name and size, checked by qemu-img; a zip without it, or
// with it at another size, gives no disk.
func TestSolarisDiskComesOutOfTheZip(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX runtime fixture")
	}
	disk := bytes.Repeat([]byte("QFI\xfb solaris 9 "), 50000)
	zipped := func(entry string, data []byte) []byte {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		for name, b := range map[string][]byte{entry: data, "Sun Solaris 9.utm/Images/ss5.bin": []byte("Sun's PROM"), "Sun Solaris 9.utm/config.plist": []byte("<plist/>")} {
			w, err := z.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			w.Write(b)
		}
		if err := z.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	for _, c := range []struct {
		name  string
		entry string
		data  []byte
		ok    bool
	}{
		{"the disk", solaris.diskEntry, disk, true},
		{"another file", "Sun Solaris 9.utm/Images/disk-1.qcow2", disk, false},
		{"the disk at another size", solaris.diskEntry, disk[:len(disk)-1], false},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := zipped(c.entry, c.data)
			sum := sha1.Sum(data)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.ServeContent(w, r, "solaris.zip", time.Time{}, bytes.NewReader(data))
			}))
			defer srv.Close()
			sys := *solaris
			sys.mediaURL, sys.mediaSHA1, sys.mediaSize, sys.diskEntrySize = srv.URL, hex.EncodeToString(sum[:]), int64(len(data)), int64(len(disk))
			root := t.TempDir()
			m := newManager(&sys, root, root)
			writeFixture(t, m.runtimePath("runtime/usr/bin/qemu-img"), "#!/bin/sh\n[ \"$1\" = check ] && [ -s \"$4\" ]\n", 0700)
			if err := m.download(context.Background()); err != nil {
				t.Fatal(err)
			}
			err := m.unpackDisk(context.Background())
			got, rerr := os.ReadFile(m.path("solaris.qcow2"))
			if c.ok {
				if err != nil || rerr != nil || !bytes.Equal(got, disk) {
					t.Fatalf("the disk did not come out whole: %v %v", err, rerr)
				}
			} else if err == nil || rerr == nil {
				t.Fatalf("a disk from a zip without it: %v", err)
			}
			if _, err := os.Stat(m.path("solaris.qcow2.tmp")); !os.IsNotExist(err) {
				t.Error("the unpacked file outlived unpacking")
			}
		})
	}
}
