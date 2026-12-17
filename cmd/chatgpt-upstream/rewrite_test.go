package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestTopLevelCodexRewritePreservesStorage(t *testing.T) {
	resetPlugin(t)
	registerOK(t, "enabled: true\nbase-url: https://pokrov.example/backend-api/codex/\napi-key: pokrov-secret-key\n")
	raw := []byte("{\n  \"type\": \"codex\",\n  \"access_token\": \"oauth-token\",\n  \"refresh_token\": \"refresh-token\",\n  \"plan_type\": \"plus\",\n  \"email\": \"user@example.com\",\n  \"nested\": {\"keep\": [1, 2, 3]}\n}\n")
	rc, env, result := parseAuth(t, "codex", "codex-user.json", raw)
	if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
		t.Fatalf("auth.parse failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
	}
	auth := result.Auth
	if auth.Provider != "codex" || auth.FileName != "codex-user.json" || auth.Label != "user@example.com" {
		t.Fatalf("unexpected auth fields: %+v", auth)
	}
	if string(auth.StorageJSON) != string(raw) {
		t.Fatalf("storage bytes changed:\n got: %q\nwant: %q", auth.StorageJSON, raw)
	}
	var original map[string]any
	if errUnmarshal := json.Unmarshal(raw, &original); errUnmarshal != nil {
		t.Fatalf("decode original: %v", errUnmarshal)
	}
	if !reflect.DeepEqual(auth.Metadata, original) {
		t.Fatalf("metadata changed:\n got: %#v\nwant: %#v", auth.Metadata, original)
	}
	wantAttrs := map[string]string{
		"base_url":                "https://pokrov.example/backend-api/codex",
		"header:X-Pokrov-Api-Key": "pokrov-secret-key",
		"plan_type":               "plus",
	}
	if !reflect.DeepEqual(auth.Attributes, wantAttrs) {
		t.Fatalf("attributes = %#v, want %#v", auth.Attributes, wantAttrs)
	}
}

