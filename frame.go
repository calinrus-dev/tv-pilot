package main

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"time"
)

// The agent cannot name files or request a new LG capture. A human pipes a
// single image to the CLI. Re-encoding removes EXIF and other metadata.
func (r *Remote) share(name string, src io.Reader) error {
	p, err := r.load(name)
	if err != nil {
		return err
	}
	if p.Driver != "lg" {
		return errors.New("share is for LG profiles only")
	}
	const limit = 12 << 20
	b, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil || len(b) > limit {
		return errors.New("image too large (12 MiB limit)")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 4096 || cfg.Height > 4096 || cfg.Width*cfg.Height > 9000000 {
		return errors.New("expected JPEG or PNG up to 9 megapixels and 4096 pixels per side")
	}
	im, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return errors.New("invalid image")
	}
	f, err := os.CreateTemp(r.root, ".frame-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = png.Encode(f, im)
	if ce := f.Close(); err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(r.root, name+".png"))
}
func (r *Remote) consume(name string) (Result, error) {
	path := filepath.Join(r.root, name+".png")
	// Claim by atomic rename so concurrent processes cannot consume the same frame.
	tmp, err := os.CreateTemp(r.root, ".once-*")
	if err != nil {
		return nil, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	if os.Rename(path, tmp.Name()) != nil {
		return nil, errors.New("no native LG screenshot; ask user for tv-pilot NAME share < screenshot.jpg")
	}
	st, err := os.Lstat(tmp.Name())
	if err != nil || !st.Mode().IsRegular() || st.Size() > 40<<20 || time.Since(st.ModTime()) > 2*time.Minute || st.ModTime().After(time.Now()) {
		return nil, errors.New("stale or invalid image; share a fresh one")
	}
	data, err := os.ReadFile(tmp.Name())
	if err != nil {
		return nil, err
	}
	return Result{"png": data}, nil
}
