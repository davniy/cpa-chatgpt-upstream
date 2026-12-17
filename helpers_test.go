package main

import (
	"encoding/json"
	"testing"
)

type testEnvelope struct {
	OK     bool               `json:"ok"`
	Result json.RawMessage    `json:"result,omitempty"`
	Error  *testEnvelopeError `json:"error,omitempty"`
}

type testEnvelopeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type testLifecycleRequest struct {
	ConfigYAML []byte `json:"config_yaml"`
}

type testAuthParseRequest struct {
	Provider string
	FileName string
	RawJSON  []byte
}

type testParseResult struct {
	Handled bool
	Auth    *testAuthData
}

type testAuthData struct {
	Provider    string
	FileName    string
	Label       string
	StorageJSON []byte
	Metadata    map[string]any
	Attributes  map[string]string
}

func resetPlugin(t *testing.T) {
	t.Helper()
	t.Setenv("CHATGPT_UPSTREAM_BASE_URL", "")
	t.Setenv("POKROV_API_KEY", "")
	t.Setenv("LITELLM_API_KEY", "")
	pluginShutdown()
	t.Cleanup(pluginShutdown)
}

func callMethod(t *testing.T, method string, req any) (int, testEnvelope, []byte) {
	t.Helper()
	var payload []byte
	if req != nil {
		var errMarshal error
		payload, errMarshal = json.Marshal(req)
		if errMarshal != nil {
			t.Fatalf("marshal %s request: %v", method, errMarshal)
		}
	}
	rc, raw := invokePluginCall(method, payload)
	var env testEnvelope
	if errUnmarshal := json.Unmarshal(raw, &env); errUnmarshal != nil {
		t.Fatalf("decode %s envelope: %v (raw=%q)", method, errUnmarshal, raw)
	}
	return rc, env, raw
}

func registerYAML(t *testing.T, yamlText string) (int, testEnvelope, []byte) {
	t.Helper()
	return callMethod(t, "plugin.register", testLifecycleRequest{ConfigYAML: []byte(yamlText)})
}

func registerOK(t *testing.T, yamlText string) testEnvelope {
	t.Helper()
	rc, env, _ := registerYAML(t, yamlText)
	if rc != 0 || !env.OK {
		t.Fatalf("plugin.register failed: rc=%d ok=%t error=%+v", rc, env.OK, env.Error)
	}
	return env
}

func parseAuth(t *testing.T, provider, fileName string, raw []byte) (int, testEnvelope, testParseResult) {
	t.Helper()
	rc, env, _ := callMethod(t, "auth.parse", testAuthParseRequest{Provider: provider, FileName: fileName, RawJSON: raw})
	var result testParseResult
	if env.OK && len(env.Result) > 0 {
		if errUnmarshal := json.Unmarshal(env.Result, &result); errUnmarshal != nil {
			t.Fatalf("decode auth.parse result: %v (result=%s)", errUnmarshal, env.Result)
		}
	}
	return rc, env, result
}

func envConfig() string {
	return "enabled: true\npriority: 0\n"
}
