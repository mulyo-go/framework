package logger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJSONLogFormat(t *testing.T) {
	dir := t.TempDir()
	SetDir(dir)
	SetConsole(false)
	SetFormat(FormatJSON)
	defer func() {
		SetFormat(FormatText)
		Close()
	}()

	Info("json log entry", map[string]interface{}{"request_id": "req-999"})
	Close()

	filename := filepath.Join(dir, "info-"+time.Now().Format("2006-01-02")+".log")
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("failed to read log file: %v", err)
	}

	line := strings.TrimSpace(string(data))
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(line), &parsed); err != nil {
		t.Fatalf("expected valid JSON log line, got %q: %v", line, err)
	}
	if parsed["message"] != "json log entry" {
		t.Fatalf("unexpected log message: %v", parsed["message"])
	}
}
