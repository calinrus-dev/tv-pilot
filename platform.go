package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Desktop clients often have a shorter PATH than a login shell.
func adbPath() string {
	if name, err := exec.LookPath("adb"); err == nil && filepath.IsAbs(name) {
		return name
	}
	roots := []string{os.Getenv("ANDROID_HOME"), os.Getenv("ANDROID_SDK_ROOT")}
	if home, err := os.UserHomeDir(); err == nil {
		switch runtime.GOOS {
		case "darwin":
			roots = append(roots, filepath.Join(home, "Library", "Android", "sdk"))
		case "windows":
			if local := os.Getenv("LOCALAPPDATA"); local != "" {
				roots = append(roots, filepath.Join(local, "Android", "Sdk"))
			}
		default:
			roots = append(roots, filepath.Join(home, "Android", "Sdk"))
		}
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		path := filepath.Join(root, "platform-tools", "adb")
		if runtime.GOOS == "windows" {
			path += ".exe"
		}
		if exe, err := exec.LookPath(path); err == nil {
			return exe
		}
	}
	return ""
}

// Offline diagnostics. Do not query devices, print identifiers or enumerate
// other clients' configuration files.
func (r *Remote) doctor() Result {
	checks := Result{"version": version, "os": runtime.GOOS, "arch": runtime.GOARCH,
		"profiles": len(r.devices()["devices"].([]Result)), "adb": adbPath() != "",
		"python": false, "lg": false, "samsung": false}
	const probe = `import importlib, json, sys
def available(name, attr):
    try:
        return hasattr(importlib.import_module(name), attr)
    except Exception:
        return False
print(json.dumps({"python": sys.version_info >= (3,12),
                  "lg": available("aiowebostv", "WebOsClient"),
                  "samsung": available("samsungtvws", "SamsungTVWS")}))`
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, python(), "-I", "-X", "utf8", "-c", probe)
	hideConsole(cmd)
	if b, err := cmd.Output(); err == nil {
		var status map[string]bool
		if json.Unmarshal(b, &status) == nil {
			for _, k := range []string{"python", "lg", "samsung"} {
				checks[k] = status[k]
			}
		}
	}
	return checks
}
