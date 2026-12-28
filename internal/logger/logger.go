package logger

import (
	"encoding/json"
	"io"
	"log"
	"os"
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
	mu   sync.Mutex
	out  io.Writer
	level Level
	json bool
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
		if os.Getenv("ATLAS_LOG_LEVEL") == "debug" {
			level = LevelWarn // placeholder; real debug handling below
		}
		jsonOut := os.Getenv("ATLAS_LOG_FORMAT") == "json"
		globalLogger = New(os.Stdout, level, jsonOut)
	})
	return globalLogger
}

// Info logs an informational event.
func (l *Logger) Info(msg string, fields ...any) {
	l.log(LevelInfo, msg, fields...)
}

// Warn logs a warning event.
func (l *Logger) Warn(msg string, fields ...any) {
	l.log(LevelWarn, msg, fields...)
}

// Error logs an error event.
func (l *Logger) Error(msg string, fields ...any) {
	l.log(LevelError, msg, fields...)
}

// Fatal logs a fatal event and exits.
func (l *Logger) Fatal(msg string, fields ...any) {
	l.log(LevelFatal, msg, fields...)
	os.Exit(1)
}

func (l *Logger) log(level Level, msg string, fields ...any) {
	if level < l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.json {
		entry := map[string]any{
			"level": levelString(level),
			"msg":   msg,
		}
		for i := 0; i < len(fields); i += 2 {
			if i+1 < len(fields) {
				entry[fields[i].(string)] = fields[i+1]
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
	var s string
	for i := 0; i < len(fields); i += 2 {
		if i+1 < len(fields) {
			if s != "" {
				s += " "
			}
			s += fields[i].(string) + "="
			s += renderValue(fields[i+1])
		}
	}
	return s
}

func renderValue(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case error:
		return val.Error()
	default:
		return ""
	}
}
