# Installation and operations

Install Go 1.27.4 from the official release archive and verify its published
checksum. Build with `make build VERSION=v0.1.0-rc.1` or verify an existing
release binary against the handoff manifest. Linux amd64 is the locally
verified executable platform.

## Local first request

Run the following in a fresh checkout. The fixture uses no paid provider or
model download. The setup command creates a random client credential and
pepper in a private directory.

```sh
make build VERSION=v0.1.0-rc.1
config_dir="$(mktemp -d)"
python3 scripts/local_config.py --directory "$config_dir"
python3 scripts/alpha_fixture.py --port 18080 &
fixture_pid=$!
bin/gatewaycore config validate --config "$config_dir/gateway.json"
bin/gatewaycore serve --config "$config_dir/gateway.json" &
gateway_pid=$!
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS -H "Authorization: Bearer $(cat "$config_dir/client-0.key")" \
  -H 'Content-Type: application/json' \
  --data '{"model":"chat-local","messages":[{"role":"user","content":"Hello"}],"max_tokens":24}' \
  http://127.0.0.1:8080/v1/chat/completions
kill -TERM "$gateway_pid"
wait "$gateway_pid"
kill "$fixture_pid"
wait "$fixture_pid" || true
```

A fresh provider key can be generated with
`gatewaycore keys create --tenant TENANT --output-secret-file PATH`, with
`GC_KEY_PEPPER` set to the current Alpha pepper. Add the emitted descriptor to
the configuration, including explicit allowed aliases. The secret file is
created exclusively with mode 0600. The CLI supports offline `models inspect`.
Remove or revoke a key by editing the configuration and restarting.

## Deployment

The binary binds both sockets before serving. Use a trusted TLS ingress or a
local/private trusted interface. Keep management on a separate interface or
loopback and restrict it by firewall. Serving requires configured aliases,
deployments, keys, a usable client pepper and applicable provider credentials.
Alpha serve uses pepper version 1. Configure one protected secret file or
environment reference; arbitrary nested settings do not come from environment.
The same config schema version applies to mock, Ollama and OpenAI. Flags take
priority over GC_CONFIG. Invalid configuration exits 2, runtime bind/serve
errors exit 1, and key-file state errors exit 3.

SIGINT/SIGTERM move the runtime into drain, disable readiness/admission, wait
for active work, and cancel through the cleanup deadline. The default total
ceiling is 35 seconds. The public liveness check does not invoke a provider.

Docker package uses a pinned build image, a non-root scratch runtime, system CA
roots and a public liveness probe. The supplied Compose file is an example of
one gateway instance, with read-only configuration. For bridged Compose, set
the public listener in that mounted config to 0.0.0.0:8080 and retain the host
loopback port binding. Use an operator-approved HTTPS provider. The loopback
HTTP mock/Ollama allowance applies inside the container network namespace.
The management port is not published by the example. Live container build and
runtime verification are pending.

No data migration is needed for Alpha. For rollback, retain the previous
binary and validated config separately. Restart resets in-memory rate limits,
active admission state and metrics.
