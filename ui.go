package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

// The browser uses its own origin on an ephemeral IPv4 loopback port.
func (r *Remote) ui() error {
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	host := ln.Addr().String()
	server := &http.Server{
		Handler:           r.uiHandler(host, r.add),
		ReadHeaderTimeout: 4 * time.Second,
		ReadTimeout:       8 * time.Second,
		WriteTimeout:      75 * time.Second, // pairing can wait 60s for confirmation
		IdleTimeout:       30 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	url := "http://" + host + "/"
	fmt.Println(url)
	go openBrowser(url)
	return server.Serve(ln)
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	// The printed URL is also usable on desktops without a registered browser.
	_ = cmd.Run()
}

type uiRequest struct {
	Action
	Driver   string `json:"driver,omitempty"`
	Address  string `json:"address,omitempty"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

func uiReply(w http.ResponseWriter, status int, result Result) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

func (r *Remote) uiHandler(host string, pair func(string, Profile) error) http.Handler {
	// Keep concurrent requests from observing a partially written profile or
	// triggering multiple on-screen pairing prompts.
	var profiles sync.RWMutex
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		fail := func(status int, msg string) { uiReply(w, status, Result{"error": msg}) }
		origins := req.Header.Values("Origin")
		if req.Host != host || len(origins) > 1 || (len(origins) == 1 && origins[0] != "http://"+host) {
			fail(http.StatusForbidden, "Invalid origin")
			return
		}
		switch req.RequestURI {
		case "/":
			if req.Method != http.MethodGet {
				fail(http.StatusMethodNotAllowed, "Use GET")
				return
			}
			h.Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(page)
			return
		case "/api":
			if req.Method != http.MethodPost {
				fail(http.StatusMethodNotAllowed, "Use POST")
				return
			}
		default:
			fail(http.StatusNotFound, "Unknown route")
			return
		}
		if len(origins) != 1 {
			fail(http.StatusForbidden, "Missing origin")
			return
		}
		media, _, err := mime.ParseMediaType(req.Header.Get("Content-Type"))
		if err != nil || media != "application/json" || len(req.Header.Values("Content-Type")) != 1 {
			fail(http.StatusUnsupportedMediaType, "Expected application/json")
			return
		}
		var in uiRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4096))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF || in.Op == "" {
			fail(http.StatusBadRequest, "Expected a single JSON action")
			return
		}
		if in.Op == "config" {
			if in.Driver != "" || in.Address != "" || in.Expect != "" || in.X != 0 || in.Y != 0 {
				fail(http.StatusBadRequest, "Unexpected configuration field")
				return
			}
			scope := access{ReadOnly: in.ReadOnly, TV: in.TV}
			snippet, err := scope.config(in.Value)
			if err != nil {
				fail(http.StatusBadRequest, "Unknown client or invalid TV")
				return
			}
			uiReply(w, http.StatusOK, Result{"snippet": snippet})
			return
		}
		if in.ReadOnly {
			fail(http.StatusBadRequest, "Only agent configuration accepts read_only")
			return
		}
		if in.Op == "pair" {
			p := Profile{Driver: in.Driver, Address: in.Address}
			if !validAlias(in.TV) || !p.valid() || in.Action != (Action{TV: in.TV, Op: "pair"}) {
				fail(http.StatusBadRequest, "Invalid TV name, driver or address")
				return
			}
			if !profiles.TryLock() {
				fail(http.StatusConflict, "A TV request is in progress")
				return
			}
			defer profiles.Unlock()
			if err := pair(in.TV, p); err != nil {
				fail(http.StatusBadGateway, "Pairing failed. Check name, address, driver and TV approval.")
				return
			}
			uiReply(w, http.StatusOK, r.devices())
			return
		}
		if in.Driver != "" || in.Address != "" {
			fail(http.StatusBadRequest, "Only pairing accepts an address")
			return
		}
		if !profiles.TryRLock() {
			fail(http.StatusConflict, "Pairing in progress")
			return
		}
		defer profiles.RUnlock()
		result, err := r.run(req.Context(), in.Action)
		if err != nil {
			fail(http.StatusBadRequest, "Action failed. Check TV connection, app and supported commands.")
			return
		}
		uiReply(w, http.StatusOK, result)
	})
}
