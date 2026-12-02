# Authentication and authorization

Client keys and provider credentials have separate types and boundaries. Runtime
access stores HMAC digests, copied operator peppers and immutable scope snapshots.
It accepts exactly one Authorization value, a Bearer scheme, one space and the
canonical key format specified in ADR-0019. Unknown/malformed/disabled credentials
return the same401 without exposing the raw value. HMAC uses crypto/hmac with
SHA256 and hmac.Equal. A dummy digest operation is used for syntactically valid
unknown IDs; this is not a claim of whole-request constant-time execution.

Each request authenticates anew and receives an unforgeable-from-public-fields
Subject. Key, principal and tenant scopes intersect. Tenant enabled is checked on
authentication; operation, alias and deployment access are checked during planning
and discovery. A client cannot supply tenant, raw model, endpoint or credential
through accepted DTOs. Configuration is frozen; restart is needed for Alpha
permission/key updates. Future attempts must recheck current revocation policy.
No durable revoke, expiry lifecycle or concurrent config reload is advertised.

Explicit tenants/principals reference existing catalogs; errors have fixed codes.
Provider secret references remain unresolved. Host startup supplies trusted peppers
by version; app.Build refuses missing/short peppers and invalid runtime key IDs.
The offline config command cannot prove that a secret exists or that an endpoint
is safe to dial. Full egress enforcement and live profiles belong to F2+.
