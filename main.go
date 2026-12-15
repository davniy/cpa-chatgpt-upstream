package main

/*
#include <stdint.h>
#include <stdlib.h>

typedef struct { void *ptr; size_t len; } cliproxy_buffer;
typedef int (*cliproxy_host_call_fn)(void *, const char *, const uint8_t *, size_t, cliproxy_buffer *);
typedef void (*cliproxy_host_free_fn)(void *, size_t);
typedef struct {
    uint32_t abi_version;
    void *host_ctx;
    cliproxy_host_call_fn call;
    cliproxy_host_free_fn free_buffer;
} cliproxy_host_api;
typedef int (*cliproxy_plugin_call_fn)(char *, uint8_t *, size_t, cliproxy_buffer *);
typedef void (*cliproxy_plugin_free_fn)(void *, size_t);
typedef void (*cliproxy_plugin_shutdown_fn)(void);
typedef struct {
    uint32_t abi_version;
    cliproxy_plugin_call_fn call;
    cliproxy_plugin_free_fn free_buffer;
    cliproxy_plugin_shutdown_fn shutdown;
} cliproxy_plugin_api;
extern int pluginCall(char *, uint8_t *, size_t, cliproxy_buffer *);
extern void pluginFree(void *, size_t);
extern void pluginShutdown(void);
*/
import "C"

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"
	"sync"
	"unsafe"
)

var version = "0.1.0"

const pluginID = "chatgpt-upstream"

type settings struct{ BaseURL, Key string }

var state struct {
	sync.RWMutex
	cfg settings
}

func readSettings() (settings, error) {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("CHATGPT_UPSTREAM_BASE_URL")), "/")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return settings{}, errors.New("CHATGPT_UPSTREAM_BASE_URL must be an absolute HTTPS URL without userinfo, query or fragment")
	}
	key := os.Getenv("LITELLM_API_KEY")
	if strings.TrimSpace(key) == "" || strings.ContainsAny(key, "\r\n\x00") {
		return settings{}, errors.New("LITELLM_API_KEY must be a non-empty valid header value")
	}
	return settings{BaseURL: raw, Key: key}, nil
}

type parseRequest struct {
	Provider string
	FileName string
	RawJSON  []byte
}
type authData struct {
	Provider    string
	FileName    string
	Label       string
	StorageJSON []byte
	Metadata    map[string]any
	Attributes  map[string]string
}
type parseResult struct {
	Handled bool
	Auth    *authData `json:",omitempty"`
}

func str(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func isChatGPTOAuth(provider string, m map[string]any) bool {
	if !strings.EqualFold(strings.TrimSpace(provider), "codex") {
		return false
	}
	if kind := str(m["type"]); kind != "" && !strings.EqualFold(kind, "codex") {
		return false
	}
	for _, k := range []string{"auth_kind", "auth_type", "auth_mode"} {
		kind := strings.ToLower(strings.ReplaceAll(str(m[k]), "-", "_"))
		if kind == "api_key" || kind == "apikey" || kind == "setup_token" {
			return false
		}
	}
	for _, k := range []string{"api_key", "apiKey", "OPENAI_API_KEY"} {
		if str(m[k]) != "" {
			return false
		}
	}
	return str(m["access_token"]) != "" || str(m["refresh_token"]) != ""
}
func planType(m map[string]any) string {
	if p := str(m["plan_type"]); p != "" {
		return p
	}
	parts := strings.Split(str(m["id_token"]), ".")
	if len(parts) != 3 {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		raw, err = base64.URLEncoding.DecodeString(parts[1])
	}
	if err != nil {
		return ""
	}
	var claims map[string]any
	if json.Unmarshal(raw, &claims) != nil {
		return ""
	}
	auth, _ := claims["https://api.openai.com/auth"].(map[string]any)
	return str(auth["chatgpt_plan_type"])
}
func parseAuth(req parseRequest, cfg settings) parseResult {
	var m map[string]any
	if json.Unmarshal(req.RawJSON, &m) != nil || !isChatGPTOAuth(req.Provider, m) {
		return parseResult{}
	}
	if cfg.BaseURL == "" || cfg.Key == "" {
		return parseResult{}
	}
	attrs := map[string]string{"base_url": cfg.BaseURL, "header:X-Litellm-Api-Key": cfg.Key}
	if p := planType(m); p != "" {
		attrs["plan_type"] = p
	}
	label := str(m["email"])
	if label == "" {
		label = "codex"
	}
	return parseResult{Handled: true, Auth: &authData{Provider: "codex", FileName: req.FileName, Label: label, StorageJSON: req.RawJSON, Metadata: m, Attributes: attrs}}
}
func dispatch(method string, raw []byte) (any, error) {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		cfg, err := readSettings()
		if err != nil {
			return nil, err
		}
		state.Lock()
		state.cfg = cfg
		state.Unlock()
		return map[string]any{"schema_version": 1, "metadata": map[string]any{"Name": pluginID, "Version": version, "Author": "davniy"}, "capabilities": map[string]bool{"auth_provider": true}}, nil
	case "auth.identifier":
		return map[string]string{"identifier": "codex"}, nil
	case "auth.parse":
		var req parseRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			return nil, errors.New("invalid auth.parse request")
		}
		state.RLock()
		cfg := state.cfg
		state.RUnlock()
		return parseAuth(req, cfg), nil
	default:
		return nil, errors.New("unsupported plugin method; use native Codex OAuth lifecycle")
	}
}
func main() {}

//export cliproxy_plugin_init
func cliproxy_plugin_init(host *C.cliproxy_host_api, p *C.cliproxy_plugin_api) C.int {
	if host == nil || host.abi_version != 1 || p == nil {
		return 1
	}
	p.abi_version = 1
	p.call = C.cliproxy_plugin_call_fn(C.pluginCall)
	p.free_buffer = C.cliproxy_plugin_free_fn(C.pluginFree)
	p.shutdown = C.cliproxy_plugin_shutdown_fn(C.pluginShutdown)
	return 0
}

//export pluginCall
func pluginCall(method *C.char, data *C.uint8_t, n C.size_t, out *C.cliproxy_buffer) C.int {
	if out == nil {
		return 1
	}
	out.ptr = nil
	out.len = 0
	if method == nil || uint64(n) > 2147483647 || (data == nil && n != 0) {
		return 1
	}
	var raw []byte
	if n != 0 {
		raw = C.GoBytes(unsafe.Pointer(data), C.int(n))
	}
	result, err := dispatch(C.GoString(method), raw)
	env := map[string]any{"ok": err == nil}
	if err != nil {
		env["error"] = map[string]string{"code": "plugin_error", "message": err.Error()}
	} else {
		env["result"] = result
	}
	payload, marshalErr := json.Marshal(env)
	if marshalErr != nil {
		return 1
	}
	out.ptr = C.CBytes(payload)
	out.len = C.size_t(len(payload))
	if out.ptr == nil {
		return 1
	}
	if err != nil {
		return 1
	}
	return 0
}

//export pluginFree
func pluginFree(ptr unsafe.Pointer, _ C.size_t) { C.free(ptr) }

//export pluginShutdown
func pluginShutdown() { state.Lock(); state.cfg = settings{}; state.Unlock() }
