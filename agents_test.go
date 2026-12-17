package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAccessFlags(t *testing.T) {
	for _, args := range [][]string{{"--read"}, {"--tv"}, {"--tv", "../demo"}, {"--tv", "a", "--tv", "b"}, {"--read-only", "--read-only"}} {
		if _, err := parseAccess(args); err == nil {
			t.Errorf("accepted invalid options %v", args)
		}
	}
	a, err := parseAccess([]string{"--tv", "demo", "--read-only"})
	if err != nil || !a.allows("demo", "status") || a.allows("other", "status") || a.allows("demo", "screen") || a.allows("demo", "press") {
		t.Fatal("scope must restrict actions and device names")
	}
	a.ReadOnly = false
	if !a.allows("demo", "press") || a.allows("other", "press") {
		t.Fatal("control mode lost the TV restriction")
	}
}

func TestAgentPanel(t *testing.T) {
	r := testRemote(t)
	h := r.uiHandler(uiHost, r.add)
	response := uiCall(h, `{"op":"config","value":"cursor","tv":"lounge","read_only":true}`)
	var body struct{ Snippet string }
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &body) != nil {
		t.Fatal("agent config unavailable")
	}
	expected, err := (access{TV: "lounge", ReadOnly: true}).config("cursor")
	if err != nil || body.Snippet != expected {
		t.Fatal("browser parameters differ from CLI")
	}
	for _, bad := range []string{
		`{"op":"config","value":"unknown"}`,
		`{"op":"config","value":"codex","tv":".."}`,
		`{"op":"config","value":"claude","address":"192.168.10.8"}`,
		`{"op":"press","value":"HOME","tv":"lounge","read_only":true}`,
	} {
		if uiCall(h, bad).Code != 400 {
			t.Errorf("accepted invalid request %s", bad)
		}
	}
}

func TestAgentPaths(t *testing.T) {
	for _, path := range []string{`C:\Archivos de programa\Salón & TV\tv-pilot.exe`, `/Users/Alex/"special" apps/tv-pilot`} {
		fragment, err := (access{}).render("stdio", path)
		var entry struct{ Command string }
		if err != nil || json.Unmarshal([]byte(fragment), &entry) != nil || entry.Command != path {
			t.Fatal("incorrect path escaping")
		}
		toml, err := (access{}).render("codex", path)
		if err != nil || !strings.Contains(toml, `args = ["mcp"]`) {
			t.Fatal("missing MCP command")
		}
	}
	t.Setenv("TV_PILOT_CONFIG_DIR", "./profiles")
	if _, err := configRoot(); err == nil {
		t.Fatal("accepted relative profile path")
	}
}

func TestAndroidSDKPath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Android SDK")
	t.Setenv("PATH", t.TempDir())
	t.Setenv("ANDROID_HOME", root)
	f := filepath.Join(root, "platform-tools", "adb")
	if runtime.GOOS == "windows" {
		f += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if adbPath() != f {
		t.Fatal("failed to find ADB outside PATH")
	}
}
