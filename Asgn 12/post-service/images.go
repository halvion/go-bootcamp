package main

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
)

const (
	maxUpload  = 10 << 20
	thumbWidth = 320
)

var errBadImage = errors.New("file must be a jpeg or png image up to 10mb")

func saveImages(fh *multipart.FileHeader, id string) (string, string, error) {
	if fh.Size > maxUpload {
		return "", "", errBadImage
	}
	f, err := fh.Open()
	if err != nil {
		return "", "", err
	}
	defer f.Close()

	raw, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil {
		return "", "", err
	}
	if len(raw) > maxUpload {
		return "", "", errBadImage
	}
	src, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", "", errBadImage
	}

	ext := map[string]string{"jpeg": ".jpg", "png": ".png"}[format]
	if ext == "" {
		return "", "", errBadImage
	}
	if err := os.MkdirAll(imageDir, 0o755); err != nil {
		return "", "", err
	}

	original := id + ext
	if err := writeFile(original, raw); err != nil {
		return "", "", err
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, thumbnail(src), &jpeg.Options{Quality: 80}); err != nil {
		return "", "", err
	}
	thumb := id + "_thumb.jpg"
	if err := writeFile(thumb, buf.Bytes()); err != nil {
		os.Remove(filepath.Join(imageDir, original))
		return "", "", err
	}
	return original, thumb, nil
}

func thumbnail(src image.Image) image.Image {
	b := src.Bounds()
	if b.Dx() <= thumbWidth {
		return src
	}
	h := b.Dy() * thumbWidth / b.Dx()
	dst := image.NewRGBA(image.Rect(0, 0, thumbWidth, max(h, 1)))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

func writeFile(name string, data []byte) error {
	path := filepath.Join(imageDir, name)
	tmp, err := os.CreateTemp(imageDir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func removeImages(p Post) {
	os.Remove(filepath.Join(imageDir, p.Image))
	os.Remove(filepath.Join(imageDir, p.Thumb))
}
