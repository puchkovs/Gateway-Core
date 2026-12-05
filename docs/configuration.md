# Configuration contract (F2, retaining the F0/F1 profiles)

CONFIGURATION.md in the approved design defines numeric defaults; REQUIREMENTS.md
defines feature requirements. All normative numeric defaults are preserved in
[config-defaults.json](config-defaults.json). No parameter is a measured capacity.

Configuration is a single UTF-8 JSON object with required schema_version=1.
The reader consumes at most 1 MiB plus one sentinel byte. Maximum open object/array
nesting is 32 (the root counts as one). Duplicate decoded names, unknown exact-case
fields, explicit null, invalid scalar types, integer overflow, trailing values and
malformed input are errors. Optional groups use deterministic field defaults;
explicit zero is preserved and checked against its range. Errors expose fixed
codes only, without field values, unknown names, filenames or underlying I/O text.

The minimal offline foundation profile is examples/f0.json. Empty catalogs are
valid as offline foundation descriptors. Populated objects require their identity,
references and contract fields; targets use priority=0 when omitted. Keys require
nonzero 32-byte hexadecimal HMACs and a pepper reference. Placeholders are rejected.
Secret references use exactly one env name or file path; neither is resolved.

Only mock/openai/ollama and chat/text/stream/temperature/stop descriptors are accepted. This is
structural configuration support, not runtime provider support. HTTP is accepted
only for literal loopback mock/Ollama endpoints with an exact host:port allowlist.
Credentials in URLs, query strings and fragments are rejected. HTTPS endpoints
are structurally parsed; DNS/IP enforcement and transport credential binding belong to F2.
The validator never queries DNS, contacts providers, opens secrets or binds ports.

Validation checks unique IDs, dangling references, key alias references, scalar/resource
bounds and timeout/stream/admission/shutdown consistency. Alias targets reference
deployments only, so alias cycles cannot be represented. Declared capability compatibility and permissions are checked in F1; live profile
certification and pricing remain pending. F2 resolves and validates endpoints at the transport boundary.
FR-09 is PARTIAL. CLI success covers descriptors, not runtime execution readiness.

Resource maxima not specified by the design use the conservative F0 bounds in
ADR-0018. Cache must remain disabled and replay_policy must be safe_only in F0.
Store/cache settings are validated descriptors; neither subsystem exists yet.
The config schema is a structural aid, not a substitute for parser validation.

Commands:

```sh
bin/gatewaycore config validate --config examples/f0.json
GC_CONFIG=examples/f0.json bin/gatewaycore config validate
```

Explicit --config (including --config=PATH) overrides GC_CONFIG. An explicit empty
path fails instead of falling back. Repeated flags and extra arguments fail.
Exit 0 means accepted offline configuration descriptors; exit 2 means invalid config or
usage. No serve, keys, usage, models or migration commands are available.

## F1 additions

Optional tenants/principals and per-key operations/principal/allow_deployments are
specified in ADR-0019. Every operation/alias/deployment reference is validated,
including cross-tenant key bindings and duplicate scopes. Temperature and stop
capabilities require explicit declarations. Incomplete text profiles are rejected.
F0 minimal examples remain valid offline. Runtime access additionally requires
canonical random key IDs and trusted versioned peppers supplied by the host.
Config validation resolves no secret or DNS and is still not full FR-09 acceptance.

examples/f1-policy.json is a valid offline policy example with an empty key list.
It deliberately grants no usable client credential. It does not start a mock or
provide a running inference gateway. Runtime keys and peppers are host-supplied;
there is no default admin or provider secret.


## F2 provider execution

Set each OpenAI deployment's `openai_output_cap_field` to `max_completion_tokens`
or `max_tokens` according to its verified model contract. The field is reserved
for OpenAI deployments. A provider credential reference uses exactly one
`env` or `file` member. BuildExecution validates the origin and binds it to the
deployment. Config validation stays offline and does not resolve credentials.

OpenAI uses an HTTPS root origin such as `https://api.openai.com`. Ollama and
mock accept an explicitly allowed loopback literal/port. Adapter paths are fixed.
See [execution](execution.md) for TLS, pooling and credential file constraints.


## F3 streaming bounds

The stream first_meaningful_ms, idle_ms, write_idle_ms and usage_tail_ms settings
bound individual phases inside the inherited attempt and request deadlines.
The pull decoder uses line_max_bytes, frame_max_bytes and buffer_max_bytes.
It has no prefetch queue. Streaming runtime requires buffer_max_bytes >= 32.


## F4 reliability

Schema v1 and its defaults are unchanged. retries.max_attempts is the shared
logical limit and retries.replay_policy is safe_only. The admission block governs
logical and deployment capacity and queue bounds. limits.rpm_per_key configures
the local token bucket. Plan and transport deadlines constrain admission,
backoff, and all later attempts. Config validation remains offline.


Serve validates both listener configurations and checks runtime key/provider
secret references before binding. Alpha uses one pepper reference at version 1.
See [operations](operations.md) for exit codes, key creation and live opt-in.
Ollama and OpenAI example files are offline templates. Before serving, populate
approved model identifiers and provision client keys using the operator workflow.
