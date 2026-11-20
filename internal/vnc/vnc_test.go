package vnc

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func ptr(s string) *string { return &s }

func TestSplit(t *testing.T) {
	for _, c := range []struct {
		in   string
		host string
		port int
	}{
		{"tiger.local", "tiger.local", 5900},
		{" 192.0.2.23 ", "192.0.2.23", 5900},
		{"192.0.2.23:5901", "192.0.2.23", 5901},
		{"fe80::1", "fe80::1", 5900},
		{"[fe80::1]", "fe80::1", 5900},
		{"[fe80::1]:5999", "fe80::1", 5999},
		{"my_mac:1", "my_mac", 1},
	} {
		host, port, err := Split(c.in)
		if err != nil || host != c.host || port != c.port {
			t.Errorf("Split(%q) = %q, %d, %v; want %q, %d", c.in, host, port, err, c.host, c.port)
		}
	}
	for _, in := range []string{"", "  ", "a b", "host:", "host:0", "host:65536", "host:vnc", "http://host", "host/path", "a:b:c", "[fe80::1", "user@host"} {
		if _, _, err := Split(in); !errors.Is(err, ErrBad) {
			t.Errorf("Split(%q) = %v; want ErrBad", in, err)
		}
	}
}

func TestBookKeepsThePasswordToItself(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vnc")
	b := New(dir)
	if list, err := b.List(); err != nil || len(list) != 0 {
		t.Fatalf("a new book: %v, %v", list, err)
	}
	h, err := b.Add(Change{Name: ptr("Tiger"), Address: ptr("192.0.2.23"), User: ptr("admin"), Password: ptr("s3cret")})
	if err != nil {
		t.Fatal(err)
	}
	if h.ID == "" || h.Name != "Tiger" || h.User != "admin" || !h.HasPassword {
		t.Fatalf("added %+v", h)
	}
	// what a page is given never holds the password
	if out, _ := json.Marshal(h); bytes.Contains(out, []byte("s3cret")) {
		t.Fatalf("the password is in %s", out)
	}
	// the file does, and only its owner reads it
	st, err := os.Stat(filepath.Join(dir, "hosts.json"))
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("hosts.json: %v, %v", st, err)
	}
	if st, _ := os.Stat(dir); st.Mode().Perm() != 0o700 {
		t.Fatalf("the folder is %v", st.Mode().Perm())
	}

	// an edit that names no password keeps it; a second book reads the same file
	if _, err := b.Edit(h.ID, Change{Name: ptr("G4")}); err != nil {
		t.Fatal(err)
	}
	b2 := New(dir)
	list, err := b2.List()
	if err != nil || len(list) != 1 || list[0].Name != "G4" || !list[0].HasPassword || list[0].Address != "192.0.2.23" {
		t.Fatalf("read back %+v, %v", list, err)
	}
	// an empty password forgets it
	if h, err = b2.Edit(h.ID, Change{Password: ptr("")}); err != nil || h.HasPassword {
		t.Fatalf("forgot: %+v, %v", h, err)
	}
	// a name left empty is the address
	if h, err = b2.Add(Change{Address: ptr("mini.local:5901")}); err != nil || h.Name != "mini.local:5901" {
		t.Fatalf("unnamed: %+v, %v", h, err)
	}

	for _, c := range []Change{
		{Name: ptr("x")},                       // no address
		{Address: ptr("not an address")},       //
		{Address: ptr("a"), Name: ptr("a\nb")}, // a control character
		{Address: ptr("a"), Password: ptr(strings.Repeat("p", 64))},
		{Address: ptr("a"), User: ptr(strings.Repeat("u", 64))},
	} {
		if _, err := b2.Add(c); !errors.Is(err, ErrBad) {
			t.Errorf("Add(%+v) = %v; want ErrBad", c, err)
		}
	}
	if _, err := b2.Edit("nobody", Change{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("Edit of nobody: %v", err)
	}
	if err := b2.Delete(h.ID); err != nil {
		t.Fatal(err)
	}
	if err := b2.Delete(h.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a second Delete: %v", err)
	}
	if list, _ := New(dir).List(); len(list) != 1 {
		t.Fatalf("after the delete: %+v", list)
	}
}

