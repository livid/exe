package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"

	"exe/internal/vnc"
	"exe/internal/vncpace"
	"github.com/coder/websocket"
)

// The VNC app's daemon side (internal/vnc): the computers the user saved, in
// <state>/vnc/hosts.json, and a road from a viewer in the browser to one of them.
//
//	GET    /v1/vnc                      the saved computers
//	POST   /v1/vnc/hosts                {"name", "address", "user", "password"}
//	PUT    /v1/vnc/hosts/{id}           any of the four; a field left out stays
//	DELETE /v1/vnc/hosts/{id}
//	GET    /v1/vnc/hosts/{id}/console   a websocket that carries the RFB session
//
// A password goes in and never comes out: a computer is listed with has_password. The daemon
// signs in to the computer itself and tells the viewer that no password is needed, so the page
// holds none. The console dials a saved computer by its id and nothing else: an address in a
// request is never dialled.

func (s *Server) vncBook() *vnc.Book {
	s.vncOnce.Do(func() { s.vnc = vnc.New(filepath.Join(s.StateDir, "vnc")) })
	return s.vnc
}

func vncErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, vnc.ErrBad):
		writeErr(w, http.StatusBadRequest, err)
	case errors.Is(err, vnc.ErrNotFound):
		writeErr(w, http.StatusNotFound, err)
	default:
		writeErr(w, http.StatusInternalServerError, err)
	}
}

func (s *Server) handleVNCList(w http.ResponseWriter, r *http.Request) {
	hosts, err := s.vncBook().List()
	if err != nil {
		vncErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{"hosts": hosts})
}

func vncChange(w http.ResponseWriter, r *http.Request) (vnc.Change, bool) {
	var c vnc.Change
	if !macOS9SameOrigin(w, r) {
		return c, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&c); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return c, false
	}
	return c, true
}

func (s *Server) handleVNCAdd(w http.ResponseWriter, r *http.Request) {
	c, ok := vncChange(w, r)
	if !ok {
		return
	}
	h, err := s.vncBook().Add(c)
	if err != nil {
		vncErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, h)
}

func (s *Server) handleVNCEdit(w http.ResponseWriter, r *http.Request) {
	c, ok := vncChange(w, r)
	if !ok {
		return
	}
	h, err := s.vncBook().Edit(r.PathValue("id"), c)
	if err != nil {
		vncErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h)
}

func (s *Server) handleVNCDelete(w http.ResponseWriter, r *http.Request) {
	if !macOS9SameOrigin(w, r) {
		return
	}
	if err := s.vncBook().Delete(r.PathValue("id")); err != nil {
		vncErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleVNCConsole carries one viewer's session. The websocket opens first, so that a
// computer that does not answer, or refuses the password, can say so in RFB's own words for a
// refusal, which the viewer shows: a browser reads nothing of a websocket that was not opened.
func (s *Server) handleVNCConsole(w http.ResponseWriter, r *http.Request) {
	if !macOS9SameOrigin(w, r) {
		return
	}
	id := r.PathValue("id")
	if hosts, err := s.vncBook().List(); err != nil {
		vncErr(w, err)
		return
	} else if !vncHas(hosts, id) {
		vncErr(w, vnc.ErrNotFound)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"binary"}, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(4 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	viewer := websocket.NetConn(ctx, ws, websocket.MessageBinary)

	server, err := s.vncBook().Connect(ctx, id)
	if err != nil {
		var refused *vnc.Refused
		if !errors.As(err, &refused) {
			err = errors.New("The computer is no longer in the list.")
		}
		if vnc.Greet(viewer, err) == nil {
			_ = ws.Close(websocket.StatusNormalClosure, "")
		}
		return
	}
	defer server.Close()
	if err := vnc.Greet(viewer, nil); err != nil {
		return
	}
	// The relay paces the updates as it does for an emulated Mac (internal/vncpace). A Mac's
	// own screen sharing sends a screen as strips, one for each request, so a viewer that
	// waited a round trip for each would wait two dozen for one screen.
	done := make(chan struct{})
	go func() { _ = vncpace.RelaySignedIn(viewer, server); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
	cancel()
	_ = server.Close()
	_ = ws.CloseNow()
	<-done
}

func vncHas(hosts []vnc.Host, id string) bool {
	for _, h := range hosts {
		if h.ID == id {
			return true
		}
	}
	return false
}
