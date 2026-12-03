# ADR-0019: F1 policies and plan boundary

Status: accepted, 2026-12-03. Extends schema_version=1 additively.

The Alpha design fixes key/tenant/alias semantics but does not define every policy
field. Preserve the F0 profile. Optional tenants and principals arrays add explicit
policy narrowing. Entries have id, allow_aliases, operations, allow_deployments;
principals also name their tenant, tenants have enabled (absent means false).
Keys optionally reference principal and carry operations/allow_deployments.

If tenants is omitted, the legacy tenant is inferred from each key. If principals
is omitted, principal ID is the public key ID. If present, both arrays are strict
registries: dangling/cross-tenant bindings fail. Omitted per-key operations retain
Alpha chat/models only. Explicit tenant/principal operation and alias lists are
deny-by-default: omission/empty means no grants. Deployment omission means the
alias's configured deployments, but explicit [] denies all. Effective permissions
intersect every key, principal and tenant scope. No wildcard or future operation.

Runtime key IDs are 16 random bytes encoded as 32 lowercase hex characters; secret
is 32 random bytes encoded as canonical unpadded base64url. HMAC-SHA256 covers the
decoded secret component with the versioned pepper as HMAC key. The full format is
gc_live_<id>.<secret>. Bearer scheme is case-insensitive, token bytes are exact.
Offline F0 label-like key IDs remain structurally accepted for compatibility;
access.New rejects them as non-runtime key identities. No raw default key is
supplied. Operators pass already resolved peppers to app.Build; config validate
never reads them. Runtime initialization checks all pepper versions and lengths.
Key creation CLI remains a later Alpha completion task, not a fictional F1 command.
Revocation in this stage is config removal/restart, not durable dynamic revocation.

Capability declarations now allow temperature and stop; their absence denies that
sampling feature. Every runtime text profile must declare chat/text and its output
cap. This is an operator contract; live provider behavior is not certified on F1.
Priority is ascending with config order as a stable tie breaker. Static has one
target. No attempt is executed, retried or selected by the HTTP layer.

F1 uses a PlanConsumer callback with only context and an immutable plan as a real
integration boundary. There is no successful inference return path. Missing
consumer returns503 no_healthy_upstream; nil return is an internal error. Tests
inject counted local HTTP consumers; production adapters and a runner belong to F2+.
Unknown and unauthorized model aliases have the same public403 envelope to avoid
enumeration; the internal error taxonomy remains distinct. All routes except
health require client bearer auth. Public and management handlers are separate.
Management readiness remains503 and metrics501 until their later gates exist.

HTTP metadata limits are enforced before authentication. Header/body ingress slots
bound parsing, but are not the future RPM/tenant/provider admission system. Body
read deadlines are bounded by the overall context; incomplete bodies close the
connection, avoiding unbounded net/http drain. Overall timeout is fixed before
parsing; override only shortens it. Cancellation closes transport through deadline
and consumer context; injected consumers must honor context. F1 cannot forcibly
kill a trusted callback that ignores cancellation.

As with F0 configuration, integer DTO fields require integer JSON tokens. There
is no coercion from strings, booleans, decimal or exponent tokens. Machine schemas
retain the approved numeric bounds; lexical integer strictness, duplicate rejection
and UTF-8 byte/depth constraints are additional runtime checks outside JSON Schema.
