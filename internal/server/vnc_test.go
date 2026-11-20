package server

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"exe/internal/config"
	"github.com/coder/websocket"
)

func TestVNCEndpoints(t *testing.T) {
	dir := t.TempDir()
	s := New(config.Default(), nil, nil, "", dir)
	h := s.Handler()
	do := func(method, path, body string, header ...string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		for i := 0; i+1 < len(header); i += 2 {
			r.Header.Set(header[i], header[i+1])
		}
		h.ServeHTTP(w, r)
		return w
	}
	if w := do("GET", "/v1/vnc", ""); w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"hosts":[]}` {
		t.Fatalf("an empty list: %d %s", w.Code, w.Body)
	}
	if w := do("POST", "/v1/vnc/hosts", `{"name":"x","address":"not an address"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("a bad address: %d %s", w.Code, w.Body)
	}
	// a page of another site may not add a computer for the daemon to dial
	if w := do("POST", "/v1/vnc/hosts", `{"address":"192.0.2.1"}`, "Origin", "https://elsewhere.example"); w.Code != http.StatusForbidden {
		t.Fatalf("another site's page: %d %s", w.Code, w.Body)
	}
	w := do("POST", "/v1/vnc/hosts", `{"name":"Tiger","address":"192.0.2.23","user":"admin","password":"s3cret"}`)
	var host struct {
		ID, Name, Address, User string
		HasPassword             bool `json:"has_password"`
	}
	if w.Code != http.StatusCreated || json.Unmarshal(w.Body.Bytes(), &host) != nil || host.ID == "" || !host.HasPassword || host.User != "admin" {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	// a password goes in and never comes out
	for _, w := range []*httptest.ResponseRecorder{w, do("GET", "/v1/vnc", ""), do("PUT", "/v1/vnc/hosts/"+host.ID, `{"name":"G4"}`)} {
		if w.Code >= 300 || strings.Contains(w.Body.String(), "s3cret") || strings.Contains(w.Body.String(), `"password"`) {
			t.Fatalf("an answer with the password in it: %d %s", w.Code, w.Body)
		}
	}
	file := filepath.Join(dir, "vnc", "hosts.json")
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%s: %v, %v", file, st, err)
	}
	if raw, _ := os.ReadFile(file); !strings.Contains(string(raw), "s3cret") || !strings.Contains(string(raw), `"name": "G4"`) {
		t.Fatalf("the file: %s", raw)
	}
	if w := do("PUT", "/v1/vnc/hosts/nobody", `{"name":"x"}`); w.Code != http.StatusNotFound {
		t.Fatalf("an edit of nobody: %d", w.Code)
	}
	// the console dials what was saved, by its id, and nothing a request names
	if w := do("GET", "/v1/vnc/hosts/nobody/console", ""); w.Code != http.StatusNotFound {
		t.Fatalf("a console of nobody: %d %s", w.Code, w.Body)
	}
	if w := do("GET", "/v1/vnc/hosts/"+host.ID+"/console?address=127.0.0.1:22", "", "Origin", "https://elsewhere.example"); w.Code != http.StatusForbidden {
		t.Fatalf("another site's console: %d %s", w.Code, w.Body)
	}
	if w := do("DELETE", "/v1/vnc/hosts/"+host.ID, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := do("DELETE", "/v1/vnc/hosts/"+host.ID, ""); w.Code != http.StatusNotFound {
		t.Fatalf("a second delete: %d", w.Code)
	}
}

// A viewer's whole road: the websocket, the daemon's own sign-in to the computer, and the
// session behind it. A computer that does not answer is said to the viewer in RFB's words for
// a refusal.
func TestVNCConsole(t *testing.T) {
	// a VNC server of version 3.8 that asks for nothing and has an 8 by 4 screen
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
				defer c.Close()
				io.WriteString(c, "RFB 003.008\n")
				io.ReadFull(c, make([]byte, 12))
				c.Write([]byte{1, 1})
				io.ReadFull(c, make([]byte, 1))
				c.Write([]byte{0, 0, 0, 0})
				io.ReadFull(c, make([]byte, 1)) // ClientInit
				init := []byte{0, 8, 0, 4, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0, 0, 0, 0, 2, 'h', 'i'}
				c.Write(init)
				io.Copy(io.Discard, c)
			}()
		}
	}()

	s := New(config.Default(), nil, nil, "", t.TempDir())
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	add := func(body string) string {
		resp, err := http.Post(srv.URL+"/v1/vnc/hosts", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var h struct{ ID string }
		if json.NewDecoder(resp.Body).Decode(&h) != nil || h.ID == "" {
			t.Fatalf("add %s: %d", body, resp.StatusCode)
		}
		return h.ID
	}
	dial := func(id string) net.Conn {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		t.Cleanup(cancel)
		ws, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/v1/vnc/hosts/"+id+"/console", &websocket.DialOptions{Subprotocols: []string{"binary"}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ws.CloseNow() })
		return websocket.NetConn(ctx, ws, websocket.MessageBinary)
	}
	read := func(c net.Conn, n int) []byte {
		t.Helper()
		b := make([]byte, n)
		if _, err := io.ReadFull(c, b); err != nil {
			t.Fatal(err)
		}
		return b
	}

	c := dial(add(`{"name":"Here","address":"` + ln.Addr().String() + `"}`))
	if v := read(c, 12); string(v) != "RFB 003.008\n" {
		t.Fatalf("version %q", v)
	}
	io.WriteString(c, "RFB 003.008\n")
	if types := read(c, 2); types[0] != 1 || types[1] != 1 {
		t.Fatalf("the viewer is offered %v, want no password", types)
	}
	c.Write([]byte{1})
	if result := read(c, 4); binary.BigEndian.Uint32(result) != 0 {
		t.Fatalf("result %v", result)
	}
	c.Write([]byte{1}) // ClientInit
	init := read(c, 26)
	if binary.BigEndian.Uint16(init) != 8 || binary.BigEndian.Uint16(init[2:]) != 4 || string(init[24:]) != "hi" {
		t.Fatalf("ServerInit %v", init)
	}

	// port 1 answers nobody
	c = dial(add(`{"name":"Gone","address":"127.0.0.1:1"}`))
	read(c, 12)
	io.WriteString(c, "RFB 003.008\n")
	if n := read(c, 1); n[0] != 0 {
		t.Fatalf("a computer that does not answer offered %d security types", n[0])
	}
	why := read(c, int(binary.BigEndian.Uint32(read(c, 4))))
	if !strings.Contains(string(why), "Gone does not answer at 127.0.0.1, port 1") {
		t.Fatalf("the reason: %s", why)
	}
}
