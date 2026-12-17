package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

type parseRequest struct {
	Provider string `json:"Provider"`
	FileName string `json:"FileName"`
	RawJSON  []byte `json:"RawJSON"`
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

func handleAuthParse(raw []byte) (any, error) {
	if len(raw) == 0 {
		return nil, errors.New("invalid auth.parse request")
	}
	var req parseRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return nil, errors.New("invalid auth.parse request")
	}
	active, cfg, configErr := snapshotState()
	if !active {
		return parseResult{Handled: false}, nil
	}
	if len(req.RawJSON) == 0 {
		return parseResult{Handled: false}, nil
	}
	var m map[string]any
	errUnmarshal := json.Unmarshal(req.RawJSON, &m)
	if errUnmarshal != nil || !utf8.Valid(req.RawJSON) {
		if strings.EqualFold(strings.TrimSpace(req.Provider), "codex") {
			return nil, errors.New("invalid codex credential JSON")
		}
		return parseResult{Handled: false}, nil
	}
	if !isChatGPTOAuth(req.Provider, m) {
		return parseResult{Handled: false}, nil
	}
	if configErr != "" {
		return nil, errors.New("chatgpt-upstream configuration error: " + configErr)
	}
	attrs := map[string]string{
		"base_url":                cfg.BaseURL,
		"header:X-Pokrov-Api-Key": cfg.Key,
	}
	if p := planType(m); p != "" {
		attrs["plan_type"] = p
	}
	label := str(m["email"])
	if label == "" {
		label = "codex"
	}
	return parseResult{
		Handled: true,
		Auth: &authData{
			Provider:    "codex",
			FileName:    req.FileName,
			Label:       label,
			StorageJSON: req.RawJSON,
			Metadata:    m,
			Attributes:  attrs,
		},
	}, nil
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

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
	if str(m["access_token"]) != "" || str(m["refresh_token"]) != "" {
		return true
	}
	return siwcEnabled(m) && siwcNestedAccessToken(m) != ""
}

func siwcEnabled(m map[string]any) bool {
	switch v := m["use_siwc"].(type) {
	case bool:
		return v
	case string:
		parsed, err := strconv.ParseBool(strings.TrimSpace(v))
		return err == nil && parsed
	default:
		return false
	}
}

func siwcNestedAccessToken(m map[string]any) string {
	nested, ok := m["siwc"].(map[string]any)
	if !ok || len(nested) == 0 {
		return ""
	}
	for _, key := range []string{"access_token", "access"} {
		if tok, okTok := nested[key].(string); okTok && strings.TrimSpace(tok) != "" {
			return tok
		}
	}
	return ""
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
