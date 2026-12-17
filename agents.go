package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const configUsage = "tv-pilot config codex|claude|cursor|antigravity|gemini|vscode|openai|stdio [--read-only] [--tv NAME]"

type access struct {
	ReadOnly bool
	TV       string
}

func parseAccess(flags []string) (access, error) {
	var a access
	for len(flags) > 0 {
		switch {
		case flags[0] == "--read-only" && !a.ReadOnly:
			a.ReadOnly = true
		case flags[0] == "--tv" && len(flags) > 1 && a.TV == "" && nameRE.MatchString(flags[1]):
			a.TV = flags[1]
			flags = flags[1:]
		default:
			return access{}, errors.New("expected [--read-only] [--tv NAME]")
		}
		flags = flags[1:]
	}
	return a, nil
}

func (a access) allows(name, op string) bool {
	if a.TV != "" && name != a.TV {
		return false
	}
	if !a.ReadOnly {
		return true
	}
	switch op {
	case "apps", "inputs", "focus", "status":
		return true
	}
	return false
}

func (a access) config(client string) (string, error) {
	path, err := os.Executable()
	if err != nil || !filepath.IsAbs(path) {
		return "", errors.New("cannot locate TV Pilot")
	}
	return a.render(client, path)
}

// Render a fragment only. Never read or overwrite another application's config.
func (a access) render(client, path string) (string, error) {
	if !utf8.ValidString(path) || strings.ContainsAny(path, "\x00\r\n\x7f") || (a.TV != "" && !nameRE.MatchString(a.TV)) {
		return "", errors.New("invalid executable path or TV name")
	}
	args := []string{"mcp"}
	if a.ReadOnly {
		args = append(args, "--read-only")
	}
	if a.TV != "" {
		args = append(args, "--tv", a.TV)
	}
	params := Result{"command": path, "args": args}
	var config any = params
	switch client {
	case "codex":
		// JSON strings and string arrays are valid TOML basic strings and arrays.
		cmd, _ := json.Marshal(path)
		list, _ := json.Marshal(args)
		return fmt.Sprintf("[mcp_servers.tv-pilot]\ncommand = %s\nargs = %s", cmd, list), nil
	case "cursor", "claude", "antigravity", "gemini":
		if client == "claude" || client == "cursor" {
			params["type"] = "stdio"
		}
		config = Result{"mcpServers": Result{"tv-pilot": params}}
	case "vscode":
		params["type"] = "stdio"
		config = Result{"servers": Result{"tv-pilot": params}}
	case "openai", "stdio":
		// Direct parameters for clients that start a subprocess themselves.
	default:
		return "", errors.New(configUsage)
	}
	data, err := json.MarshalIndent(config, "", "  ")
	return string(data), err
}
