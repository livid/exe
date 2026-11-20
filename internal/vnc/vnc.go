// Package vnc is the daemon side of the VNC app: the computers the user saved, and the
// sign-in to one of them.
//
// A saved computer is a name, an address, and what its screen sharing asks for: a user name
// and a password (a Mac's Apple Remote Desktop), a password alone (plain VNC), or nothing.
// The daemon signs in itself and then tells the viewer in the browser that no password is
// needed, so a password is written once, kept in a file only the daemon's user reads, and
// never sent to a page. The daemon dials only what was saved: a viewer names a computer by
// its id, never by an address.
package vnc

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrNotFound = errors.New("no such computer")
	ErrBad      = errors.New("bad computer")
)

// Host is a saved computer as the app sees it. The password stays here.
type Host struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address"` // a host, or host:port; the port is 5900 when none is said
	User    string `json:"user"`
	// HasPassword says a password is kept, which is all a page learns of it.
	HasPassword bool `json:"has_password"`
	// Mac says the last sign-in found a Mac's own screen sharing there. A viewer sends a Mac
	// its Command and Option keys as that server reads them.
	Mac bool `json:"mac"`
}

// saved is a computer as the file keeps it.
type saved struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Address  string `json:"address"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	Mac      bool   `json:"mac,omitempty"`
}

func (h saved) host() Host {
	return Host{ID: h.ID, Name: h.Name, Address: h.Address, User: h.User, HasPassword: h.Password != "", Mac: h.Mac}
}

// Change is what a page sends to add a computer or to edit one. A nil field of an edit is
// left as it was; an empty password of an edit forgets the one kept.
type Change struct {
	Name     *string `json:"name"`
	Address  *string `json:"address"`
	User     *string `json:"user"`
	Password *string `json:"password"`
}

// Book is the saved computers, kept in dir/hosts.json.
type Book struct {
	dir string

	mu     sync.Mutex
	loaded bool
	hosts  []saved
}

func New(dir string) *Book { return &Book{dir: dir} }

func (b *Book) file() string { return filepath.Join(b.dir, "hosts.json") }

func (b *Book) load() error {
	if b.loaded {
		return nil
	}
	raw, err := os.ReadFile(b.file())
	if errors.Is(err, os.ErrNotExist) {
		b.loaded = true
		return nil
	}
	if err != nil {
		return err
	}
	var f struct {
		Hosts []saved `json:"hosts"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return fmt.Errorf("%s: %w", b.file(), err)
	}
	b.hosts, b.loaded = f.Hosts, true
	return nil
}

// save writes the file whole, for its owner alone: it holds passwords.
func (b *Book) save() error {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(struct {
		Hosts []saved `json:"hosts"`
	}{b.hosts}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(b.dir, ".hosts-*.json") // made 0600
	if err != nil {
		return err
	}
	_, err = tmp.Write(append(raw, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), b.file())
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

// List is the saved computers, in the order they were added.
func (b *Book) List() ([]Host, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return nil, err
	}
	out := make([]Host, 0, len(b.hosts))
	for _, h := range b.hosts {
		out = append(out, h.host())
	}
	return out, nil
}

// The most a field holds. Apple Remote Desktop's sign-in carries a name and a password of at
// most 63 bytes each; plain VNC reads a password's first eight.
const (
	maxName   = 64
	maxSecret = 63
)

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, a...))
}

// Split reads an address as the app takes it: a host name or an IP address, alone or with a
// port ("tiger.local", "192.0.2.23:5901", "[fe80::1]:5900").
func Split(address string) (host string, port int, err error) {
	a := strings.TrimSpace(address)
	if a == "" {
		return "", 0, bad("an address is needed")
	}
	host, port = a, 5900
	// a bare IPv6 address has colons of its own
	if ip := net.ParseIP(strings.Trim(a, "[]")); ip == nil || strings.HasPrefix(a, "[") && !strings.HasSuffix(a, "]") {
		if h, p, e := net.SplitHostPort(a); e == nil {
			n, e := strconv.Atoi(p)
			if e != nil || n < 1 || n > 65535 {
				return "", 0, bad("%q is not a port", p)
			}
			host, port = h, n
		} else if strings.Contains(a, ":") {
			return "", 0, bad("%q is not an address", a)
		}
	}
	host = strings.Trim(host, "[]")
	if host == "" || len(host) > 253 {
		return "", 0, bad("%q is not an address", a)
	}
	if net.ParseIP(host) == nil {
		for _, r := range host {
			if !(r == '-' || r == '.' || r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
				return "", 0, bad("%q is not an address", a)
			}
		}
	}
	return host, port, nil
}