// The answers another implementation gives (the DES in ~/tools/exe-mac/guestvnc.py, which
// the Mac OS X guest's own screen sharing accepts).
func TestVNCAnswer(t *testing.T) {
	c1 := make([]byte, 16)
	c2 := make([]byte, 16)
	for i := range c1 {
		c1[i], c2[i] = byte(i), byte(16+i)
	}
	for _, c := range []struct {
		password  string
		challenge []byte
		want      string
	}{
		{"Hello", c1, wantHello},
		{"a-longer-password", c2, wantLonger},
	} {
		if got := hex.EncodeToString(vncAnswer(c.password, c.challenge)); got != c.want {
			t.Errorf("vncAnswer(%q) = %s; want %s", c.password, got, c.want)
		}
	}
}

// fakeServer is the server's part of the first two exchanges.
type fakeServer struct {
	banner   string
	types    []byte // offered; for 3.3 the first is the server's pick
	reason   string // with no types: why
	user     string
	password string
	// seen
	version string
	chose   byte
}

var testPrime = func() *big.Int {
	p, err := rand.Prime(rand.Reader, 512)
	if err != nil {
		panic(err)
	}
	return p
}()

func (s *fakeServer) serve(c net.Conn) error {
	io.WriteString(c, s.banner)
	v := make([]byte, 12)
	if _, err := io.ReadFull(c, v); err != nil {
		return err
	}
	s.version = string(v)
	old := s.version == "RFB 003.003\n"
	if len(s.types) == 0 {
		if old {
			c.Write([]byte{0, 0, 0, 0})
		} else {
			c.Write([]byte{0})
		}
		binary.Write(c, binary.BigEndian, uint32(len(s.reason)))
		io.WriteString(c, s.reason)
		return nil
	}
	if old {
		c.Write([]byte{0, 0, 0, s.types[0]})
		s.chose = s.types[0]
	} else {
		c.Write(append([]byte{byte(len(s.types))}, s.types...))
		b := []byte{0}
		if _, err := io.ReadFull(c, b); err != nil {
			return err
		}
		s.chose = b[0]
	}
	ok := true
	switch s.chose {
	case secNone:
		if s.version != "RFB 003.008\n" {
			return nil
		}
	case secVNC:
		challenge := make([]byte, 16)
		rand.Read(challenge)
		c.Write(challenge)
		got := make([]byte, 16)
		if _, err := io.ReadFull(c, got); err != nil {
			return err
		}
		ok = bytes.Equal(got, vncAnswer(s.password, challenge))
	case secARD:
		const size = 64
		priv := make([]byte, size)
		rand.Read(priv)
		mine := new(big.Int).SetBytes(priv)
		gen := big.NewInt(2)
		msg := []byte{0, 2, 0, size}
		msg = append(msg, testPrime.FillBytes(make([]byte, size))...)
		msg = append(msg, new(big.Int).Exp(gen, mine, testPrime).FillBytes(make([]byte, size))...)
		c.Write(msg)
		got := make([]byte, 128+size)
		if _, err := io.ReadFull(c, got); err != nil {
			return err
		}
		shared := new(big.Int).Exp(new(big.Int).SetBytes(got[128:]), mine, testPrime)
		key := md5.Sum(shared.FillBytes(make([]byte, size)))
		block, _ := aes.NewCipher(key[:])
		for i := 0; i < 128; i += 16 {
			block.Decrypt(got[i:i+16], got[i:i+16])
		}
		field := func(b []byte) string { return string(b[:bytes.IndexByte(b, 0)]) }
		ok = field(got[:64]) == s.user && field(got[64:128]) == s.password
	}
	if ok {
		c.Write([]byte{0, 0, 0, 0})
	} else {
		c.Write([]byte{0, 0, 0, 1})
	}
	return nil
}

func signIn(t *testing.T, s *fakeServer, user, password string) error {
	t.Helper()
	a, b := net.Pipe()
	defer a.Close()
	done := make(chan error, 1)
	go func() { done <- s.serve(b); b.Close() }()
	a.SetDeadline(time.Now().Add(5 * time.Second))
	_, err := SignIn(a, user, password)
	a.Close()
	<-done
	return err
}

