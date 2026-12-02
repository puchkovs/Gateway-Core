# ADR-0018: F0 structural Alpha configuration

Status: accepted for F0, 2026-12-02.

The approved configuration specifies defaults but leaves some document and range
bounds open. F0 needs deterministic validation before domain execution exists.
Use a 1-MiB document ceiling and strict exact-case property names. No null values
are accepted. Minimal schema_version-only documents are valid offline descriptors;
serving traffic will require populated authenticated domain snapshots later.

Preserve every normative numeric default. For resource counts/bytes without an
explicit upper range, cap the F0 text profile at that default, allowing smaller
positive values. Queue sizes may be zero. General timeout inputs cap at 120000 ms;
queue wait and store busy timeout cap at 100 ms. Cache TTL retains its specified
300000-ms ceiling, but enabling cache is rejected. Retries accept 1..3 and only
safe_only on F0. These are conservative supported-profile restrictions, not a
change to future gateway semantics. New profiles require explicit acceptance.

Keys/providers are capped at 1024/128; IDs at 128 ASCII characters; model strings
at 256 bytes. Alias targets are deployment IDs only, bounded by fallback depth;
cycles are unrepresentable. Priority defaults to zero. Registry validation rejects
dangling references. HTTPS DNS/egress, live capability compatibility, permissions,
pricing and secret file permissions are domain/runtime gates, not F0 claims.

F0 diagnostics expose fixed codes. Logging takes only typed fixed events: there
is no arbitrary message/attribute/error entry point and no claim of a universal
redactor. No external runtime dependencies or fake go.sum are needed.
