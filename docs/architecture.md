# Architecture and stage boundaries

Gateway Core is a modular monolith, assembled in cmd/gatewaycore. F0 has four
concrete packages: config (offline structural validation), cli (operator commands),
telemetry (typed JSON log events), and testsupport (localhost HTTP fault fixture).
The composition root only wires the CLI to process environment and standard I/O.
There are no empty future packages or external runtime dependencies.

The planned dependency direction is API → service/runner → domain contracts,
planner, admission and adapters. Domain must not import HTTP, SQL or telemetry.
The API does not select routes; adapters perform one attempt and never retry.
The runner owns request and attempt lifetime. No SQL or telemetry call may be
required while holding an HTTP resource lock. Future accounting settlement uses
a separate bounded cleanup context. F0 adds no domain interfaces prematurely.

The future RequestPlan is immutable: request/principal/tenant IDs, configuration
and alias revisions, operation, capabilities, permitted candidates, attempts,
replay policy, overall deadline, pricing revision and protocol profile. Secret
values are excluded. Fallback never expands the originally permitted candidates.
Headers committed, content started, protocol terminal, final usage and durable
settlement are distinct states.

F1 implements domain/API parsing, authentication, capabilities and safe request
planning. F2 adds OpenAI, Ollama and mock single-attempt adapters. F3 adds bounded
SSE/NDJSON normalization. F4 adds runner deadlines, retry/fallback and admission.
F5 closes Alpha acceptance. None of these future features is implemented in F0.
