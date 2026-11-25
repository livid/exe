// Package vmm manages virtual machines behind a platform-neutral interface.
// macOS uses Virtualization.framework, Linux uses KVM through Firecracker,
// and Windows uses QEMU on the Windows Hypervisor Platform.
package vmm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type Spec struct {
	Name     string `json:"name"`
	CPUs     int    `json:"cpus"`
	MemoryMB int    `json:"memory_mb"`
	DiskGB   int    `json:"disk_gb"`
	// Image picks the base image: "" or ImageDebian for the configured
	// default, ImageAlpine for the Alpine image. Recorded in the VM's
	// metadata, so a later config change never touches an existing guest.
	Image string `json:"image,omitempty"`
}

// The images a Spec may name. An empty Spec.Image means the default base
// image (Debian on Linux).
const (
	ImageDebian = "debian"
	ImageAlpine = "alpine"
)

// NormalizeImage folds a requested image name to its canonical value; ""
// stays "" (the default image).
func NormalizeImage(image string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(image)) {
	case "":
		return "", nil
	case ImageDebian:
		return ImageDebian, nil
	case ImageAlpine:
		return ImageAlpine, nil
	}
	return "", fmt.Errorf("unknown image %q (use %s or %s)", image, ImageDebian, ImageAlpine)
}

type Info struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	CPUs     int    `json:"cpus"`
	MemoryMB int    `json:"memory_mb"`
	DiskGB   int    `json:"disk_gb"`
	MAC      string `json:"mac"`
	IP       string `json:"ip,omitempty"`
	Image    string `json:"image,omitempty"`
	// DiskUsedBytes is what the VM's disk actually occupies on the host —
	// allocated blocks, not the sparse file's apparent size.
	DiskUsedBytes int64     `json:"disk_used_bytes,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type Manager interface {
	// Create provisions a new VM from the base image and boots it.
	Create(ctx context.Context, spec Spec) (*Info, error)
	Start(ctx context.Context, name string) (*Info, error)
	Stop(ctx context.Context, name string) error
	Delete(ctx context.Context, name string) error
	List(ctx context.Context) ([]*Info, error)
	Get(ctx context.Context, name string) (*Info, error)
}

// Ballooner is implemented by managers whose VMs carry a memory balloon
// (macOS): a running guest can be asked to give memory back to the host,
// which nothing else on that platform takes back once the guest touched it.
type Ballooner interface {
	// MemoryTarget is how much memory, in bytes, the guest is asked to keep.
	MemoryTarget(name string) (uint64, error)
	// SetMemoryTarget asks the guest to keep this many bytes, at most its
	// configured memory.
	SetMemoryTarget(name string, bytes uint64) error
}

// Keeper is implemented by managers whose VMs can outlive the daemon (Linux
// under systemd): the next daemon adopts a VM that still runs instead of
// booting it. KeepsVMs reports whether the VMs running now may be left
// running when this daemon stops.
type Keeper interface {
	KeepsVMs() bool
}

// ImageEnsurer is implemented by managers that can pre-fetch their base image.
type ImageEnsurer interface {
	EnsureImage(ctx context.Context) (string, error)
}

// GuestDialer is implemented by managers whose guest network lives inside the
// daemon process (Windows): VM IPs are unreachable through the host's TCP
// stack, so anything dialing a guest must go through the manager. DialGuest
// falls back to the host network for addresses outside the guest subnet.
type GuestDialer interface {
	DialGuest(ctx context.Context, network, addr string) (net.Conn, error)
}

// PortForwarder is implemented by managers whose guests the host cannot reach
// directly. ForwardGuestPort publishes a guest port on a host-local address
// (e.g. "127.0.0.1:53422") so a browser on this machine can open it; forwards
// live until the VM stops.
type PortForwarder interface {
	ForwardGuestPort(name string, port int) (string, error)
}

type Options struct {
	StateDir string
	// VMDir holds the VMs' disks and the base images (its vms/ and
	// images/ folders); empty means StateDir. See config.VMDir.
	VMDir          string
	ImageURL       string
	AlpineImageURL string
	SSHUser        string
	AuthorizedKey  string
	PrivateKeyPath string
	Firecracker    FirecrackerOptions
	QEMU           QEMUOptions
}

// vmRoot is the folder vms/ and images/ live in.
func (o Options) vmRoot() string {
	if o.VMDir != "" {
		return o.VMDir
	}
	return o.StateDir
}

type FirecrackerOptions struct {
	Binary            string
	KernelURL         string
	NetworkHelper     string
	NetworkCIDR       string
	OutboundInterface string
}

// QEMUOptions configures the Windows backend: QEMU accelerated by the
// Windows Hypervisor Platform, with the guest network running inside the
// daemon process.
type QEMUOptions struct {
	Binary      string
	FirmwareDir string
	NetworkCIDR string
}

type vmNetwork struct {
	Tap               string `json:"tap"`
	HostIP            string `json:"host_ip"`
	GuestIP           string `json:"guest_ip"`
	PrefixLen         int    `json:"prefix_len"`
	OutboundInterface string `json:"outbound_interface,omitempty"`
}

type vmMeta struct {
	Spec      Spec       `json:"spec"`
	MAC       string     `json:"mac"`
	CreatedAt time.Time  `json:"created_at"`
	Network   *vmNetwork `json:"network,omitempty"`
}

var (
	ErrNotFound   = errors.New("vm not found")
	ErrNotRunning = errors.New("vm is not running (VMs live inside the `exe serve` process)")
	// ErrNoBackend marks a New failure that means this machine cannot run
	// VMs at all — no hypervisor, Firecracker or QEMU not installed, an
	// unsupported CPU — as opposed to a bad configuration or a busy state
	// directory. The daemon then serves everything else behind Unavailable
	// (a NAS, a container without /dev/kvm) instead of refusing to start.
	ErrNoBackend = errors.New("no VM backend on this node")
)

func noBackend(err error) error { return fmt.Errorf("%w: %w", ErrNoBackend, err) }

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,30}$`)

func ValidateName(name string) error {
	if !nameRE.MatchString(name) {
		return fmt.Errorf("invalid vm name %q (use lowercase letters, digits, hyphens)", name)
	}
	return nil
}

// LocalNetworkBlocked is what to tell someone whose Mac keeps the daemon
// from its own VMs. Since macOS 15 a program needs the Local Network
// privilege to reach a private address, the VMs' network included. A tool
// run from Terminal or over SSH is let through, so `exe serve` typed by
// hand never met this; the installer's launchd agent does, and until its
// owner answers the alert macOS shows — or allows it in System Settings —
// every connection to a VM fails with "no route to host".
const LocalNetworkBlocked = "macOS is keeping exe off this Mac's local network, which is where its VMs are: allow exe in System Settings → Privacy & Security → Local Network (macOS asks in an alert the first time)"

// ReachHint is LocalNetworkBlocked, led by a separator, when err is that
// refusal; empty for every other error and on every other system.
func ReachHint(err error) string {
	if runtime.GOOS == "darwin" && errors.Is(err, syscall.EHOSTUNREACH) {
		return " — " + LocalNetworkBlocked
	}
	return ""
}

func waitTCP(ctx context.Context, addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for {
		c, err := net.DialTimeout("tcp", addr, 3*time.Second)
		if err == nil {
			c.Close()
			return nil
		}
		if time.Now().After(deadline) {
			// with the last refusal: "no route to host" on a Mac is not
			// a guest that is slow to boot (ReachHint)
			return fmt.Errorf("timed out after %s: %w", timeout, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}
