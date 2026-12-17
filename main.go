// TV Pilot serves the same small set of actions over stdio MCP and the CLI.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

const version = "0.2.0"

const usage = `tv-pilot ` + version + `
  tv-pilot ui                            Open the local remote in a browser
  tv-pilot pair-samsung NAME PRIVATE_IP  Accept the prompt on the TV
  tv-pilot pair-lg NAME PRIVATE_IP       Accept the prompt on the TV
  tv-pilot add-android NAME SERIAL       Use an authorized Android TV from adb devices
  tv-pilot devices | doctor
  tv-pilot mcp [--read-only] [--tv NAME]
  ` + configUsage + `
  tv-pilot NAME status | apps | inputs | focus | screen > frame.png
  tv-pilot NAME share < screenshot.jpg   Share one LG image for two minutes
  tv-pilot NAME press HOME | launch APP_ID | input HDMI1
  tv-pilot NAME move DX DY | click | scroll DY | text --expect APP_ID < query.txt
  tv-pilot NAME volume 0..100 | mute on|off
  Keys: UP DOWN LEFT RIGHT OK BACK HOME MENU EXIT PLAY PAUSE STOP VOLUP VOLDOWN MUTE
  Use TV_PILOT_PYTHON to select a Python environment with the TV adapters.`

var nameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,39}$`)
var appRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,155}$`)
var keys = strings.Fields("UP DOWN LEFT RIGHT OK BACK HOME MENU EXIT PLAY PAUSE STOP VOLUP VOLDOWN MUTE")

type Profile struct {
	Driver  string `json:"driver"`
	Address string `json:"address"`
}

type Action struct {
	TV     string `json:"tv" jsonschema:"TV name from tv_devices"`
	Op     string `json:"op" jsonschema:"One action supported by this TV"`
	Value  string `json:"value,omitempty" jsonschema:"Key, app ID, input ID, mute on/off or volume as decimal text"`
	X      int    `json:"x,omitempty" jsonschema:"Relative horizontal motion in pixels"`
	Y      int    `json:"y,omitempty" jsonschema:"Relative vertical motion or scroll amount"`
	Expect string `json:"expect_app,omitempty" jsonschema:"Abort if this app ID is no longer in the foreground"`
}
type Result map[string]any

type Driver interface {
	Do(context.Context, Action) (Result, error)
	Close()
}

type Remote struct {
	mu       sync.Mutex
	root     string
	sessions map[string]*session
}

func (r *Remote) path(name string) string { return filepath.Join(r.root, name+".json") }
func (r *Remote) load(name string) (Profile, error) {
	var p Profile
	if !nameRE.MatchString(name) {
		return p, errors.New("invalid TV name")
	}
	b, e := os.ReadFile(r.path(name))
	if e != nil {
		return p, errors.New("unknown TV; run tv-pilot devices")
	}
	if json.Unmarshal(b, &p) != nil || !p.valid() {
		return p, errors.New("invalid TV profile")
	}
	return p, nil
}
func (r *Remote) devices() Result { return r.visibleDevices(access{}) }

func (r *Remote) visibleDevices(scope access) Result {
	entries, _ := os.ReadDir(r.root)
	list := []Result{}
	for _, f := range entries {
		name, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || (scope.TV != "" && name != scope.TV) {
			continue
		}
		p, err := r.load(name)
		if err != nil {
			continue
		}
		var allowed []string
		for _, op := range actions(p.Driver) {
			if scope.allows(name, op) {
				allowed = append(allowed, op)
			}
		}
		list = append(list, Result{"tv": name, "driver": p.Driver, "actions": allowed})
	}
	return Result{"devices": list}
}
func actions(driver string) []string {
	a := []string{"status", "press", "apps", "launch", "screen"}
	if driver == "samsung" {
		return []string{"status", "press"}
	}
	if driver == "lg" {
		a = append(a, "inputs", "focus", "input", "move", "click", "scroll", "volume", "mute", "text")
	}
	sort.Strings(a)
	return a
}

// A slow TV must not block other TVs. Only one caller can own a session
// at a time because adapter replies are ordered and carry no request ID.
type session struct {
	busy    chan struct{}
	driver  Driver
	profile Profile
}

func (r *Remote) session(name string) *session {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sessions[name] == nil {
		r.sessions[name] = &session{busy: make(chan struct{}, 1)}
	}
	return r.sessions[name]
}

func (s *session) reset() {
	if s.driver != nil {
		s.driver.Close()
		s.driver = nil
	}
}

func (r *Remote) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.sessions {
		s.busy <- struct{}{}
		s.reset()
		<-s.busy
	}
}

func validText(v string) bool {
	return len(v) > 0 && len(v) <= 300 && strings.IndexFunc(v, unicode.IsControl) == -1
}
func (r *Remote) run(ctx context.Context, a Action) (Result, error) {
	if a.Op == "devices" {
		return r.devices(), nil
	}
	p, err := r.load(a.TV)
	if err != nil {
		return nil, err
	}
	if err = validate(a, p.Driver); err != nil {
		return nil, err
	}
	if a.Op == "screen" && p.Driver == "lg" {
		return r.consume(a.TV)
	}
	ctx, cancel := context.WithTimeout(ctx, 16*time.Second)
	defer cancel()
	s := r.session(a.TV)
	select {
	case s.busy <- struct{}{}:
		defer func() { <-s.busy }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if s.driver == nil || s.profile != p {
		s.reset()
		s.profile = p
		if p.Driver == "android" {
			s.driver = &android{serial: p.Address}
		} else {
			s.driver = r.adapter(p, a.TV)
		}
	}
	v, err := s.driver.Do(ctx, a)
	if err != nil {
		s.reset()
		return nil, err
	}
	return v, nil
}
func configRoot() (string, error) {
	if path, ok := os.LookupEnv("TV_PILOT_CONFIG_DIR"); ok {
		if !filepath.IsAbs(path) {
			return "", errors.New("TV_PILOT_CONFIG_DIR needs an absolute path")
		}
		return filepath.Clean(path), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tv-pilot"), nil
}

func main() {
	root, err := configRoot()
	if err == nil {
		r := &Remote{root: root, sessions: make(map[string]*session)}
		err = r.cli(os.Args[1:])
		r.close()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
