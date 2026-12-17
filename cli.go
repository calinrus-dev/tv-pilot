package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var serialRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_:.\-]{0,127}$`)
var hdmiRE = regexp.MustCompile(`^HDMI[1-9]$`)

func (p Profile) valid() bool {
	if p.Driver == "android" {
		return serialRE.MatchString(p.Address)
	}
	ip, err := netip.ParseAddr(p.Address)
	return (p.Driver == "lg" || p.Driver == "samsung") && err == nil && ip.Is4() && ip.IsPrivate()
}
func validate(a Action, driver string) error {
	if !slices.Contains(actions(driver), a.Op) {
		return errors.New("unsupported action for this TV; check devices")
	}
	if a.Expect != "" && (driver == "samsung" || !appRE.MatchString(a.Expect)) {
		return errors.New("invalid expected app")
	}
	if a.Op != "move" && a.X != 0 || a.Op != "move" && a.Op != "scroll" && a.Y != 0 {
		return errors.New("unexpected coordinates")
	}
	switch a.Op {
	case "press":
		if !slices.Contains(keys, a.Value) || driver == "android" && a.Value == "EXIT" {
			return errors.New("unsupported remote key")
		}
	case "launch":
		if !appRE.MatchString(a.Value) {
			return errors.New("invalid app ID")
		}
	case "input":
		if !hdmiRE.MatchString(a.Value) {
			return errors.New("expected HDMI1 to HDMI9")
		}
	case "volume":
		n, err := strconv.Atoi(a.Value)
		if err != nil || n < 0 || n > 100 {
			return errors.New("volume must be 0..100")
		}
	case "mute":
		if a.Value != "on" && a.Value != "off" {
			return errors.New("mute expects on or off")
		}
	case "text":
		if !validText(a.Value) || !utf8.ValidString(a.Value) || a.Expect == "" {
			return errors.New("text requires a short single line and expect_app")
		}
	default:
		if a.Value != "" {
			return errors.New("unexpected value")
		}
	}
	if a.X < -1920 || a.X > 1920 || a.Y < -1080 || a.Y > 1080 || a.Op == "scroll" && (a.Y < -10 || a.Y > 10 || a.Y == 0) {
		return errors.New("motion out of bounds")
	}
	return nil
}

func validAlias(name string) bool {
	switch name {
	case "help", "config", "pair-lg", "pair-samsung", "add-android":
		return false
	}
	return nameRE.MatchString(name)
}

func (r *Remote) add(name string, p Profile) error {
	if !validAlias(name) || !p.valid() {
		return errors.New("invalid TV name or address")
	}
	if err := os.MkdirAll(r.root, 0700); err != nil {
		return err
	}
	path := r.path(name)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		return errors.New("profile exists or inaccessible; use a different name")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if p.Driver != "android" {
		d := r.adapter(p, name)
		if _, err := os.Lstat(d.keyfile); !os.IsNotExist(err) {
			return errors.New("pairing file exists or inaccessible; use a different name")
		}
		defer d.Close()
		if _, err := d.Do(ctx, Action{Op: "pair"}); err != nil {
			return err
		}
	} else {
		d := &android{serial: p.Address}
		if err := d.check(ctx); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(f).Encode(p)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
		return err
	}

	return nil
}

func readQuery(src io.Reader) (string, error) {
	// Read one byte past the maximum query plus CRLF to detect a truncated input.
	b, err := io.ReadAll(io.LimitReader(src, 303))
	value := string(b)
	if line, ok := strings.CutSuffix(value, "\n"); ok {
		value = strings.TrimSuffix(line, "\r")
	}
	return value, err
}

func (r *Remote) cli(args []string) error {
	if len(args) == 0 || len(args) == 1 && args[0] == "ui" {
		return r.ui()
	}
	if args[0] == "--help" || args[0] == "help" {
		fmt.Println(usage)
		return nil
	}
	if args[0] == "config" {
		if len(args) < 2 {
			return errors.New(configUsage)
		}
		a, err := parseAccess(args[2:])
		if err != nil {
			return err
		}
		value, err := a.config(args[1])
		if err != nil {
			return err
		}
		_, err = fmt.Println(value)
		return err
	}
	if args[0] == "mcp" && (len(args) == 1 || strings.HasPrefix(args[1], "-")) {
		a, err := parseAccess(args[1:])
		if err != nil {
			return err
		}
		return r.serve(a)
	}
	if len(args) == 1 && args[0] == "doctor" {
		return json.NewEncoder(os.Stdout).Encode(r.doctor())
	}
	if len(args) == 1 && args[0] == "devices" {
		return json.NewEncoder(os.Stdout).Encode(r.devices())
	}
	if len(args) == 3 && (args[0] == "pair-lg" || args[0] == "pair-samsung" || args[0] == "add-android") {
		err := r.add(args[1], Profile{strings.Split(args[0], "-")[1], args[2]})
		if err == nil {
			fmt.Println("Ready:", args[1])
		}
		return err
	}
	if len(args) == 2 && args[1] == "share" {
		return r.share(args[0], os.Stdin)
	}
	if len(args) < 2 {
		return errors.New(usage)
	}
	a := Action{TV: args[0], Op: args[1]}
	tail := args[2:]
	if len(tail) >= 2 && tail[0] == "--expect" {
		a.Expect = tail[1]
		tail = tail[2:]
	}
	var err error
	switch {
	case a.Op == "text" && len(tail) == 0:
		a.Value, err = readQuery(os.Stdin)
		if err != nil {
			return err
		}
	case a.Op == "move" && len(tail) == 2:
		a.X, err = strconv.Atoi(tail[0])
		if err == nil {
			a.Y, err = strconv.Atoi(tail[1])
		}
	case a.Op == "scroll" && len(tail) == 1:
		a.Y, err = strconv.Atoi(tail[0])
	case len(tail) == 1 && a.Op != "text":
		a.Value = tail[0]
	case len(tail) != 0:
		return errors.New(usage)
	}
	if err != nil {
		return errors.New("expected integer coordinates")
	}
	if a.Op == "screen" {
		if info, e := os.Stdout.Stat(); e != nil || info.Mode()&os.ModeCharDevice != 0 {
			return errors.New("redirect screen to a PNG file")
		}
	}
	out, err := r.run(context.Background(), a)
	if err != nil {
		return err
	}
	if b, ok := out["png"].([]byte); ok {
		_, err = os.Stdout.Write(b)
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}
