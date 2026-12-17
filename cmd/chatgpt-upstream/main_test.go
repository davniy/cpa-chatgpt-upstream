package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/davniy/cpa-chatgpt-upstream/internal/plugin"
)

func TestRegisterMetadataAndCapability(t *testing.T) {
	resetPlugin(t)
	env := registerOK(t, "enabled: true\npriority: 0\nbase-url: \"https://pokrov.example/backend-api/codex\"\napi-key: \"test-key\"\n")
	var reg struct {
		SchemaVersion uint32 `json:"schema_version"`
		Metadata      struct {
			Name             string `json:"Name"`
			Version          string `json:"Version"`
			Author           string `json:"Author"`
			GitHubRepository string `json:"GitHubRepository"`
			ConfigFields     []struct {
				Name        string `json:"Name"`
				Type        string `json:"Type"`
				Default     any    `json:"Default"`
				Description string `json:"Description"`
			} `json:"ConfigFields"`
		} `json:"metadata"`
		Capabilities struct {
			AuthProvider bool `json:"auth_provider"`
		} `json:"capabilities"`
	}
	if errUnmarshal := jsonUnmarshal(env.Result, &reg); errUnmarshal != nil {
		t.Fatalf("decode registration: %v", errUnmarshal)
	}
	if reg.SchemaVersion != 1 {
		t.Fatalf("schema_version = %d, want 1", reg.SchemaVersion)
	}
	if strings.TrimSpace(reg.Metadata.Name) != plugin.ID {
		t.Fatalf("Name = %q, want %q", reg.Metadata.Name, plugin.ID)
	}
	if reg.Metadata.Version != "0.2.3" || !regexp.MustCompile(`^[0-9][0-9A-Za-z.+-]*$`).MatchString(reg.Metadata.Version) {
		t.Fatalf("Version = %q, want 0.2.3 satisfying host validation", reg.Metadata.Version)
	}
	if strings.TrimSpace(reg.Metadata.Author) != "davniy" {
		t.Fatalf("Author = %q, want davniy", reg.Metadata.Author)
	}
	if reg.Metadata.GitHubRepository != "https://github.com/davniy/cpa-chatgpt-upstream" {
		t.Fatalf("GitHubRepository = %q", reg.Metadata.GitHubRepository)
	}
	if !reg.Capabilities.AuthProvider {
		t.Fatal("auth_provider capability missing")
	}
	// Management clients render exactly the declared fields, so the declared
	// set must match the keys resolveSettings reads.
	wantFields := []string{"base-url", "api-key-file", "api-key"}
	if len(reg.Metadata.ConfigFields) != len(wantFields) {
		t.Fatalf("ConfigFields = %+v, want %v", reg.Metadata.ConfigFields, wantFields)
	}
	for index, field := range reg.Metadata.ConfigFields {
		if field.Name != wantFields[index] {
			t.Fatalf("ConfigFields[%d].Name = %q, want %q", index, field.Name, wantFields[index])
		}
		if field.Type != "string" || field.Description == "" {
			t.Fatalf("ConfigFields[%d] = %+v, want a string field with a description", index, field)
		}
		if _, isString := field.Default.(string); !isString {
			t.Fatalf("ConfigFields[%d].Default = %#v, want a string", index, field.Default)
		}
	}
	rc, ident, _ := callMethod(t, "auth.identifier", nil)
	if rc != 0 || !ident.OK {
		t.Fatalf("auth.identifier failed: rc=%d ok=%t", rc, ident.OK)
	}
	if !strings.Contains(string(ident.Result), `"codex"`) {
		t.Fatalf("auth.identifier result = %s, want codex", ident.Result)
	}
}

