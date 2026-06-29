package betterenv

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Get returns the value of key, or fallback if unset or empty.
func Get(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// GetRequired returns the value of key or an error if unset.
func GetRequired(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", &MissingError{Keys: []string{key}}
	}
	return v, nil
}

// GetInt parses key as int. Returns fallback on missing or parse error.
func GetInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

// GetInt64 parses key as int64. Returns fallback on missing or parse error.
func GetInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

// GetFloat64 parses key as float64. Returns fallback on missing or parse error.
func GetFloat64(key string, fallback float64) float64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

// GetBool parses key as bool. Accepts 1/0, true/false, yes/no, on/off (case-insensitive).
func GetBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

// GetDuration parses key as time.Duration (e.g. "5s", "1h30m").
// Returns fallback on missing or parse error.
func GetDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}

// GetSlice splits key by sep and trims each element. Returns fallback if unset.
func GetSlice(key, sep string, fallback []string) []string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	parts := strings.Split(v, sep)
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			result = append(result, t)
		}
	}
	return result
}

// GetMap splits key by sep, then splits each element by kvSep into key=value pairs.
func GetMap(key, sep, kvSep string, fallback map[string]string) map[string]string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	m := make(map[string]string)
	for _, pair := range strings.Split(v, sep) {
		pair = strings.TrimSpace(pair)
		k, val, ok := strings.Cut(pair, kvSep)
		if ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(val)
		}
	}
	if len(m) == 0 {
		return fallback
	}
	return m
}
