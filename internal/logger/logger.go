package logger

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
)

// Level is a logging severity level.
type Level int

const (
	LevelInfo Level = iota
	LevelWarn
	LevelError
	LevelFatal
)

// Logger is a leveled structured logger.
type Logger struct {
	mu    sync.Mutex
	out   io.Writer
	level Level
	json  bool
}

var (
	globalLogger *Logger
	loggerOnce   sync.Once
)

// New creates a new Logger writing to w. If json is true, output is JSON.
func New(w io.Writer, level Level, json bool) *Logger {
	return &Logger{out: w, level: level, json: json}
}

// Get returns the global logger instance.
func Get() *Logger {
	loggerOnce.Do(func() {
		level := LevelInfo
		switch strings.ToLower(os.Getenv("ATLAS_LOG_LEVEL")) {
		case "debug", "warn":
			level = LevelWarn
		case "error":
			level = LevelError
		}
		jsonOut := os.Getenv("ATLAS_LOG_FORMAT") == "json"
		globalLogger = New(os.Stdout, level, jsonOut)
	})
	return globalLogger
}

// Info logs an informational event with optional key=value fields.
func (l *Logger) Info(msg string, fields ...any) {
	l.log(LevelInfo, msg, fields...)
}

// Warn logs a warning event with optional key=value fields.
func (l *Logger) Warn(msg string, fields ...any) {
	l.log(LevelWarn, msg, fields...)
}

// Error logs an error event with optional key=value fields.
func (l *Logger) Error(msg string, fields ...any) {
	l.log(LevelError, msg, fields...)
}

// Fatal logs a fatal event and exits.
func (l *Logger) Fatal(msg string, fields ...any) {
	l.log(LevelFatal, msg, fields...)
	os.Exit(1)
}

// Infof logs a formatted informational event.
func (l *Logger) Infof(format string, args ...any) {
	l.log(LevelInfo, fmt.Sprintf(format, args...))
}

// Warnf logs a formatted warning event.
func (l *Logger) Warnf(format string, args ...any) {
	l.log(LevelWarn, fmt.Sprintf(format, args...))
}

// Errorf logs a formatted error event.
func (l *Logger) Errorf(format string, args ...any) {
	l.log(LevelError, fmt.Sprintf(format, args...))
}

// Fatalf logs a formatted fatal event and exits.
func (l *Logger) Fatalf(format string, args ...any) {
	l.log(LevelFatal, fmt.Sprintf(format, args...))
	os.Exit(1)
}

func (l *Logger) log(level Level, msg string, fields ...any) {
	if level < l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	// Add caller info for non-JSON mode
	if !l.json {
		_, file, line, ok := runtime.Caller(2)
		if ok {
			parts := strings.Split(file, "/")
			file = parts[len(parts)-1]
			msg = fmt.Sprintf("%s:%d %s", file, line, msg)
		}
	}

	if l.json {
		entry := map[string]any{
			"level": levelString(level),
			"msg":   msg,
		}
		for i := 0; i < len(fields); i += 2 {
			if i+1 < len(fields) {
				key, ok := fields[i].(string)
				if ok {
					entry[key] = fields[i+1]
				}
			}
		}
		b, _ := json.Marshal(entry)
		l.out.Write(append(b, '\n'))
	} else {
		prefix := levelString(level)
		if len(fields) > 0 {
			msg += " " + fmtFields(fields)
		}
		log.Printf("[%s] %s", prefix, msg)
	}
}

func levelString(level Level) string {
	switch level {
	case LevelInfo:
		return "INFO"
	case LevelWarn:
		return "WARN"
	case LevelError:
		return "ERROR"
	case LevelFatal:
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}

func fmtFields(fields []any) string {
	var sb strings.Builder
	for i := 0; i < len(fields); i += 2 {
		if i+1 < len(fields) {
			if sb.Len() > 0 {
				sb.WriteString(" ")
			}
			key, ok := fields[i].(string)
			if ok {
				sb.WriteString(key)
				sb.WriteString("=")
				sb.WriteString(renderValue(fields[i+1]))
			}
		}
	}
	return sb.String()
}

func renderValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case error:
		return val.Error()
	case fmt.Stringer:
		return val.String()
	default:
		return fmt.Sprintf("%v", val)
	}
}
