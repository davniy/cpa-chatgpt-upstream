package plugin

import (
	"encoding/json"
	"errors"

	"github.com/davniy/cpa-chatgpt-upstream/internal/auth"
)

const (
	ID               = "chatgpt-upstream"
	pluginAuthor     = "davniy"
	pluginRepository = "https://github.com/davniy/cpa-chatgpt-upstream"
)

type lifecycleRequest struct {
	ConfigYAML []byte `json:"config_yaml"`
}

type registrationResponse struct {
	SchemaVersion uint32                   `json:"schema_version"`
	Metadata      registrationMetadata     `json:"metadata"`
	Capabilities  registrationCapabilities `json:"capabilities"`
}

type registrationMetadata struct {
	Name             string                    `json:"Name"`
	Version          string                    `json:"Version"`
	Author           string                    `json:"Author"`
	GitHubRepository string                    `json:"GitHubRepository"`
	ConfigFields     []registrationConfigField `json:"ConfigFields"`
}

// registrationConfigField mirrors pluginapi.ConfigField. The host has no
// secret field type, so key material is offered through a file reference and
// the inline key is explicitly discouraged in its description.
type registrationConfigField struct {
	Name        string `json:"Name"`
	Type        string `json:"Type"`
	Default     any    `json:"Default"`
	Description string `json:"Description"`
}

type registrationCapabilities struct {
	AuthProvider bool `json:"auth_provider"`
}

func configFields() []registrationConfigField {
	return []registrationConfigField{
		{
			Name:        "base-url",
			Type:        "string",
			Default:     "",
			Description: "Codex upstream base URL, e.g. http://127.0.0.1:18080/backend-api/codex. The host appends /responses and /responses/compact. https is required unless the host is loopback.",
		},
		{
			Name:        "api-key-file",
			Type:        "string",
			Default:     "",
			Description: "Path to a file holding the upstream API key. Preferred over api-key because the key stays out of config.yaml. Ignored when api-key is set.",
		},
		{
			Name:        "api-key",
			Type:        "string",
			Default:     "",
			Description: "Upstream API key. Stored in config.yaml as plain text; prefer api-key-file. Takes precedence over api-key-file.",
		},
	}
}

func newRegistration(version string) registrationResponse {
	return registrationResponse{
		SchemaVersion: 1,
		Metadata: registrationMetadata{
			Name:             ID,
			Version:          version,
			Author:           pluginAuthor,
			GitHubRepository: pluginRepository,
			ConfigFields:     configFields(),
		},
		Capabilities: registrationCapabilities{AuthProvider: true},
	}
}

// Dispatch routes a plugin host method call against the package plugin state.
func Dispatch(version, method string, raw []byte) (any, error) {
	switch method {
	case "plugin.register", "plugin.reconfigure":
		var req lifecycleRequest
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &req); err != nil {
				return nil, errors.New("invalid plugin registration request")
			}
		}
		applyInstanceConfig(req.ConfigYAML)
		return newRegistration(version), nil
	case "plugin.quiesce":
		return map[string]any{}, nil
	case "plugin.shutdown":
		resetState()
		return map[string]any{}, nil
	case "auth.identifier":
		return map[string]string{"identifier": "codex"}, nil
	case "auth.parse":
		active, cfg, configErr := snapshotState()
		return auth.Handle(raw, active, cfg, configErr)
	default:
		return nil, errors.New("unknown method: " + method)
	}
}
