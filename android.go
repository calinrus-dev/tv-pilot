package main

import (
	"bytes"
	"context"
	"errors"
	"image/png"
	"io"
	"os/exec"
	"regexp"
	"sort"
	"strings"
)

var adbKeys = map[string]string{
	"UP": "DPAD_UP", "DOWN": "DPAD_DOWN", "LEFT": "DPAD_LEFT", "RIGHT": "DPAD_RIGHT",
	"OK": "DPAD_CENTER", "BACK": "BACK", "HOME": "HOME", "MENU": "MENU",
	"PLAY": "MEDIA_PLAY", "PAUSE": "MEDIA_PAUSE", "STOP": "MEDIA_STOP",
	"VOLUP": "VOLUME_UP", "VOLDOWN": "VOLUME_DOWN", "MUTE": "VOLUME_MUTE",
}
var componentRE = regexp.MustCompile(`^([a-zA-Z0-9._]+)/[a-zA-Z0-9._]+$`)
var foregroundRE = regexp.MustCompile(`mCurrentFocus=[^\n]*? ([a-zA-Z0-9._]+)/`)

type android struct {
	serial string
	run    func(context.Context, ...string) ([]byte, error)
}

func (d *android) Close() {}
func (d *android) adb(ctx context.Context, args ...string) ([]byte, error) {
	if d.run != nil {
		return d.run(ctx, args...)
	}
	exe := adbPath()
	if exe == "" {
		return nil, errors.New("install Android Platform-Tools or set ANDROID_HOME")
	}
	cmd := exec.CommandContext(ctx, exe, append([]string{"-s", d.serial}, args...)...)
	hideConsole(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, errors.New("cannot start adb")
	}
	const max = 32 << 20
	buf, err := io.ReadAll(io.LimitReader(out, max+1))
	if err != nil || len(buf) > max {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("adb output exceeds limit or failed")
	}
	if cmd.Wait() != nil {
		return nil, errors.New("adb failed; check the authorized TV and serial")
	}
	return buf, nil
}
func (d *android) check(ctx context.Context) error {
	data, err := d.adb(ctx, "shell", "pm", "list", "features")
	if err != nil {
		return err
	}
	for _, line := range strings.Fields(string(data)) {
		if line == "feature:android.software.leanback" || line == "feature:android.hardware.type.television" {
			return nil
		}
	}
	return errors.New("selected device does not advertise Android TV features")
}
func (d *android) foreground(ctx context.Context) (string, error) {
	b, err := d.adb(ctx, "shell", "dumpsys", "window", "windows")
	if err != nil {
		return "", err
	}
	match := foregroundRE.FindSubmatch(b)
	if match == nil {
		return "", errors.New("foreground app unavailable")
	}
	return string(match[1]), nil
}

const launcher = "android.intent.category.LEANBACK_LAUNCHER"

func (d *android) Do(ctx context.Context, a Action) (Result, error) {
	if err := d.check(ctx); err != nil {
		return nil, err
	}
	if a.Op == "status" || a.Expect != "" {
		app, err := d.foreground(ctx)
		if err != nil {
			return nil, err
		}
		if a.Expect != "" && app != a.Expect {
			return nil, errors.New("foreground app changed")
		}
		if a.Op == "status" {
			return Result{"app": app}, nil
		}
	}
	switch a.Op {
	case "screen":
		data, err := d.adb(ctx, "exec-out", "screencap", "-p")
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width > 8192 || cfg.Height > 8192 {
			return nil, errors.New("invalid TV capture")
		}
		return Result{"png": data}, nil
	case "press":
		key, ok := adbKeys[a.Value]
		if !ok {
			return nil, errors.New("unknown Android key")
		}
		if _, err := d.adb(ctx, "shell", "input", "keyevent", "KEYCODE_"+key); err != nil {
			return nil, err
		}
	case "apps", "launch":
		b, err := d.adb(ctx, "shell", "cmd", "package", "query-activities", "--brief", "--components", "-a", "android.intent.action.MAIN", "-c", launcher)
		if err != nil {
			return nil, err
		}
		var ids []string
		for _, line := range strings.Fields(string(b)) {
			match := componentRE.FindStringSubmatch(line)
			if match == nil {
				continue
			}
			ids = append(ids, match[1])
			if a.Op == "launch" && a.Value == match[1] {
				v, e := d.adb(ctx, "shell", "am", "start", "-a", "android.intent.action.MAIN", "-c", launcher, "-n", line)
				if e != nil || bytes.Contains(v, []byte("Error")) {
					return nil, errors.New("Android launch failed")
				}
				return Result{"sent": true}, nil
			}
		}
		if a.Op == "launch" || len(ids) == 0 {
			return nil, errors.New("TV launcher entry not found")
		}
		sort.Strings(ids)
		return Result{"apps": ids}, nil
	default:
		return nil, errors.New("unsupported Android TV action")
	}
	return Result{"sent": true}, nil
}