func line(s string, most int, what string) (string, error) {
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", bad("the %s has a character that cannot be kept", what)
	}
	if len(s) > most {
		return "", bad("the %s is too long", what)
	}
	return s, nil
}

// apply writes a change onto a computer and checks the whole of it.
func apply(h saved, c Change) (saved, error) {
	var err error
	if c.Address != nil {
		if _, _, err = Split(*c.Address); err != nil {
			return h, err
		}
		h.Address = strings.TrimSpace(*c.Address)
	}
	if c.Name != nil {
		if h.Name, err = line(*c.Name, maxName, "name"); err != nil {
			return h, err
		}
	}
	if c.User != nil {
		if h.User, err = line(*c.User, maxSecret, "user name"); err != nil {
			return h, err
		}
	}
	if c.Password != nil {
		if len(*c.Password) > maxSecret || strings.ContainsRune(*c.Password, 0) {
			return h, bad("the password is too long")
		}
		h.Password = *c.Password
	}
	if h.Address == "" {
		return h, bad("an address is needed")
	}
	if h.Name == "" {
		h.Name = h.Address
	}
	return h, nil
}

// Add saves a new computer.
func (b *Book) Add(c Change) (Host, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return Host{}, err
	}
	if len(b.hosts) >= 200 {
		return Host{}, bad("the list is full")
	}
	h, err := apply(saved{}, c)
	if err != nil {
		return Host{}, err
	}
	id := make([]byte, 6)
	if _, err := rand.Read(id); err != nil {
		return Host{}, err
	}
	h.ID = hex.EncodeToString(id)
	b.hosts = append(b.hosts, h)
	if err := b.save(); err != nil {
		b.hosts = b.hosts[:len(b.hosts)-1]
		return Host{}, err
	}
	return h.host(), nil
}

func (b *Book) index(id string) int {
	for i := range b.hosts {
		if b.hosts[i].ID == id {
			return i
		}
	}
	return -1
}

// Edit changes a saved computer.
func (b *Book) Edit(id string, c Change) (Host, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return Host{}, err
	}
	i := b.index(id)
	if i < 0 {
		return Host{}, ErrNotFound
	}
	was := b.hosts[i]
	h, err := apply(was, c)
	if err != nil {
		return Host{}, err
	}
	b.hosts[i] = h
	if err := b.save(); err != nil {
		b.hosts[i] = was
		return Host{}, err
	}
	return h.host(), nil
}

// Delete forgets a computer and its password.
func (b *Book) Delete(id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.load(); err != nil {
		return err
	}
	i := b.index(id)
	if i < 0 {
		return ErrNotFound
	}
	was := append([]saved{}, b.hosts...)
	b.hosts = append(b.hosts[:i], b.hosts[i+1:]...)
	if err := b.save(); err != nil {
		b.hosts = was
		return err
	}
	return nil
}

// noteMac keeps what a sign-in found out about a computer. The list says it from then on; a
// file that cannot be written loses only that.
func (b *Book) noteMac(id string, mac bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if i := b.index(id); i >= 0 && b.hosts[i].Mac != mac {
		b.hosts[i].Mac = mac
		if err := b.save(); err != nil {
			b.hosts[i].Mac = !mac
		}
	}
}

// Refused is why a computer could not be reached or would not let us in, in words for the
// person at the window.
type Refused struct{ Why string }

func (e *Refused) Error() string { return e.Why }

func refused(format string, a ...any) error { return &Refused{fmt.Sprintf(format, a...)} }

// Connect dials a saved computer and signs in. The connection it returns stands where a
// viewer's ClientInit goes next. An error that is a *Refused is for the person to read.
func (b *Book) Connect(ctx context.Context, id string) (net.Conn, error) {
	b.mu.Lock()
	err := b.load()
	i := b.index(id)
	var h saved
	if i >= 0 {
		h = b.hosts[i]
	}
	b.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if i < 0 {
		return nil, ErrNotFound
	}
	host, port, err := Split(h.Address)
	if err != nil {
		return nil, refused("The address %q cannot be used.", h.Address)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, refused("%s does not answer at %s, port %d. Screen sharing may be off there, or the computer asleep.", h.Name, host, port)
	}
	// the sign-in has the same few seconds; the session after it has no limit
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	mac, err := SignIn(conn, h.User, h.Password)
	if err != nil {
		conn.Close()
		var r *Refused
		if errors.As(err, &r) {
			return nil, err
		}
		return nil, refused("%s did not finish signing in: %v.", h.Name, err)
	}
	if mac != h.Mac {
		b.noteMac(id, mac)
	}
	_ = conn.SetDeadline(time.Time{})
	if tcp, ok := conn.(*net.TCPConn); ok {
		_ = tcp.SetNoDelay(true)
		_ = tcp.SetKeepAlive(true)
	}
	return conn, nil
}
