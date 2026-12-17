package main

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// Each TV SDK manages its own pairing and session.
// A single worker stays alive across MCP calls. No port or command shell.
//
//go:embed webos.py
var webOS string

//go:embed samsung.py
var tizen string

func python() string {
	if py := os.Getenv("TV_PILOT_PYTHON"); py != "" {
		return py
	}
	script, fallback := "bin/python", "python3"
	if runtime.GOOS == "windows" {
		script, fallback = "Scripts/python.exe", "python"
	}
	if binary, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(binary), ".venv", script)
		if st, e := os.Stat(candidate); e == nil && st.Mode().IsRegular() {
			return candidate
		}
	}
	return fallback
}

func (r *Remote) adapter(p Profile, name string) *worker {
	source := webOS
	if p.Driver == "samsung" {
		source = tizen
	}
	return &worker{source: source, host: p.Address, keyfile: filepath.Join(r.root, name+".key")}
}

type worker struct {
	source        string
	host, keyfile string
	cmd           *exec.Cmd
	input         io.WriteCloser
	output        *bufio.Scanner
}

func (d *worker) start() error {
	cmd := exec.Command(python(), "-I", "-u", "-X", "utf8", "-c", d.source, d.host, d.keyfile)
	hideConsole(cmd)
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		return errors.New("cannot start TV_PILOT_PYTHON")
	}
	d.input, d.output, d.cmd = in, bufio.NewScanner(out), cmd
	d.output.Buffer(nil, 1<<20)
	return nil
}
func (d *worker) Close() {
	if d.cmd != nil {
		d.input.Close()
		proc := d.cmd.Process
		force := time.AfterFunc(500*time.Millisecond, func() { _ = proc.Kill() })
		_ = d.cmd.Wait()
		force.Stop()
		d.cmd = nil
	}
}
func (d *worker) Do(ctx context.Context, a Action) (Result, error) {
	if d.cmd == nil {
		if err := d.start(); err != nil {
			return nil, err
		}
	}
	// Only the process handle is shared with the cancellation callback.
	proc := d.cmd.Process
	stop := context.AfterFunc(ctx, func() { _ = proc.Kill() })
	defer stop()
	if err := json.NewEncoder(d.input).Encode(a); err != nil {
		return nil, errors.New("TV connection closed")
	}
	if !d.output.Scan() {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("TV worker stopped; check Python and installed SDK")
	}
	var res Result
	if json.Unmarshal(d.output.Bytes(), &res) != nil {
		return nil, errors.New("invalid TV reply")
	}
	if msg, ok := res["error"].(string); ok {
		return nil, errors.New(msg)
	}
	return res, nil
}