func TestNestedOnlySIWCRewritePreservesNestedMetadata(t *testing.T) {
	resetPlugin(t)
	registerOK(t, "enabled: true\nbase-url: https://pokrov.example/backend-api/codex\napi-key: pokrov-secret-key\n")
	raw := []byte(`{"type":"codex","use_siwc":true,"siwc":{"access_token":"nested-token","refresh_token":"nested-refresh","metadata":{"region":"eu"}},"email":"siwc@example.com"}`)
	rc, env, result := parseAuth(t, "codex", "codex-siwc.json", raw)
	if rc != 0 || !env.OK || !result.Handled || result.Auth == nil {
		t.Fatalf("nested SIWC auth.parse failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
	}
	auth := result.Auth
	if auth.Provider != "codex" || auth.Label != "siwc@example.com" {
		t.Fatalf("unexpected auth fields: %+v", auth)
	}
	if string(auth.StorageJSON) != string(raw) {
		t.Fatalf("storage bytes changed: got %q want %q", auth.StorageJSON, raw)
	}
	var original map[string]any
	if errUnmarshal := json.Unmarshal(raw, &original); errUnmarshal != nil {
		t.Fatalf("decode original: %v", errUnmarshal)
	}
	if !reflect.DeepEqual(auth.Metadata, original) {
		t.Fatalf("nested metadata changed:\n got: %#v\nwant: %#v", auth.Metadata, original)
	}
	if enabled, ok := auth.Metadata["use_siwc"].(bool); !ok || !enabled {
		t.Fatalf("use_siwc not preserved: %#v", auth.Metadata["use_siwc"])
	}
	nested, okNested := auth.Metadata["siwc"].(map[string]any)
	if !okNested || nested["access_token"] != "nested-token" || nested["refresh_token"] != "nested-refresh" {
		t.Fatalf("nested siwc metadata lost: %#v", auth.Metadata["siwc"])
	}
	wantAttrs := map[string]string{
		"base_url":                "https://pokrov.example/backend-api/codex",
		"header:X-Pokrov-Api-Key": "pokrov-secret-key",
	}
	if !reflect.DeepEqual(auth.Attributes, wantAttrs) {
		t.Fatalf("attributes = %#v, want %#v", auth.Attributes, wantAttrs)
	}
}

func TestOutOfScopeRecordsRemainUnhandled(t *testing.T) {
	resetPlugin(t)
	registerOK(t, "enabled: true\nbase-url: https://pokrov.example/backend-api/codex\napi-key: pokrov-secret-key\n")
	cases := []struct {
		name     string
		provider string
		raw      string
	}{
		{name: "claude", provider: "claude", raw: `{"type":"claude","access_token":"tok"}`},
		{name: "gemini", provider: "gemini", raw: `{"type":"gemini","access_token":"tok"}`},
		{name: "api key credential", provider: "codex", raw: `{"type":"codex","api_key":"sk-x"}`},
		{name: "explicit api key kind", provider: "codex", raw: `{"type":"codex","auth_kind":"api_key","access_token":"tok"}`},
		{name: "non-codex type", provider: "codex", raw: `{"type":"claude","access_token":"tok"}`},
		{name: "empty codex", provider: "codex", raw: `{"type":"codex"}`},
		{name: "siwc disabled", provider: "codex", raw: `{"type":"codex","use_siwc":false,"siwc":{"access_token":"nested"}}`},
		{name: "siwc empty token", provider: "codex", raw: `{"type":"codex","use_siwc":true,"siwc":{"access_token":""}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rc, env, result := parseAuth(t, tc.provider, "record.json", []byte(tc.raw))
			if rc != 0 || !env.OK || result.Handled || result.Auth != nil {
				t.Fatalf("out-of-scope record handled: rc=%d ok=%t handled=%t auth=%+v error=%+v", rc, env.OK, result.Handled, result.Auth, env.Error)
			}
		})
	}
}

func TestMalformedCodexJSONFailsClosed(t *testing.T) {
	resetPlugin(t)
	registerOK(t, "enabled: true\nbase-url: https://pokrov.example/backend-api/codex\napi-key: pokrov-secret-key\n")
	bomPayload := append([]byte{0xef, 0xbb, 0xbf}, []byte(`{"type":"codex","access_token":"tok"}`)...)
	invalidUTF8 := []byte{'{', '"', 't', 'y', 'p', 'e', '"', ':', '"', 'c', 'o', 'd', 'e', 'x', '"', ',', '"', 'x', '"', ':', '"', 0xff, '"', '}'}
	for _, tc := range []struct {
		name     string
		provider string
		raw      []byte
	}{
		{name: "bom prefixed codex", provider: "codex", raw: bomPayload},
		{name: "invalid utf8 codex", provider: "codex", raw: invalidUTF8},
		{name: "malformed codex", provider: " CODEX ", raw: []byte(`not-json`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc, env, _ := parseAuth(t, tc.provider, "codex.json", tc.raw)
			if rc == 0 || env.OK || env.Error == nil || strings.TrimSpace(env.Error.Code) == "" || strings.TrimSpace(env.Error.Message) == "" {
				t.Fatalf("malformed codex payload did not fail closed: rc=%d ok=%t result=%s error=%+v", rc, env.OK, env.Result, env.Error)
			}
			if len(env.Result) != 0 {
				t.Fatalf("error envelope carried a result: %s", env.Result)
			}
		})
	}
	for _, tc := range []struct {
		name     string
		provider string
		raw      []byte
	}{
		{name: "malformed claude", provider: "claude", raw: []byte(`not-json`)},
		{name: "bom claude", provider: " claude ", raw: bomPayload},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rc, env, result := parseAuth(t, tc.provider, "other.json", tc.raw)
			if rc != 0 || !env.OK || result.Handled || result.Auth != nil {
				t.Fatalf("non-codex malformed payload changed: rc=%d ok=%t handled=%t error=%+v", rc, env.OK, result.Handled, env.Error)
			}
		})
	}
}

func TestFreeAndShutdownPaths(t *testing.T) {
	resetPlugin(t)
	t.Setenv("CHATGPT_UPSTREAM_BASE_URL", "https://pokrov.example/backend-api/codex")
	t.Setenv("POKROV_API_KEY", "pokrov-secret-key")
	registerOK(t, envConfig())
	raw := []byte(`{"type":"codex","access_token":"tok"}`)
	if _, _, result := parseAuth(t, "codex", "codex.json", raw); !result.Handled {
		t.Fatal("parse before shutdown not handled")
	}
	pluginFree(nil, 0)
	pluginShutdown()
	pluginShutdown()
	rc, env, result := parseAuth(t, "codex", "codex.json", raw)
	if rc != 0 || !env.OK || result.Handled {
		t.Fatalf("parse after shutdown: rc=%d ok=%t handled=%t", rc, env.OK, result.Handled)
	}
	if rcRegister, envRegister, _ := registerYAML(t, envConfig()); rcRegister != 0 || !envRegister.OK {
		t.Fatalf("re-register after shutdown failed: rc=%d ok=%t error=%+v", rcRegister, envRegister.OK, envRegister.Error)
	}
	if _, _, result := parseAuth(t, "codex", "codex.json", raw); !result.Handled {
		t.Fatal("parse after re-register not handled")
	}
	if !strings.Contains(version, ".") {
		t.Fatalf("version = %q", version)
	}
}