func TestSettingsSourcesAndOverrideOrder(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "pokrov_api_key.txt")
	if errWrite := os.WriteFile(keyPath, []byte("\n  \nfile-key\nsecond-key\n"), 0o600); errWrite != nil {
		t.Fatalf("write key file: %v", errWrite)
	}
	raw := []byte(`{"type":"codex","access_token":"tok","plan_type":"plus"}`)
	cases := []struct {
		name string
		yaml string
		base string
		key  string
		want string
	}{
		{
			name: "config base then key file",
			yaml: "enabled: true\npriority: 0\nbase-url: \"https://pokrov.example/backend-api/codex\"\napi-key-file: \"" + keyPath + "\"\n",
			want: "https://pokrov.example/backend-api/codex|file-key",
		},
		{
			name: "config key file then base",
			yaml: "enabled: true\npriority: 0\napi-key-file: \"" + keyPath + "\"\nbase-url: \"https://pokrov.example/backend-api/codex/\"\n",
			want: "https://pokrov.example/backend-api/codex|file-key",
		},
		{
			name: "inline key takes precedence over file",
			yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key: inline-key\napi-key-file: /nonexistent/key.txt\n",
			want: "https://pokrov.example/backend-api/codex|inline-key",
		},
		{
			name: "unknown keys and comments ignored",
			yaml: "# top comment\nenabled: true # inline\npriority: 0\nunknown:\n  enabled: false\n  nested: true\nnotes: |\n  ignored block\nbase-url: https://pokrov.example/backend-api/codex # trailing\napi-key: inline-key\n",
			want: "https://pokrov.example/backend-api/codex|inline-key",
		},
		{
			name: "config beats environment",
			yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key: config-key\n",
			base: "http://wrong.example/v1",
			key:  "env-key",
			want: "https://pokrov.example/backend-api/codex|config-key",
		},
		{
			name: "environment fallback",
			yaml: "enabled: true\npriority: 0\n",
			base: "https://env.example/backend-api/codex/",
			key:  "env-key",
			want: "https://env.example/backend-api/codex|env-key",
		},
		{
			name: "flow mapping",
			yaml: "{enabled: true, base-url: \"http://127.0.0.1:18080/backend-api/codex\", api-key: \"flow-key\"}\n",
			want: "http://127.0.0.1:18080/backend-api/codex|flow-key",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			t.Setenv("CHATGPT_UPSTREAM_BASE_URL", tc.base)
			t.Setenv("POKROV_API_KEY", tc.key)
			registerOK(t, tc.yaml)
			rc, env, result := parseAuth(t, "codex", "codex.json", raw)
			if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
				t.Fatalf("auth.parse failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
			if got := result.Auth.Attributes["base_url"] + "|" + result.Auth.Attributes["header:X-Pokrov-Api-Key"]; got != tc.want {
				t.Fatalf("attributes = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMissingOrInvalidSettingsFailClosed(t *testing.T) {
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	siwcRaw := []byte(`{"type":"codex","use_siwc":true,"siwc":{"access_token":"nested"}}`)
	cases := []struct {
		name  string
		yaml  string
		setup func(t *testing.T)
	}{
		{name: "missing base url", yaml: "enabled: true\npriority: 0\napi-key: key\n"},
		{name: "missing key", yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\n"},
		{name: "invalid url", yaml: "enabled: true\npriority: 0\nbase-url: http://gateway.example/v1\napi-key: key\n"},
		{name: "invalid key", yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key: \"bad key\"\n"},
		{name: "unreadable key file", yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key-file: /nonexistent/pokrov-key.txt\n"},
		{name: "relative key file", yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key-file: relative/key.txt\n"},
		{name: "legacy env only", yaml: "enabled: true\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\n", setup: func(t *testing.T) { t.Setenv("LITELLM_API_KEY", "legacy-key") }},
		{name: "invalid yaml mapping", yaml: "enabled true\n"},
		{name: "invalid enabled boolean", yaml: "enabled: sometimes\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			if tc.setup != nil {
				tc.setup(t)
			}
			registerOK(t, tc.yaml)
			for _, payload := range [][]byte{raw, siwcRaw} {
				rc, env, _ := parseAuth(t, "codex", "codex.json", payload)
				if rc == 0 || env.OK {
					t.Fatalf("in-scope parse did not fail closed: rc=%d ok=%t result=%s", rc, env.OK, env.Result)
				}
				if env.Error == nil || strings.TrimSpace(env.Error.Code) == "" || strings.TrimSpace(env.Error.Message) == "" {
					t.Fatalf("missing structured error: %+v", env.Error)
				}
			}
			rc, env, result := parseAuth(t, "claude", "claude.json", []byte(`{"access_token":"tok"}`))
			if rc != 0 || !env.OK || result.Handled {
				t.Fatalf("out-of-scope parse changed: rc=%d ok=%t handled=%t", rc, env.OK, result.Handled)
			}
		})
	}
}

func TestDisabledAndAbsentInstanceConfigInert(t *testing.T) {
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	for _, tc := range []struct {
		name string
		req  any
	}{
		{name: "enabled false", req: testLifecycleRequest{ConfigYAML: []byte("enabled: false\npriority: 0\nbase-url: https://pokrov.example/backend-api/codex\napi-key: key\n")}},
		{name: "absent config field", req: map[string]any{}},
		{name: "empty config bytes", req: testLifecycleRequest{ConfigYAML: []byte("")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			t.Setenv("CHATGPT_UPSTREAM_BASE_URL", "https://env.example/backend-api/codex")
			t.Setenv("POKROV_API_KEY", "env-key")
			rc, env, _ := callMethod(t, "plugin.register", tc.req)
			if rc != 0 || !env.OK {
				t.Fatalf("plugin.register failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
			rc, env, result := parseAuth(t, "codex", "codex.json", raw)
			if rc != 0 || !env.OK || result.Handled {
				t.Fatalf("disabled plugin parsed auth: rc=%d ok=%t handled=%t error=%+v", rc, env.OK, result.Handled, env.Error)
			}
		})
	}
}

func TestDuplicateTopLevelConfigKeysFailClosed(t *testing.T) {
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "block mapping duplicate",
			yaml: "enabled: true\nbase-url: https://one.example/backend-api/codex\nbase-url: https://two.example/backend-api/codex\napi-key: key\n",
		},
		{
			name: "flow mapping duplicate",
			yaml: "{enabled: true, base-url: https://one.example/backend-api/codex, api-key: one, api-key: two}\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetPlugin(t)
			registerOK(t, tc.yaml)
			rc, env, _ := parseAuth(t, "codex", "codex.json", raw)
			if rc == 0 || env.OK || env.Error == nil || !strings.Contains(env.Error.Message, "duplicate") {
				t.Fatalf("duplicate key configuration accepted: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
			}
		})
	}
}

func TestPluginCallRecoversPanic(t *testing.T) {
	resetPlugin(t)
	original := dispatchPluginCall
	dispatchPluginCall = func(string, []byte) (any, error) {
		panic("injected dispatch panic")
	}
	t.Cleanup(func() {
		dispatchPluginCall = original
	})
	rc, raw := invokePluginCall("plugin.register", nil)
	if rc == 0 {
		t.Fatalf("panicking call returned rc=0, raw=%s", raw)
	}
	var env testEnvelope
	if errUnmarshal := json.Unmarshal(raw, &env); errUnmarshal != nil {
		t.Fatalf("decode panic envelope: %v (raw=%q)", errUnmarshal, raw)
	}
	if env.OK || env.Error == nil || env.Error.Code != "plugin_panic" || !strings.Contains(env.Error.Message, "injected dispatch panic") {
		t.Fatalf("unexpected panic envelope: %+v (raw=%s)", env, raw)
	}
}

func TestReconfigureUpdatesSettingsAndCanDisable(t *testing.T) {
	resetPlugin(t)
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	registerOK(t, "enabled: true\nbase-url: https://one.example/backend-api/codex\napi-key: one-key\n")
	if _, _, result := parseAuth(t, "codex", "codex.json", raw); !result.Handled || result.Auth.Attributes["header:X-Pokrov-Api-Key"] != "one-key" {
		t.Fatal("initial settings not applied")
	}
	rc, env, _ := callMethod(t, "plugin.reconfigure", testLifecycleRequest{ConfigYAML: []byte("enabled: true\nbase-url: https://two.example/backend-api/codex\napi-key: two-key\n")})
	if rc != 0 || !env.OK {
		t.Fatalf("plugin.reconfigure failed: rc=%d ok=%t", rc, env.OK)
	}
	if _, _, result := parseAuth(t, "codex", "codex.json", raw); !result.Handled || result.Auth.Attributes["header:X-Pokrov-Api-Key"] != "two-key" || result.Auth.Attributes["base_url"] != "https://two.example/backend-api/codex" {
		t.Fatal("reconfigured settings not applied")
	}
	rc, env, _ = callMethod(t, "plugin.reconfigure", testLifecycleRequest{ConfigYAML: []byte("enabled: false\npriority: 0\n")})
	if rc != 0 || !env.OK {
		t.Fatalf("disable reconfigure failed: rc=%d ok=%t", rc, env.OK)
	}
	rc, env, result := parseAuth(t, "codex", "codex.json", raw)
	if rc != 0 || !env.OK || result.Handled {
		t.Fatalf("disabled plugin parsed auth: rc=%d ok=%t handled=%t", rc, env.OK, result.Handled)
	}
}

func jsonUnmarshal(raw []byte, out any) error {
	return json.Unmarshal(raw, out)
}
