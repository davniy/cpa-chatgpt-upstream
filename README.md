# cpa-chatgpt-upstream

Native CLIProxyAPI plugin that routes selected local Codex OAuth credentials to a single configured Codex upstream endpoint. It claims only `auth.parse` for `codex` credentials and adds runtime auth attributes:

- `base_url = <configured base-url>` (for example `http://127.0.0.1:18080/backend-api/codex`, without a trailing slash)
- `header:X-Pokrov-Api-Key = <configured API key>`

CLIProxyAPI's native Codex executor appends `/responses` and `/responses/compact` to `base_url`. It also continues to send the OAuth Bearer token and `Chatgpt-Account-Id` header itself. When the credential provides `plan_type` or an `id_token` with the ChatGPT plan claim, the plugin also emits the derived `plan_type` runtime attribute so the host keeps its plan classification after rewrite.

The original credential JSON and SIWC metadata are returned to the host unchanged; only the runtime attributes are rewritten. The plugin makes no network calls and writes no files. It reads an optional `api-key-file` when registering or reconfiguring.

## Build and install

Go 1.23.2+ and a C compiler are required. Build natively for the target OS and architecture (CLIProxyAPI must support native plugins).

```sh
make test
make build
make install PLUGIN_DIR=/path/to/CLIProxyAPI/plugins
```

The default build version is `0.2.3`; override it with `make build VERSION=0.2.4`. The artifact is written to `dist/<goos>/<goarch>/chatgpt-upstream.<ext>` (`dist/darwin/arm64/chatgpt-upstream.dylib` on macOS arm64).

## Configuration

Add this plugin instance under `plugins.configs.chatgpt-upstream` in the CLIProxyAPI configuration. See `config.example.yaml` for a complete example:

```yaml
plugins:
  enabled: true
  dir: "/absolute/path/to/plugins"
  configs:
    chatgpt-upstream:
      enabled: true
      base-url: "http://127.0.0.1:18080/backend-api/codex"
      api-key-file: "/absolute/path/to/upstream_api_key.txt"
```

The host only loads the plugin when both the global `plugins.enabled` and the instance `enabled` are `true`.

Settings precedence:

1. Plugin instance config YAML delivered by the host in `plugin.register` / `plugin.reconfigure` (`config_yaml`):
   - `base-url`: absolute URL for the upstream Codex endpoint.
   - `api-key`: inline upstream API key.
   - `api-key-file`: absolute path to a file whose first non-empty line is the key. Read at register/reconfigure.
2. Environment fallback for values not set in the instance config:
   - `CHATGPT_UPSTREAM_BASE_URL`
   - `POKROV_API_KEY`

`api-key` takes precedence over `api-key-file`. Surrounding whitespace around the key is trimmed. Unknown instance config keys are ignored; duplicate top-level keys are rejected as invalid. `enabled: false` or an absent/empty instance config leaves the plugin registered but inert (`Handled=false` for all records). For systemd or containers, environment variables may supply the base URL and key values, but the instance config still needs `enabled: true` for the plugin to become active.

### Base URL validation

- Must be an absolute `https` URL, or `http` only when the URL host is loopback (`127.0.0.1`, `localhost`, or `::1`).
- The URL host must be non-empty.
- Userinfo, query strings, and fragments are rejected; whitespace and control characters are rejected anywhere in the URL.
- Surrounding whitespace and trailing slashes are removed; the path is preserved. For example, `https://gateway.example/backend-api/codex/` becomes `https://gateway.example/backend-api/codex`.

### API key validation

The configured key is trimmed of surrounding whitespace and must be non-empty valid UTF-8. It must not contain whitespace or control characters (including DEL), start with `$` or a YAML indicator character (`*`, `&`, `!`, `|`, `>`, `%`, `@`, or backtick), or contain `$CPA-SESSION-ID` case-insensitively. These rules ensure the host does not trim, reject, or expand the value as a client-header reference or session placeholder, and that YAML serialization cannot reinterpret the key, so it reaches the upstream verbatim.

### Fail-closed behavior

Configuration problems (missing base URL or key, invalid URL/key, unreadable or non-absolute `api-key-file`, invalid instance YAML) never fail plugin registration, because an unregistered parser would let native Codex routing continue silently. Instead, the plugin registers successfully and returns a structured `auth.parse` error for every in-scope Codex OAuth record until the configuration is fixed via `plugin.reconfigure`. Out-of-scope records still return `Handled=false`.

## Scope and compatibility

- ABI v1 with CLIProxyAPI v8.0.77; claims only `auth_provider` for `codex` (`auth.parse` and `auth.identifier`). OAuth login, refresh, request translation, and scheduling remain the host's responsibility.
- One plugin instance targets one configured `base-url` with one plugin-owned key; it does not forward client-supplied credential headers or select upstreams per request.
- Both top-level Codex OAuth records and nested-only SIWC records (`use_siwc: true` with `siwc.access_token` and no top-level token) are accepted and rewritten. The credential storage JSON, including nested SIWC metadata, is preserved unchanged. The same `base_url` applies to both modes; the upstream must support the corresponding protocol and token audience.
- API-key credentials (for example `auth_kind: api_key`, or a non-empty `api_key`/`apiKey`/`OPENAI_API_KEY` field) are out of scope and returned with `Handled=false`.
- Do not use competing Codex auth-provider plugins; existing per-account headers or a different host version may affect precedence.
- This plugin is not an egress enforcement mechanism. If it fails to load, is disabled, is inert, or declines a credential as out of scope, native routing can still occur. Check host logs and verify against an approved upstream before relying on routing.

## Security notes

- The native executor sends the selected OAuth access token and request content to the configured endpoint. Use only an upstream explicitly authorized to receive these credentials; never point it at an unknown relay.
- The plugin's API key is added to runtime auth attributes, not on-disk credential JSON, but it is visible to the host and potentially to its diagnostic/management surfaces. Restrict access to those surfaces and to the plugin configuration, and never log key values.
- Write access to the auth directory or the management API lets an operator add storage-level `headers` that override `header:X-Pokrov-Api-Key` after this plugin runs. That header override affects billing/attribution only; `base_url` cannot be changed through those headers. Restrict auth directory and management API access accordingly.
- The host honors a credential-level `proxy_url`. With a plain-HTTP loopback `base-url`, a credential proxy would see the OAuth bearer token and `X-Pokrov-Api-Key` in cleartext. Use `https` for non-local endpoints, allow loopback HTTP only on a trusted local host, and ensure no untrusted proxy is configured on credentials or the host.
- Store `api-key-file` outside Git with restrictive permissions (for example `0600`); do not embed secrets in the example config or repository.
- The plugin does not put the key into credential storage files or logs.

## Validation

Linting with `CGO_ENABLED=1 go vet ./...` and testing with `CGO_ENABLED=1 go test -count=1 ./...` are recommended (the Makefile's `make test` target runs the test suite). The tests exercise the exported C ABI entry point (`pluginCall`), registration metadata and capability envelopes, instance config keys in both orders, environment fallback and precedence, key trimming, disabled/absent inert behavior, fail-closed `auth.parse` errors (including malformed, BOM-prefixed, and invalid-UTF-8 Codex payloads), duplicate YAML keys, URL and API key validation tables, key-file failure cases, top-level and nested-only SIWC rewrites with exact attribute sets and storage preservation, out-of-scope records, panic containment across the ABI, reconfigure, and free/shutdown paths.