func TestSignIn(t *testing.T) {
	apple := func() *fakeServer {
		return &fakeServer{banner: "RFB 003.889\n", types: []byte{secARD, secVNC}, user: "admin", password: "open sesame"}
	}
	var r *Refused

	s := apple()
	if err := signIn(t, s, "admin", "open sesame"); err != nil || s.chose != secARD || s.version != "RFB 003.008\n" {
		t.Errorf("a Mac, name and password: %v (chose %d, said %q)", err, s.chose, s.version)
	}
	s = apple()
	if err := signIn(t, s, "admin", "wrong"); !errors.As(err, &r) || !strings.Contains(r.Why, "user name or the password") {
		t.Errorf("a Mac, wrong password: %v", err)
	}
	// no user name: the Mac's VNC password, which is its own
	s = apple()
	s.password = "vncpass1"
	if err := signIn(t, s, "", "vncpass1"); err != nil || s.chose != secVNC {
		t.Errorf("a Mac, VNC password: %v (chose %d)", err, s.chose)
	}
	s = apple()
	if err := signIn(t, s, "", "nope"); !errors.As(err, &r) || !strings.Contains(r.Why, "refused the password") {
		t.Errorf("a Mac, wrong VNC password: %v", err)
	}
	// a Mac that takes only its users
	s = &fakeServer{banner: "RFB 003.889\n", types: []byte{secARD}}
	if err := signIn(t, s, "", "x"); !errors.As(err, &r) || !strings.Contains(r.Why, "user name") {
		t.Errorf("a Mac without a user name: %v", err)
	}
	// plain VNC servers
	s = &fakeServer{banner: "RFB 003.008\n", types: []byte{secNone}}
	if err := signIn(t, s, "", ""); err != nil || s.chose != secNone {
		t.Errorf("3.8, none: %v", err)
	}
	s = &fakeServer{banner: "RFB 003.007\n", types: []byte{secNone}}
	if err := signIn(t, s, "", ""); err != nil || s.version != "RFB 003.007\n" {
		t.Errorf("3.7, none: %v (said %q)", err, s.version)
	}
	s = &fakeServer{banner: "RFB 003.003\n", types: []byte{secVNC}, password: "old"}
	if err := signIn(t, s, "", "old"); err != nil || s.version != "RFB 003.003\n" {
		t.Errorf("3.3, password: %v (said %q)", err, s.version)
	}
	s = &fakeServer{banner: "RFB 003.008\n", types: []byte{secVNC}}
	if err := signIn(t, s, "", ""); !errors.As(err, &r) || !strings.Contains(r.Why, "asks for a password") {
		t.Errorf("a password asked, none kept: %v", err)
	}
	s = &fakeServer{banner: "RFB 003.008\n", types: []byte{19}}
	if err := signIn(t, s, "u", "p"); !errors.As(err, &r) || !strings.Contains(r.Why, "does not have") {
		t.Errorf("a type nobody has: %v", err)
	}
	s = &fakeServer{banner: "RFB 003.008\n", reason: "Too many attempts"}
	if err := signIn(t, s, "u", "p"); !errors.As(err, &r) || !strings.Contains(r.Why, "Too many attempts") {
		t.Errorf("refused with a reason: %v", err)
	}
	s = &fakeServer{banner: "SSH-2.0-Open\n"}
	if err := signIn(t, s, "u", "p"); !errors.As(err, &r) || !strings.Contains(r.Why, "not a VNC server") {
		t.Errorf("not VNC: %v", err)
	}
}

