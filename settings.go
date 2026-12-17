package main

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

type settings struct {
	BaseURL string
	Key     string
}

type pluginState struct {
	sync.RWMutex
	active    bool
	cfg       settings
	configErr string
}

var state pluginState

func resetState() {
	state.Lock()
	state.active = false
	state.cfg = settings{}
	state.configErr = ""
	state.Unlock()
}

func setInertState() {
	state.Lock()
	state.active = false
	state.cfg = settings{}
	state.configErr = ""
	state.Unlock()
}

func setActiveState(cfg settings) {
	state.Lock()
	state.active = true
	state.cfg = cfg
	state.configErr = ""
	state.Unlock()
}

func setActiveErrorState(message string) {
	state.Lock()
	state.active = true
	state.cfg = settings{}
	state.configErr = message
	state.Unlock()
}

func snapshotState() (bool, settings, string) {
	state.RLock()
	defer state.RUnlock()
	return state.active, state.cfg, state.configErr
}

func applyInstanceConfig(configYAML []byte) {
	if len(bytes.TrimSpace(configYAML)) == 0 {
		setInertState()
		return
	}
	entries, err := parseYAMLMapping(configYAML)
	if err != nil {
		setActiveErrorState("invalid instance config: " + err.Error())
		return
	}
	enabled := false
	if entry, ok := entries["enabled"]; ok {
		if entry.block {
			setActiveErrorState("invalid instance config: enabled must be a scalar boolean")
			return
		}
		parsed, errParse := parseYAMLBool(entry.scalar)
		if errParse != nil {
			setActiveErrorState("invalid instance config: enabled must be true or false")
			return
		}
		enabled = parsed
	}
	if !enabled {
		setInertState()
		return
	}
	cfg, errResolve := resolveSettings(entries)
	if errResolve != nil {
		setActiveErrorState(errResolve.Error())
		return
	}
	setActiveState(cfg)
}

func resolveSettings(entries map[string]yamlEntry) (settings, error) {
	baseRaw := os.Getenv("CHATGPT_UPSTREAM_BASE_URL")
	if entry, ok := entries["base-url"]; ok {
		if entry.block {
			return settings{}, errors.New("base-url must be a scalar URL")
		}
		baseRaw = entry.scalar
	} else if strings.TrimSpace(baseRaw) == "" {
		return settings{}, errors.New("base URL is not configured; set plugins.configs.chatgpt-upstream.base-url or CHATGPT_UPSTREAM_BASE_URL")
	}
	baseURL, errBase := validateBaseURL(baseRaw)
	if errBase != nil {
		return settings{}, errBase
	}

	var key string
	if entry, ok := entries["api-key"]; ok {
		if entry.block {
			return settings{}, errors.New("api-key must be a scalar value")
		}
		key = strings.TrimSpace(entry.scalar)
	} else if entry, ok := entries["api-key-file"]; ok {
		if entry.block {
			return settings{}, errors.New("api-key-file must be a scalar path")
		}
		fileKey, errFile := readAPIKeyFile(entry.scalar)
		if errFile != nil {
			return settings{}, errFile
		}
		key = fileKey
	} else {
		key = strings.TrimSpace(os.Getenv("POKROV_API_KEY"))
		if key == "" {
			return settings{}, errors.New("API key is not configured; set plugins.configs.chatgpt-upstream.api-key, api-key-file or POKROV_API_KEY")
		}
	}
	if errKey := validateKey(key); errKey != nil {
		return settings{}, errKey
	}
	return settings{BaseURL: baseURL, Key: key}, nil
}

func validateBaseURL(raw string) (string, error) {
	normalized := strings.TrimSpace(raw)
	normalized = strings.TrimRight(normalized, "/")
	if normalized == "" {
		return "", errors.New("base URL must be an absolute https URL (or http for a loopback host)")
	}
	for _, r := range normalized {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return "", errors.New("base URL must not contain whitespace or control characters")
		}
	}
	if strings.ContainsAny(normalized, "?#") {
		return "", errors.New("base URL must not contain a query or fragment")
	}
	u, err := url.Parse(normalized)
	if err != nil || !u.IsAbs() || u.Opaque != "" || u.Host == "" || u.Hostname() == "" ||
		u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return "", errors.New("base URL must be an absolute URL without userinfo, query or fragment")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return normalized, nil
	case "http":
		if !isLoopbackHost(u.Hostname()) {
			return "", errors.New("base URL with http is allowed only for loopback hosts (127.0.0.1, localhost, ::1)")
		}
		return normalized, nil
	default:
		return "", errors.New("base URL must use https, or http for a loopback host")
	}
}

func isLoopbackHost(host string) bool {
	switch strings.ToLower(host) {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}

func readAPIKeyFile(rawPath string) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", errors.New("api-key-file path is empty")
	}
	if !filepath.IsAbs(path) {
		return "", errors.New("api-key-file must be an absolute path")
	}
	data, errRead := os.ReadFile(path)
	if errRead != nil {
		return "", fmt.Errorf("api-key-file cannot be read: %w", errRead)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		return trimmed, nil
	}
	return "", errors.New("api-key-file has no non-empty line")
}

func validateKey(key string) error {
	if key == "" {
		return errors.New("API key is empty")
	}
	if !utf8.ValidString(key) {
		return errors.New("API key must be valid UTF-8")
	}
	if strings.HasPrefix(key, "$") {
		return errors.New("API key must not start with '$'")
	}
	switch key[0] {
	case '*', '&', '!', '|', '>', '%', '@', '`':
		return errors.New("API key must not start with a YAML indicator character")
	}
	for _, r := range key {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errors.New("API key must not contain whitespace or control characters")
		}
	}
	if strings.Contains(strings.ToUpper(key), "$CPA-SESSION-ID") {
		return errors.New("API key must not contain $CPA-SESSION-ID")
	}
	return nil
}

func parseYAMLBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, errors.New("invalid boolean")
	}
}
