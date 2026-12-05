# Architecture and stage boundaries

Gateway Core is a modular monolith using the Go standard library. The executable
assembles operator commands and signal-driven serving in cmd/gatewaycore. The HTTP application is
assembled by internal/app.BuildExecution, which constructs one config snapshot
and shares it between the planner and executor. Serve binds both listeners before opening traffic.

| Package | Responsibility |
|---|---|
| config, strictjson | Bounded offline decoding and operator descriptor validation |
| domain | Canonical requests, plans, results, usage and typed outcomes |
| access, catalog, planner | Authenticate, intersect scopes, freeze descriptors and plan permitted candidates |
| api | HTTP validation, plan handoff, completion encoding and safe errors |
| execution | Bind adapters to deployments, resolve credentials, enforce egress, own logical requests and individual attempts |
| provider | Static registry and typed wire encoding, framing and normalization for text chat |
| telemetry | Fixed request and attempt events |
| testsupport | Counted local HTTP and synthetic credential fixtures |

Domain imports neither HTTP, SQL nor telemetry. API depends on the typed
PlanConsumer function and is unaware of the adapter and endpoint on a plan.
The executor resolves the original candidate order against the same snapshot
and acquires request and deployment permits.
Adapters do not perform I/O. The executor owns transport, deadline and outcome
classification. Secrets stay outside config snapshots, domain and telemetry.
No SQL, external SDK or dynamic plugin dependency is present.

F3 adds bounded stream framing in provider, upstream body ownership in execution
and downstream commit and terminal ownership in api. F4 adds [bounded admission, retry and fallback](reliability.md). F5 adds process lifecycle, metric export and candidate packaging.