func TestGreet(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	done := make(chan error, 1)
	go func() { done <- Greet(b, nil) }()
	a.SetDeadline(time.Now().Add(5 * time.Second))
	got := make([]byte, 12)
	io.ReadFull(a, got)
	io.WriteString(a, "RFB 003.008\n")
	types := make([]byte, 2)
	io.ReadFull(a, types)
	a.Write([]byte{1})
	result := make([]byte, 4)
	io.ReadFull(a, result)
	if err := <-done; err != nil || string(got) != "RFB 003.008\n" || !bytes.Equal(types, []byte{1, 1}) || !bytes.Equal(result, []byte{0, 0, 0, 0}) {
		t.Fatalf("Greet: %v, %q, %v, %v", err, got, types, result)
	}

	// a failure is RFB's refusal: no types, and the words
	go func() { done <- Greet(b, refused("Asleep.")) }()
	io.ReadFull(a, got)
	io.WriteString(a, "RFB 003.008\n")
	said := make([]byte, 5+7)
	io.ReadFull(a, said)
	if err := <-done; err != nil || said[0] != 0 || binary.BigEndian.Uint32(said[1:]) != 7 || string(said[5:]) != "Asleep." {
		t.Fatalf("Greet with a failure: %v, %v", err, said)
	}
}

func TestConnect(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				s := &fakeServer{banner: "RFB 003.889\n", types: []byte{secARD, secVNC}, user: "admin", password: "pw"}
				if s.serve(c) == nil {
					// ClientInit comes next: answer it with a mark
					one := []byte{0}
					if _, err := io.ReadFull(c, one); err == nil {
						io.WriteString(c, "init")
					}
				}
				c.Close()
			}()
		}
	}()
	b := New(t.TempDir())
	good, _ := b.Add(Change{Address: ptr(ln.Addr().String()), User: ptr("admin"), Password: ptr("pw")})
	wrong, _ := b.Add(Change{Name: ptr("Wrong"), Address: ptr(ln.Addr().String()), User: ptr("admin"), Password: ptr("no")})
	dead := net.JoinHostPort("127.0.0.1", "1")
	gone, _ := b.Add(Change{Name: ptr("Gone"), Address: &dead})

	conn, err := b.Connect(context.Background(), good.ID)
	if err != nil {
		t.Fatal(err)
	}
	conn.Write([]byte{1})
	mark := make([]byte, 4)
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(conn, mark); err != nil || string(mark) != "init" {
		t.Fatalf("after the sign-in: %q, %v", mark, err)
	}
	conn.Close()
	// the sign-in found a Mac there, and the list says so from now on
	if list, _ := New(b.dir).List(); !list[0].Mac || list[1].Mac {
		t.Errorf("after a sign-in to a Mac: %+v", list)
	}

	var r *Refused
	if _, err := b.Connect(context.Background(), wrong.ID); !errors.As(err, &r) || !strings.Contains(r.Why, "refused the user name") {
		t.Errorf("a wrong password: %v", err)
	}
	if _, err := b.Connect(context.Background(), gone.ID); !errors.As(err, &r) || !strings.Contains(r.Why, "Gone does not answer") {
		t.Errorf("nobody there: %v", err)
	}
	if _, err := b.Connect(context.Background(), "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an id nobody has: %v", err)
	}
}

// TestLive signs in to a real computer, for the one who has one: EXE_VNC_LIVE is its address,
// EXE_VNC_LIVE_USER and EXE_VNC_LIVE_PASSWORD what it asks for. It reads the screen's size and
// name and sends nothing else.
func TestLive(t *testing.T) {
	addr := os.Getenv("EXE_VNC_LIVE")
	if addr == "" {
		t.Skip("EXE_VNC_LIVE names no computer")
	}
	b := New(t.TempDir())
	h, err := b.Add(Change{Address: &addr, User: ptr(os.Getenv("EXE_VNC_LIVE_USER")), Password: ptr(os.Getenv("EXE_VNC_LIVE_PASSWORD"))})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := b.Connect(context.Background(), h.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	conn.Write([]byte{1}) // shared
	init := make([]byte, 24)
	if _, err := io.ReadFull(conn, init); err != nil {
		t.Fatal(err)
	}
	name := make([]byte, binary.BigEndian.Uint32(init[20:]))
	io.ReadFull(conn, name)
	t.Logf("%s: %d by %d", name, binary.BigEndian.Uint16(init), binary.BigEndian.Uint16(init[2:]))
}

const (
	wantHello  = "13beb4c4bbdbda0b95cc5b282af4f17a"
	wantLonger = "7b69a300b1bac157e9f13f09182c887b"
)
