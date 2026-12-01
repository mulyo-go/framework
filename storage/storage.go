package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Disk defines a unified file storage abstraction.
type Disk interface {
	Put(relPath string, data []byte) error
	Get(relPath string) ([]byte, error)
	Delete(relPath string) error
	Exists(relPath string) bool
	URL(relPath string) string
}

// LocalDisk implements Disk on the local filesystem.
type LocalDisk struct {
	RootDir   string
	URLPrefix string
}

// Public returns the default public disk (./storage/public -> /storage/...).
func Public() *LocalDisk {
	return &LocalDisk{
		RootDir:   filepath.Join("storage", "public"),
		URLPrefix: "/storage",
	}
}

// Private returns the default private disk (./storage/private).
func Private() *LocalDisk {
	return &LocalDisk{
		RootDir:   filepath.Join("storage", "private"),
		URLPrefix: "",
	}
}

func (d *LocalDisk) resolveSafePath(relPath string) (string, error) {
	norm := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	for _, seg := range strings.Split(norm, "/") {
		if seg == ".." {
			return "", errors.New("path traversal detected")
		}
	}
	cleaned := strings.TrimPrefix(path.Clean("/"+norm), "/")
	if cleaned == "" || cleaned == "." {
		return "", errors.New("invalid storage path")
	}
	rootAbs, err := filepath.Abs(d.RootDir)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(filepath.Join(rootAbs, filepath.FromSlash(cleaned)))
	if err != nil {
		return "", err
	}
	if targetAbs != rootAbs && !strings.HasPrefix(targetAbs, rootAbs+string(os.PathSeparator)) {
		return "", errors.New("path traversal detected")
	}
	return targetAbs, nil
}

func (d *LocalDisk) Put(relPath string, data []byte) error {
	target, err := d.resolveSafePath(relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	return os.WriteFile(target, data, 0644)
}

func (d *LocalDisk) Get(relPath string) ([]byte, error) {
	target, err := d.resolveSafePath(relPath)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(target)
}

func (d *LocalDisk) Delete(relPath string) error {
	target, err := d.resolveSafePath(relPath)
	if err != nil {
		return err
	}
	err = os.Remove(target)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (d *LocalDisk) Exists(relPath string) bool {
	target, err := d.resolveSafePath(relPath)
	if err != nil {
		return false
	}
	info, err := os.Stat(target)
	return err == nil && !info.IsDir()
}

func (d *LocalDisk) URL(relPath string) string {
	cleaned := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(relPath, "\\", "/")), "/")
	if d.URLPrefix == "" {
		return cleaned
	}
	return strings.TrimRight(d.URLPrefix, "/") + "/" + cleaned
}

// UploadOptions configures secure multipart file upload validation.
type UploadOptions struct {
	Subdir      string
	MaxBytes    int64
	AllowedExts []string
	AllowedMIME []string
}

// SaveUpload validates size, extension, and magic-byte MIME type before saving to disk.
func (d *LocalDisk) SaveUpload(fh *multipart.FileHeader, opts UploadOptions) (string, error) {
	if fh == nil {
		return "", errors.New("file header is nil")
	}
	if opts.MaxBytes > 0 && fh.Size > opts.MaxBytes {
		return "", fmt.Errorf("file size %d exceeds maximum %d bytes", fh.Size, opts.MaxBytes)
	}

	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if len(opts.AllowedExts) > 0 {
		ok := false
		for _, allowed := range opts.AllowedExts {
			if strings.EqualFold(ext, allowed) || strings.EqualFold(ext, "."+strings.TrimPrefix(allowed, ".")) {
				ok = true
				break
			}
		}
		if !ok {
			return "", fmt.Errorf("file extension %q is not allowed", ext)
		}
	}

	f, err := fh.Open()
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	limit := opts.MaxBytes
	if limit <= 0 {
		limit = 20 << 20 // 20MB default safety cap
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", err
	}
	if int64(len(data)) > limit {
		return "", fmt.Errorf("file exceeds maximum allowed size (%d bytes)", limit)
	}

	if len(opts.AllowedMIME) > 0 {
		detected := http.DetectContentType(data)
		ok := false
		for _, m := range opts.AllowedMIME {
			if strings.HasPrefix(detected, m) {
				ok = true
				break
			}
		}
		if !ok {
			return "", fmt.Errorf("detected MIME type %q is not allowed", detected)
		}
	}

	b := make([]byte, 12)
	_, _ = rand.Read(b)
	filename := hex.EncodeToString(b) + ext
	relPath := filename
	if opts.Subdir != "" {
		relPath = strings.Trim(strings.ReplaceAll(opts.Subdir, "\\", "/"), "/") + "/" + filename
	}

	if err := d.Put(relPath, data); err != nil {
		return "", err
	}
	return relPath, nil
}
