package main

import (
	"encoding/json"
	"testing"
)

func TestScope(t *testing.T) {
	cfg := settings{"https://gateway.example/v1", "fake-key"}
	for _, tc := range []struct {
		name, provider, raw string
		want                bool
	}{
		{"codex", "codex", `{"type":"codex","access_token":"fake","plan_type":"plus"}`, true},
		{"siwc", "codex", `{"type":"codex","access_token":"fake","use_siwc":true,"siwc":{"access_token":"fake-siwc"}}`, true},
		{"claude", "claude", `{"access_token":"fake"}`, false},
		{"gemini", "gemini", `{"access_token":"fake"}`, false},
		{"apikey", "codex", `{"api_key":"fake"}`, false},
		{"explicit key", "codex", `{"auth_kind":"api_key","access_token":"fake"}`, false},
		{"empty", "codex", `{"type":"codex"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := parseAuth(parseRequest{Provider: tc.provider, RawJSON: []byte(tc.raw)}, cfg)
			if r.Handled != tc.want {
				t.Fatal("wrong scope")
			}
			if r.Handled {
				if r.Auth.Attributes["base_url"] != cfg.BaseURL || r.Auth.Attributes["header:X-Litellm-Api-Key"] != cfg.Key {
					t.Fatal("missing attributes")
				}
				if string(r.Auth.StorageJSON) != tc.raw {
					t.Fatal("changed storage")
				}
				var original map[string]any
				_ = json.Unmarshal([]byte(tc.raw), &original)
				if _, exists := r.Auth.Metadata["header:X-Litellm-Api-Key"]; exists {
					t.Fatal("secret in metadata")
				}
			}
		})
	}
}
func TestSettings(t *testing.T) {
	t.Setenv("LITELLM_API_KEY", "fake-key")
	for _, u := range []string{"http://example.org/v1", "https://user@example.org/v1", "https://example.org/v1?q=x", "https://example.org/v1#x", ""} {
		t.Setenv("CHATGPT_UPSTREAM_BASE_URL", u)
		if _, err := readSettings(); err == nil {
			t.Errorf("accepted %q", u)
		}
	}
	t.Setenv("CHATGPT_UPSTREAM_BASE_URL", "https://example.org/v1/")
	s, err := readSettings()
	if err != nil || s.BaseURL != "https://example.org/v1" {
		t.Fatal("valid URL rejected")
	}
	t.Setenv("LITELLM_API_KEY", "")
	if _, err = readSettings(); err == nil {
		t.Fatal("missing key accepted")
	}
}
