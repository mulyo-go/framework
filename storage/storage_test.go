package storage

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalDiskAndPathTraversal(t *testing.T) {
	d := &LocalDisk{RootDir: t.TempDir(), URLPrefix: "/storage"}

	if err := d.Put("docs/hello.txt", []byte("world")); err != nil {
		t.Fatalf("Put failed: %v", err)
	}
	if !d.Exists("docs/hello.txt") {
		t.Fatal("expected docs/hello.txt to exist")
	}
	got, err := d.Get("docs/hello.txt")
	if err != nil || string(got) != "world" {
		t.Fatalf("Get = %q err=%v", string(got), err)
	}
	if d.URL("docs/hello.txt") != "/storage/docs/hello.txt" {
		t.Fatalf("unexpected URL: %q", d.URL("docs/hello.txt"))
	}
	if err := d.Delete("docs/hello.txt"); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if d.Exists("docs/hello.txt") {
		t.Fatal("expected file to be deleted")
	}

	// Path traversal blocked
	if err := d.Put("../../etc/passwd", []byte("x")); err == nil {
		t.Fatal("expected path traversal error")
	}
}

func TestSaveUploadValidation(t *testing.T) {
	d := &LocalDisk{RootDir: t.TempDir(), URLPrefix: "/storage"}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, _ := writer.CreateFormFile("file", "avatar.txt")
	_, _ = part.Write([]byte("plain text"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/upload", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if err := req.ParseMultipartForm(1 << 20); err != nil {
		t.Fatal(err)
	}
	fh := req.MultipartForm.File["file"][0]

	// Disallowed extension
	if _, err := d.SaveUpload(fh, UploadOptions{AllowedExts: []string{".png"}}); err == nil {
		t.Fatal("expected disallowed extension error")
	}

	// Allowed extension + MIME
	rel, err := d.SaveUpload(fh, UploadOptions{
		Subdir:      "avatars",
		MaxBytes:    1024,
		AllowedExts: []string{".txt"},
		AllowedMIME: []string{"text/plain"},
	})
	if err != nil || !d.Exists(rel) {
		t.Fatalf("SaveUpload failed: rel=%q err=%v", rel, err)
	}
}
