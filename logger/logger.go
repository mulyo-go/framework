package logger

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	LevelDebug   = "debug"
	LevelInfo    = "info"
	LevelWarning = "warning"
	LevelError   = "error"
	LevelFatal   = "fatal"

	FormatText = "text"
	FormatJSON = "json"
)

var levelPriority = map[string]int{
	LevelDebug:   0,
	LevelInfo:    1,
	LevelWarning: 2,
	LevelError:   3,
	LevelFatal:   4,
}

type cachedLogFile struct {
	date string
	file *os.File
}

var (
	logDir     string
	minLevel   = LevelDebug
	logFormat  = FormatText
	mu         sync.Mutex
	consoleLog = true
	dirReady   bool
	openFiles  = make(map[string]*cachedLogFile)
)

func init() {
	logDir = findProjectRoot()
}

// findProjectRoot mencari root project dari cwd dengan cara navigasi ke atas sampai menemukan go.mod
func findProjectRoot() string {
	dir, _ := os.Getwd()

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return filepath.Join(dir, "storage", "logs")
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}

	return filepath.Join("storage", "logs")
}

func SetLevel(level string) {
	mu.Lock()
	minLevel = strings.ToLower(strings.TrimSpace(level))
	mu.Unlock()
}

// SetFormat sets log output format ("text" or "json").
func SetFormat(format string) {
	f := strings.ToLower(strings.TrimSpace(format))
	if f != FormatJSON {
		f = FormatText
	}
	mu.Lock()
	logFormat = f
	mu.Unlock()
}

func SetDir(dir string) {
	if !filepath.IsAbs(dir) {
		root, _ := findProjectRootAbs()
		dir = filepath.Join(root, dir)
	}
	mu.Lock()
	closeAllFilesLocked()
	logDir = dir
	dirReady = false
	mu.Unlock()
}

func findProjectRootAbs() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return ".", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return dir, fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}

func SetConsole(on bool) {
	mu.Lock()
	consoleLog = on
	mu.Unlock()
}

// Close menutup semua file handle log yang sedang terbuka (untuk graceful shutdown / testing).
func Close() {
	mu.Lock()
	defer mu.Unlock()
	closeAllFilesLocked()
}

func closeAllFilesLocked() {
	for k, cf := range openFiles {
		if cf != nil && cf.file != nil {
			_ = cf.file.Close()
		}
		delete(openFiles, k)
	}
}

func getLogFileLocked(level, date string) (*os.File, error) {
	key := strings.ToLower(level)
	if cf, ok := openFiles[key]; ok && cf.date == date && cf.file != nil {
		return cf.file, nil
	}
	if cf, ok := openFiles[key]; ok && cf.file != nil {
		_ = cf.file.Close()
		delete(openFiles, key)
	}
	if !dirReady {
		if err := os.MkdirAll(logDir, 0755); err != nil {
			return nil, err
		}
		dirReady = true
	}
	filename := fmt.Sprintf("%s-%s.log", key, date)
	f, err := os.OpenFile(filepath.Join(logDir, filename), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, err
	}
	openFiles[key] = &cachedLogFile{date: date, file: f}
	return f, nil
}

func callerInfo(skip int) string {
	_, file, line, ok := runtime.Caller(skip)
	if !ok {
		return "???:0"
	}
	return fmt.Sprintf("%s:%d", filepath.Base(file), line)
}

func writeLog(level, message string, context ...map[string]interface{}) {
	mu.Lock()
	if levelPriority[level] < levelPriority[minLevel] {
		mu.Unlock()
		return
	}
	shouldConsole := consoleLog
	format := logFormat
	mu.Unlock()

	now := time.Now()
	timestamp := now.Format("2006-01-02 15:04:05")
	date := now.Format("2006-01-02")
	caller := callerInfo(3)

	var line string
	if format == FormatJSON {
		entry := map[string]interface{}{
			"timestamp": now.Format(time.RFC3339),
			"level":     strings.ToUpper(level),
			"caller":    caller,
			"message":   message,
		}
		if len(context) > 0 && len(context[0]) > 0 {
			entry["context"] = context[0]
		}
		if b, err := json.Marshal(entry); err == nil {
			line = string(b)
		}
	}
	if line == "" {
		var sb strings.Builder
		sb.WriteString(fmt.Sprintf("[%s] %s.%s: %s", timestamp, strings.ToUpper(level), caller, message))
		if len(context) > 0 && len(context[0]) > 0 {
			sb.WriteString(" |")
			for k, v := range context[0] {
				sb.WriteString(fmt.Sprintf(" %s=%v", k, v))
			}
		}
		line = sb.String()
	}

	mu.Lock()
	if f, err := getLogFileLocked(level, date); err == nil {
		_, _ = f.WriteString(line + "\n")
	}
	mu.Unlock()

	if shouldConsole {
		log.Println(line)
	}

	if level == LevelFatal {
		Close()
		os.Exit(1)
	}
}

func Debug(message string, context ...map[string]interface{}) {
	writeLog(LevelDebug, message, context...)
}

func Info(message string, context ...map[string]interface{}) {
	writeLog(LevelInfo, message, context...)
}

func Warning(message string, context ...map[string]interface{}) {
	writeLog(LevelWarning, message, context...)
}

func Error(message string, context ...map[string]interface{}) {
	writeLog(LevelError, message, context...)
}

func Fatal(message string, context ...map[string]interface{}) {
	writeLog(LevelFatal, message, context...)
}

func Debugf(format string, args ...interface{}) {
	writeLog(LevelDebug, fmt.Sprintf(format, args...))
}

func Infof(format string, args ...interface{}) {
	writeLog(LevelInfo, fmt.Sprintf(format, args...))
}

func Warningf(format string, args ...interface{}) {
	writeLog(LevelWarning, fmt.Sprintf(format, args...))
}

func Errorf(format string, args ...interface{}) {
	writeLog(LevelError, fmt.Sprintf(format, args...))
}

func Fatalf(format string, args ...interface{}) {
	writeLog(LevelFatal, fmt.Sprintf(format, args...))
}
