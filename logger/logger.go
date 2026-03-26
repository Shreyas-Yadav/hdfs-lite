package logger

import (
	"fmt"
	"log"
	"os"
	"strings"
)

// Level represents the severity of a log message.
type Level int

const (
	DEBUG Level = iota
	INFO
	WARN
	ERROR
)

func (l Level) String() string {
	switch l {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO "
	case WARN:
		return "WARN "
	case ERROR:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// ParseLevel converts a string like "debug" or "INFO" to a Level.
// Defaults to INFO if the string is not recognized.
func ParseLevel(s string) Level {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return DEBUG
	case "WARN":
		return WARN
	case "ERROR":
		return ERROR
	default:
		return INFO
	}
}

// Logger is a leveled logger tagged with a component name.
type Logger struct {
	component string
	level     Level
	log       *log.Logger
}

// New creates a Logger for the given component (e.g. "controller", "storagenode", "client").
// Default level is INFO.
func New(component string) *Logger {
	return &Logger{
		component: component,
		level:     INFO,
		log:       log.New(os.Stderr, "", log.Ldate|log.Ltime),
	}
}

// SetLevel changes the minimum level that gets printed.
func (l *Logger) SetLevel(level Level) {
	l.level = level
}

// SetOutputFile redirects all log output to the given file path.
// The file is created if it does not exist, and appended to if it does.
// After this call, nothing is printed to the console.
func (l *Logger) SetOutputFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open log file %s: %w", path, err)
	}
	l.log.SetOutput(f)
	return nil
}

// Debug logs at DEBUG level — detailed internal state, only useful when diagnosing problems.
func (l *Logger) Debug(format string, args ...any) {
	if l.level <= DEBUG {
		l.print(DEBUG, format, args...)
	}
}

// Info logs at INFO level — normal operational messages.
func (l *Logger) Info(format string, args ...any) {
	if l.level <= INFO {
		l.print(INFO, format, args...)
	}
}

// Warn logs at WARN level — unexpected situations that are not errors yet.
func (l *Logger) Warn(format string, args ...any) {
	if l.level <= WARN {
		l.print(WARN, format, args...)
	}
}

// Error logs at ERROR level — failures that the system can still recover from.
func (l *Logger) Error(format string, args ...any) {
	if l.level <= ERROR {
		l.print(ERROR, format, args...)
	}
}

// Fatal logs at ERROR level to both the log file and stderr (so the user always
// sees it on the terminal even when logs are redirected to a file), then exits.
func (l *Logger) Fatal(format string, args ...any) {
	l.print(ERROR, format, args...)
	msg := fmt.Sprintf(format, args...)
	fmt.Fprintf(os.Stderr, "[FATAL] [%s] %s\n", l.component, msg)
	os.Exit(1)
}

// print formats and writes the log line.
// Output format: 2026/03/26 12:00:00 [INFO ] [controller] message
func (l *Logger) print(level Level, format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	l.log.Printf("[%s] [%s] %s", level, l.component, msg)
}
