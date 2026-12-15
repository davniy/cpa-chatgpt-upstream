# cpa-chatgpt-upstream

Small native CLIProxyAPI plugin for routing existing, locally stored ChatGPT/Codex OAuth accounts to an explicitly configured, trusted HTTPS gateway. It adds `base_url` and `header:X-Litellm-Api-Key` to the runtime auth attributes. Other providers and API-key credentials are not claimed. The original credential JSON and SIWC metadata are returned unchanged; the plugin performs no network calls or file writes.

## Build and install

Go 1.23.2+ and a C compiler are needed. Build natively on the target OS/architecture (CLIProxyAPI must support native plugins).

```sh
make test
make build
make install PLUGIN_DIR=/path/to/CLIProxyAPI/plugins
```

Merge `config.example.yaml` into the existing CPA configuration. Set these environment variables for the **CPA process** before starting it:

```sh
export CHATGPT_UPSTREAM_BASE_URL='https://gateway.example/v1'
# Set LITELLM_API_KEY via your service's secret/environment manager.
```

`LITELLM_API_KEY` is sent verbatim (include `Bearer ` only if your gateway expects that). Restart CPA after changes. For systemd or containers, pass the environment through the service or container configuration rather than just exporting it in another shell.

## Scope and compatibility

- ABI v1; intended for CLIProxyAPI v8 with the native Codex executor and local file-based OAuth credentials.
- OAuth login, refresh, request translation and scheduling are not implemented by this plugin. They remain the native host's responsibility. The plugin claims only `auth.parse` for `codex` and does not implement login/refresh RPCs.
- SIWC credentials nested in a Codex OAuth record are preserved. A single base URL is used for both modes; the gateway must support the corresponding protocol and token audience. No assumption is made that arbitrary LiteLLM servers accept them.
- Do not use competing Codex auth-provider plugins. Existing per-account headers or a different host version may affect precedence.
- This plugin is not an egress enforcement mechanism: if it fails to load, is disabled, or declines a credential, native routing can still occur. Check host logs and use a harmless test request against an approved gateway before relying on routing.
- **Security:** the native executor may send the selected OAuth access token and request content to the configured endpoint. Use only a gateway explicitly authorized to receive these credentials; never use an unknown relay. The LiteLLM key is not added to on-disk credential JSON, but it is a runtime auth attribute visible to the host and potentially its diagnostic/management surfaces. Restrict access to those surfaces. Do not put keys in Git.

## Validation

`make test` covers credential scoping, preservation of storage bytes, both OAuth metadata shapes, HTTPS URL validation, and required key. The shared library was built on Linux amd64. End-to-end login, refresh, header precedence, inference, and macOS/Windows loading have not been tested against a running CPA instance.
