package main

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func testRemote(t *testing.T) *Remote {
	t.Helper()
	r := &Remote{root: t.TempDir(), sessions: map[string]*session{}}
	t.Cleanup(r.close)
	if err := os.WriteFile(r.path("lounge"), []byte(`{"driver":"lg","address":"192.168.10.8"}`), 0600); err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRejectInvalidActions(t *testing.T) {
	for _, a := range []Action{
		{Op: "press", Value: "HOME\nOK"}, {Op: "press", Value: "POWER"},
		{Op: "launch", Value: "a;exit"}, {Op: "launch", Value: "../bad"},
		{Op: "input", Value: "USB"}, {Op: "scroll", Y: -99}, {Op: "move", X: 2000},
		{Op: "volume", Value: "101"}, {Op: "mute", Value: "true"}, {Op: "click", X: 1},
		{Op: "text", Value: "unguarded"}, {Op: "text", Value: "\n", Expect: "app"},
		{Op: "pair"}, {Op: "shell"}, {Op: "status", Expect: "!"}, {Op: "share"},
	} {
		if validate(a, "lg") == nil {
			t.Errorf("accepted %+v", a)
		}
	}
	for _, a := range []Action{{Op: "press", Value: "OK"}, {Op: "input", Value: "HDMI1"},
		{Op: "text", Value: "canción", Expect: "app.tv"}, {Op: "move", X: 10, Y: -40},
		{Op: "scroll", Y: 1}, {Op: "volume", Value: "0"}, {Op: "launch", Value: "com.tv-test"}} {
		if err := validate(a, "lg"); err != nil {
			t.Errorf("%v: %v", a, err)
		}
	}
}

func TestProfiles(t *testing.T) {
	r := testRemote(t)
	for _, n := range []string{"../other", "lounge.key", "/", "."} {
		if _, e := r.load(n); e == nil {
			t.Fatalf("accepted %q", n)
		}
	}
	for _, p := range []Profile{{"lg", "example.com"}, {"lg", "127.0.0.1"}, {"lg", "8.8.8.8"}, {"android", "-a"}, {"other", "x"}} {
		if p.valid() {
			t.Errorf("invalid profile allowed: %v", p)
		}
	}
	if err := r.add("lounge", Profile{"lg", "192.168.10.9"}); err == nil {
		t.Fatal("overwrote profile")
	}
	if _, err := r.load("lounge"); err != nil {
		t.Fatal(err)
	}
}

func sample(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 4))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func TestShare(t *testing.T) {
	r := testRemote(t)
	if r.share("lounge", strings.NewReader("invalid")) == nil {
		t.Fatal("accepted invalid image")
	}
	b := sample(t)
	if err := r.share("lounge", bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.root, "lounge.png")
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		t.Fatal("missing shared image")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0600 {
		t.Fatal("unsafe permissions")
	}
	res, err := r.consume("lounge")
	if err != nil || !bytes.Equal(res["png"].([]byte), b) {
		t.Fatal(err)
	}
	if _, err = r.consume("lounge"); err == nil {
		t.Fatal("replayed frame")
	}
	if err = r.share("lounge", bytes.NewReader(b)); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * time.Minute)
	if err = os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err = r.consume("lounge"); err == nil {
		t.Fatal("stale frame")
	}
}

func TestAndroid(t *testing.T) {
	var calls []string
	ctx := context.Background()
	d := android{run: func(ctx context.Context, args ...string) ([]byte, error) {
		c := strings.Join(args, " ")
		calls = append(calls, c)
		switch c {
		case "shell pm list features":
			return []byte("feature:android.software.leanback\n"), nil
		case "shell dumpsys window windows":
			return []byte(" mCurrentFocus=Window{f01 u0 tv.demo/.Main}"), nil
		case "exec-out screencap -p":
			return sample(t), nil
		}
		if strings.HasPrefix(c, "shell cmd package query-activities") {
			return []byte("tv.demo/.Main\ntv.bad/.Main;exit"), nil
		}
		return nil, nil
	}}
	status, e := d.Do(ctx, Action{Op: "status"})
	if e != nil || status["app"] != "tv.demo" {
		t.Fatal(status, e)
	}
	if _, e = d.Do(ctx, Action{Op: "press", Value: "OK", Expect: "other"}); e == nil {
		t.Fatal("missing guard")
	}
	if strings.Contains(strings.Join(calls, ","), "keyevent") {
		t.Fatal("sent despite guard")
	}
	if _, e = d.Do(ctx, Action{Op: "press", Value: "OK", Expect: "tv.demo"}); e != nil || calls[len(calls)-1] != "shell input keyevent KEYCODE_DPAD_CENTER" {
		t.Fatal(calls, e)
	}
	if _, e = d.Do(ctx, Action{Op: "launch", Value: "tv.bad"}); e == nil {
		t.Fatal("invalid component")
	}
	if _, e = d.Do(ctx, Action{Op: "launch", Value: "tv.demo"}); e != nil || !strings.HasSuffix(calls[len(calls)-1], "-n tv.demo/.Main") {
		t.Fatal(e)
	}
	if _, e = d.Do(ctx, Action{Op: "screen"}); e != nil {
		t.Fatal(e)
	}
	d.run = func(context.Context, ...string) ([]byte, error) {
		return []byte("feature:android.hardware.telephony"), nil
	}
	if _, e = d.Do(ctx, Action{Op: "screen"}); e == nil {
		t.Fatal("accepted non-TV")
	}
}

func fakeTV(t *testing.T, r *Remote, name string, d Driver) {
	t.Helper()
	p, err := r.load(name)
	if err != nil {
		t.Fatal(err)
	}
	s := r.session(name)
	s.driver, s.profile = d, p
}

func TestIndependentTVs(t *testing.T) {
	r := testRemote(t)
	if err := os.WriteFile(r.path("office"), []byte(`{"driver":"lg","address":"192.168.10.9"}`), 0600); err != nil {
		t.Fatal(err)
	}
	office := new(uiFakeDriver)
	fakeTV(t, r, "office", office)
	// Simulate an in-flight call. A second request to this TV should
	// expire without sending the key, while another TV can still act.
	lounge := new(uiFakeDriver)
	fakeTV(t, r, "lounge", lounge)
	busy := r.session("lounge").busy
	busy <- struct{}{}
	defer func() { <-busy }()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	a := Action{TV: "office", Op: "press", Value: "HOME"}
	if _, err := r.run(ctx, a); err != nil || office.calls != 1 {
		t.Fatal("second TV blocked", err)
	}
	short, stop := context.WithTimeout(ctx, 10*time.Millisecond)
	defer stop()
	a.TV = "lounge"
	if _, err := r.run(short, a); err != context.DeadlineExceeded || lounge.calls != 0 {
		t.Fatal("queued request did not expire", err)
	}
}

func TestCLIInput(t *testing.T) {
	for _, alias := range []string{"help", "config", "pair-lg", "pair-samsung", "add-android"} {
		if validAlias(alias) {
			t.Errorf("name collides with command %s", alias)
		}
	}
	for _, ending := range []string{"", "\n", "\r\n"} {
		query := strings.Repeat("x", 299) + " "
		out, err := readQuery(strings.NewReader(query + ending))
		if err != nil || out != query || !validText(out) {
			t.Error("lost query content")
		}
		out, _ = readQuery(strings.NewReader(query + "\r\nmore"))
		if validText(out) {
			t.Error("accepted a truncated query")
		}
	}
}
