package log

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rs/zerolog"
)

var logger zerolog.Logger

// Init initializes the logger with file output and optional console output.
func Init(verbose bool) error {
	logDir, err := logDirectory()
	if err != nil {
		return fmt.Errorf("creating log directory: %w", err)
	}

	filename := fmt.Sprintf("guided-project-%s.log", time.Now().Format("2006-01-02"))
	logPath := filepath.Join(logDir, filename)

	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return fmt.Errorf("opening log file: %w", err)
	}

	if verbose {
		consoleWriter := zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: "15:04:05"}
		multi := zerolog.MultiLevelWriter(file, consoleWriter)
		logger = zerolog.New(multi).With().Timestamp().Logger().Level(zerolog.DebugLevel)
	} else {
		logger = zerolog.New(file).With().Timestamp().Logger().Level(zerolog.InfoLevel)
	}

	// Cleanup old logs
	go cleanOldLogs(logDir, 7)

	return nil
}

// Info logs an info message.
func Info(msg string) {
	logger.Info().Msg(msg)
}

// Infof logs a formatted info message.
func Infof(format string, args ...interface{}) {
	logger.Info().Msgf(format, args...)
}

// Warn logs a warning message.
func Warn(msg string) {
	logger.Warn().Msg(msg)
}

// Warnf logs a formatted warning message.
func Warnf(format string, args ...interface{}) {
	logger.Warn().Msgf(format, args...)
}

// Error logs an error message.
func Error(msg string, err error) {
	logger.Error().Err(err).Msg(msg)
}

// Errorf logs a formatted error message.
func Errorf(format string, args ...interface{}) {
	logger.Error().Msgf(format, args...)
}

// Debug logs a debug message.
func Debug(msg string) {
	logger.Debug().Msg(msg)
}

// Debugf logs a formatted debug message.
func Debugf(format string, args ...interface{}) {
	logger.Debug().Msgf(format, args...)
}

// LogLLMRequest logs an LLM API request (sanitized).
func LogLLMRequest(provider, model, url string, messageCount int) {
	logger.Info().
		Str("provider", provider).
		Str("model", model).
		Str("url", url).
		Int("messages", messageCount).
		Msg("LLM request")
}

// LogLLMResponse logs an LLM API response (sanitized).
func LogLLMResponse(statusCode int, duration time.Duration, tokensUsed int) {
	logger.Info().
		Int("status", statusCode).
		Dur("duration", duration).
		Int("tokens", tokensUsed).
		Msg("LLM response")
}

// SanitizeHeaders removes sensitive headers from a map.
func SanitizeHeaders(headers map[string]string) map[string]string {
	sanitized := make(map[string]string, len(headers))
	sensitiveKeys := []string{"authorization", "x-api-key", "api-key"}

	for k, v := range headers {
		isSensitive := false
		for _, sk := range sensitiveKeys {
			if strings.EqualFold(k, sk) {
				isSensitive = true
				break
			}
		}
		if isSensitive {
			sanitized[k] = "***REDACTED***"
		} else {
			sanitized[k] = v
		}
	}
	return sanitized
}

func logDirectory() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".guided-project", "logs")
	return dir, os.MkdirAll(dir, 0700)
}

func cleanOldLogs(dir string, keepDays int) {
	cutoff := time.Now().AddDate(0, 0, -keepDays)

	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}
