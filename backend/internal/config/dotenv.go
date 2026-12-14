package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
)

// ParseDotEnv parses a .env file. Supported syntax:
//
//	KEY=value
//	KEY=value   # inline comment
//	export KEY=value
//	KEY="quoted # not a comment"
//	KEY='single quoted'
//
// Blank lines and lines starting with '#' are ignored.
func ParseDotEnv(r io.Reader) (map[string]string, error) {
	values := make(map[string]string)
	scanner := bufio.NewScanner(r)
	lineNo := 0

	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, raw, ok := strings.Cut(line, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" || strings.ContainsAny(key, " \t") {
			return nil, fmt.Errorf("satır %d: geçersiz biçim, KEY=value bekleniyordu", lineNo)
		}

		// KEY=   # yorum → boş değer: başta boşluktan sonra gelen '#' bir yorumdur
		// (shell, docker compose ve python-dotenv ile aynı).
		trimmed := strings.TrimSpace(raw)
		if strings.HasPrefix(trimmed, "#") && trimmed != raw {
			trimmed = ""
		}
		value, err := parseValue(trimmed)
		if err != nil {
			return nil, fmt.Errorf("satır %d (%s): %w", lineNo, key, err)
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf(".env okunamadı: %w", err)
	}
	return values, nil
}

func parseValue(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	if quote := raw[0]; quote == '"' || quote == '\'' {
		end := strings.IndexByte(raw[1:], quote)
		if end < 0 {
			return "", errors.New("kapatılmamış tırnak")
		}
		return raw[1 : end+1], nil
	}
	// Unquoted: an inline comment starts at whitespace followed by '#'.
	for i := 1; i < len(raw); i++ {
		if raw[i] == '#' && (raw[i-1] == ' ' || raw[i-1] == '\t') {
			return strings.TrimSpace(raw[:i]), nil
		}
	}
	return raw, nil
}

// LoadDotEnvFile reads the first existing file among paths.
// It returns the loaded path, or "" when none of the files exist.
func LoadDotEnvFile(paths ...string) (map[string]string, string, error) {
	for _, path := range paths {
		f, err := os.Open(path) //nolint:gosec // Paths come from the developer's own configuration.
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "", fmt.Errorf("%s açılamadı: %w", path, err)
		}
		values, err := ParseDotEnv(f)
		closeErr := f.Close()
		if err != nil {
			return nil, "", fmt.Errorf("%s: %w", path, err)
		}
		if closeErr != nil {
			return nil, "", fmt.Errorf("%s kapatılamadı: %w", path, closeErr)
		}
		return values, path, nil
	}
	return map[string]string{}, "", nil
}

// MergeEnviron overlays process environment variables (KEY=VALUE form, as
// returned by os.Environ) on top of .env values. Real environment variables
// always win over .env file values.
func MergeEnviron(dotenv map[string]string, environ []string) map[string]string {
	merged := make(map[string]string, len(dotenv)+len(environ))
	for k, v := range dotenv {
		merged[k] = v
	}
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok {
			merged[k] = v
		}
	}
	return merged
}
