package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func configWithBaseAndKey(baseURL, key string) string {
	return "enabled: true\npriority: 0\nbase-url: " + quoteYAML(baseURL) + "\napi-key: " + quoteYAML(key) + "\n"
}

func quoteYAML(value string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(value) + `"`
}

func TestBaseURLValidationTable(t *testing.T) {
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	cases := []struct {
		name    string
		baseURL string
		want    string
	}{
		{name: "https path", baseURL: "https://pokrov.example/backend-api/codex", want: "https://pokrov.example/backend-api/codex"},
		{name: "https trailing slash stripped", baseURL: "https://pokrov.example/backend-api/codex/", want: "https://pokrov.example/backend-api/codex"},
		{name: "https root", baseURL: "https://pokrov.example", want: "https://pokrov.example"},
		{name: "http ipv4 loopback", baseURL: "http://127.0.0.1:18080/backend-api/codex", want: "http://127.0.0.1:18080/backend-api/codex"},
		{name: "http localhost", baseURL: "http://localhost:8080/backend-api/codex", want: "http://localhost:8080/backend-api/codex"},
		{name: "http ipv6 loopback", baseURL: "http://[::1]:9000/backend-api/codex", want: "http://[::1]:9000/backend-api/codex"},
		{name: "http non-loopback", baseURL: "http://gateway.example/v1"},
		{name: "http loopback lookalike", baseURL: "http://127.0.0.1.evil.example/v1"},
		{name: "http localhost lookalike", baseURL: "http://localhost.evil.example/v1"},
		{name: "userinfo", baseURL: "https://user:pass@pokrov.example/v1"},
		{name: "query", baseURL: "https://pokrov.example/v1?q=1"},
		{name: "empty query", baseURL: "https://pokrov.example/v1?"},
		{name: "fragment", baseURL: "https://pokrov.example/v1#frag"},
		{name: "empty fragment", baseURL: "https://pokrov.example/v1#"},
		{name: "ftp scheme", baseURL: "ftp://pokrov.example/v1"},
		{name: "relative path", baseURL: "pokrov.example/backend-api/codex"},
		{name: "absolute path only", baseURL: "/backend-api/codex"},
		{name: "empty host", baseURL: "https:///backend-api/codex"},
		{name: "scheme only", baseURL: "https://"},
		{name: "empty url", baseURL: ""},
		{name: "whitespace in path", baseURL: "https://pokrov.example/backend api/codex"},
		{name: "missing host with port", baseURL: "http://:18080/v1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			registerOK(t, configWithBaseAndKey(tc.baseURL, "test-key"))
			rc, env, result := parseAuth(t, "codex", "codex.json", raw)
			if tc.want == "" {
				if rc == 0 || env.OK || env.Error == nil || strings.TrimSpace(env.Error.Message) == "" {
					t.Fatalf("invalid base URL accepted: rc=%d ok=%t handled=%t error=%+v", rc, env.OK, result.Handled, env.Error)
				}
				return
			}
			if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
				t.Fatalf("valid base URL rejected: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
			if got := result.Auth.Attributes["base_url"]; got != tc.want {
				t.Fatalf("base_url = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestAPIKeyValidationTable(t *testing.T) {
	baseURL := "https://pokrov.example/backend-api/codex"
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	cases := []struct {
		name  string
		key   string
		valid bool
	}{
		{name: "ascii key", key: "sk-pokrov-123", valid: true},
		{name: "dollar in middle", key: "key$middle", valid: true},
		{name: "empty", key: ""},
		{name: "space only", key: " "},
		{name: "internal space", key: "sk pokrov"},
		{name: "tab", key: "sk\tpokrov"},
		{name: "newline", key: "sk\npokrov"},
		{name: "carriage return", key: "sk\rpokrov"},
		{name: "del", key: "sk\x7fpokrov"},
		{name: "escape", key: "sk\x1bpokrov"},
		{name: "starts with dollar", key: "$sk-pokrov"},
		{name: "only dollar", key: "$"},
		{name: "session id lowercase", key: "sk-$cpa-session-id"},
		{name: "session id uppercase", key: "sk-$CPA-SESSION-ID"},
		{name: "session id mixed case", key: "sk-$Cpa-Session-Id"},
		{name: "leading star", key: "*sk-pokrov"},
		{name: "leading ampersand", key: "&sk-pokrov"},
		{name: "leading exclamation", key: "!sk-pokrov"},
		{name: "leading pipe", key: "|sk-pokrov"},
		{name: "leading greater", key: ">sk-pokrov"},
		{name: "leading percent", key: "%sk-pokrov"},
		{name: "leading at", key: "@sk-pokrov"},
		{name: "leading backtick", key: "`sk-pokrov"},
		{name: "unicode space", key: "sk-\u00a0pokrov"},
		{name: "c1 control", key: "sk-\u0085pokrov"},
		{name: "invalid utf8", key: "sk-\xff"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			t.Setenv("CHATGPT_UPSTREAM_BASE_URL", baseURL)
			t.Setenv("POKROV_API_KEY", tc.key)
			registerOK(t, envConfig())
			rc, env, result := parseAuth(t, "codex", "codex.json", raw)
			if !tc.valid {
				if rc == 0 || env.OK || env.Error == nil || strings.TrimSpace(env.Error.Message) == "" {
					t.Fatalf("invalid key accepted: rc=%d ok=%t handled=%t error=%+v", rc, env.OK, result.Handled, env.Error)
				}
				return
			}
			if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
				t.Fatalf("valid key rejected: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
			if got := result.Auth.Attributes["header:X-Pokrov-Api-Key"]; got != tc.key {
				t.Fatalf("header key = %q, want %q", got, tc.key)
			}
		})
	}
}

func TestKeyTrimming(t *testing.T) {
	baseURL := "https://pokrov.example/backend-api/codex"
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	keyPath := filepath.Join(t.TempDir(), "api_key.txt")
	if errWrite := os.WriteFile(keyPath, []byte("  file-key  \r\nsecond-key\n"), 0o600); errWrite != nil {
		t.Fatalf("write key file: %v", errWrite)
	}
	cases := []struct {
		name string
		yaml string
		env  string
		want string
	}{
		{name: "inline", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: \"  inline-key  \"\n", want: "inline-key"},
		{name: "file", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(keyPath) + "\n", want: "file-key"},
		{name: "environment", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\n", env: "  env-key  ", want: "env-key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			t.Setenv("POKROV_API_KEY", tc.env)
			registerOK(t, tc.yaml)
			rc, env, result := parseAuth(t, "codex", "codex.json", raw)
			if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
				t.Fatalf("auth.parse failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
			if got := result.Auth.Attributes["header:X-Pokrov-Api-Key"]; got != tc.want {
				t.Fatalf("header:X-Pokrov-Api-Key = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestInlineAndFileKeyFailClosedCases(t *testing.T) {
	baseURL := "https://pokrov.example/backend-api/codex"
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	dir := t.TempDir()
	emptyFile := filepath.Join(dir, "empty.txt")
	blankFile := filepath.Join(dir, "blank.txt")
	badFile := filepath.Join(dir, "bad.txt")
	delFile := filepath.Join(dir, "del.txt")
	nulFile := filepath.Join(dir, "nul.txt")
	for path, content := range map[string][]byte{
		emptyFile: {},
		blankFile: []byte("\n \n\t\n"),
		badFile:   []byte("bad key\n"),
		delFile:   []byte("good\x7fkey\n"),
		nulFile:   []byte("good\x00key\n"),
	} {
		if errWrite := os.WriteFile(path, content, 0o600); errWrite != nil {
			t.Fatalf("write %s: %v", path, errWrite)
		}
	}
	cases := []struct {
		name string
		yaml string
	}{
		{name: "inline empty key", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: \"\"\n"},
		{name: "inline spaces only", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: \"   \"\n"},
		{name: "inline session id", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: sk-$cpa-session-id\n"},
		{name: "inline complex key", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: [a,b]\n"},
		{name: "inline nul byte", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key: \"sk\\0key\"\n"},
		{name: "file empty", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(emptyFile) + "\n"},
		{name: "file only blank lines", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(blankFile) + "\n"},
		{name: "file whitespace key", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(badFile) + "\n"},
		{name: "file del key", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(delFile) + "\n"},
		{name: "file nul key", yaml: "enabled: true\nbase-url: " + quoteYAML(baseURL) + "\napi-key-file: " + quoteYAML(nulFile) + "\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			registerOK(t, tc.yaml)
			rc, env, _ := parseAuth(t, "codex", "codex.json", raw)
			if rc == 0 || env.OK || env.Error == nil || strings.TrimSpace(env.Error.Message) == "" {
				t.Fatalf("invalid key configuration accepted: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
		})
	}
}
