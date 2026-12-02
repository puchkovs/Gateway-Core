# F0 configuration contract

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
valid because F0 cannot serve traffic. Populated objects require their identity,
references and contract fields; targets use priority=0 when omitted. Keys require
nonzero 32-byte hexadecimal HMACs and a pepper reference. Placeholders are rejected.
Secret references use exactly one env name or file path; neither is resolved.

Only mock/openai/ollama and chat/text/stream descriptors are accepted. This is
structural configuration support, not runtime provider support. HTTP is accepted
only for literal loopback mock/Ollama endpoints with an exact host:port allowlist.
Credentials in URLs, query strings and fragments are rejected. HTTPS endpoints
are structurally parsed; DNS/IP enforcement and credential binding belong to F1/F2.
The validator never queries DNS, contacts providers, opens secrets or binds ports.

F0 checks unique IDs, dangling references, key alias references, scalar/resource
bounds and timeout/stream/admission/shutdown consistency. Alias targets reference
deployments only, so alias cycles cannot be represented. Capability compatibility,
permissions, pricing certification and safe endpoint resolution remain pending.
FR-09 is PARTIAL. Validation success is explicitly labeled structural in the CLI.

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
Exit 0 means accepted F0 structural configuration; exit 2 means invalid config or
usage. No serve, keys, usage, models or migration commands are available.
