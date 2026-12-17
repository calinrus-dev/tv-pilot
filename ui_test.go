package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

const uiHost = "127.0.0.1:41731"

func uiCall(handler http.Handler, body string, edit ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api", strings.NewReader(body))
	r.Host = uiHost
	r.Header.Set("Origin", "http://"+uiHost)
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	for _, f := range edit {
		f(r)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func TestUIBrowserBoundary(t *testing.T) {
	r := testRemote(t)
	handler := r.uiHandler(uiHost, func(string, Profile) error {
		t.Fatal("invalid request triggered pairing")
		return nil
	})
	get := httptest.NewRequest(http.MethodGet, "/", nil)
	get.Host = uiHost
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, get)
	if w.Code != 200 || len(page) == 0 || !bytes.Equal(w.Body.Bytes(), page) ||
		w.Header().Get("X-Frame-Options") != "DENY" ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatal("unexpected page or missing frame protections")
	}
	for name, edit := range map[string]func(*http.Request){
		"wrong host":       func(req *http.Request) { req.Host = "localhost:41731" },
		"missing origin":   func(req *http.Request) { req.Header.Del("Origin") },
		"wrong port":       func(req *http.Request) { req.Header.Set("Origin", "http://127.0.0.1:1234") },
		"multiple origins": func(req *http.Request) { req.Header.Add("Origin", "null") },
		"text":             func(req *http.Request) { req.Header.Set("Content-Type", "text/plain") },
		"preflight":        func(req *http.Request) { req.Method = http.MethodOptions },
		"get":              func(req *http.Request) { req.Method = http.MethodGet },
	} {
		t.Run(name, func(t *testing.T) {
			w := uiCall(handler, `{"op":"pair","tv":"office","driver":"lg","address":"192.168.10.8"}`, edit)
			if w.Code < 400 || w.Header().Get("Access-Control-Allow-Origin") != "" || !json.Valid(w.Body.Bytes()) {
				t.Fatalf("unexpected status or response: %d", w.Code)
			}
		})
	}
	for _, input := range []string{"", "null", `{"op":"devices"}{}`, `{"op":"devices","extra":1}`, `{"op":"pair","tv":"../bad","driver":"lg","address":"192.168.10.8"}`, `{"op":"devices"}` + strings.Repeat(" ", 4096)} {
		if w := uiCall(handler, input); w.Code != 400 {
			t.Errorf("bad action accepted: %d", w.Code)
		}
	}
}

func TestUIPairSerializesAndRedacts(t *testing.T) {
	r := testRemote(t)
	const body = `{"op":"pair","tv":"office","driver":"lg","address":"192.168.10.8"}`
	started, release, done := make(chan struct{}), make(chan struct{}), make(chan *httptest.ResponseRecorder, 1)
	handler := r.uiHandler(uiHost, func(name string, p Profile) error {
		close(started)
		<-release
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return os.WriteFile(r.path(name), b, 0600)
	})
	go func() { done <- uiCall(handler, body) }()
	select {
	case <-started:
	case w := <-done:
		t.Fatalf("pair failed early: %d", w.Code)
	}
	for _, request := range []string{body, `{"op":"devices"}`} {
		if w := uiCall(handler, request); w.Code != 409 {
			t.Errorf("expected busy, got %d", w.Code)
		}
	}
	close(release)
	w := <-done
	if w.Code != 200 || !strings.Contains(w.Body.String(), "office") || strings.Contains(w.Body.String(), "192.168") {
		t.Fatal("missing or unredacted profile")
	}
	handler = r.uiHandler(uiHost, func(string, Profile) error { return errors.New("private detail") })
	w = uiCall(handler, body)
	if w.Code < 400 || strings.Contains(w.Body.String(), "private detail") {
		t.Fatal("unsafe error")
	}
}

type uiFakeDriver struct{ calls int }

func (d *uiFakeDriver) Close() {}
func (d *uiFakeDriver) Do(_ context.Context, a Action) (Result, error) {
	d.calls++
	return Result{"sent": a.Value == "HOME"}, nil
}

func TestUIActions(t *testing.T) {
	r := testRemote(t)
	d := new(uiFakeDriver)
	fakeTV(t, r, "lounge", d)
	h := r.uiHandler(uiHost, r.add)
	w := uiCall(h, `{"op":"press","tv":"lounge","value":"POWER"}`)
	if w.Code != 400 || d.calls != 0 {
		t.Fatal("invalid key reached driver")
	}
	w = uiCall(h, `{"op":"press","tv":"lounge","value":"HOME"}`)
	if w.Code != 200 || d.calls != 1 || strings.TrimSpace(w.Body.String()) != `{"sent":true}` {
		t.Fatal("valid press failed")
	}
	b := sample(t)
	if err := r.share("lounge", bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	w = uiCall(h, `{"op":"screen","tv":"lounge"}`)
	var img struct {
		PNG []byte `json:"png"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &img) != nil || !bytes.Equal(img.PNG, b) {
		t.Fatal("invalid screen")
	}
}
