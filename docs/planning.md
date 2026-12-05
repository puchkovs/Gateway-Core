# Catalog and safe planning

Catalog.New validates a typed config and copies all alias targets, endpoint and
credential references, model names and capability values. Snapshot maps are
private; getters copy slices/reference values. Config revision is SHA256 of the
validated deterministic config encoding, not a public config dump. Peppers and raw
keys are never inputs. No DNS, secret resolution, provider I/O or live discovery.

Planner receives an authenticated Subject and canonical Request with a bounded
context deadline. It checks operation/alias access, resolves the alias, intersects
deployment scopes and requires every effective capability/output cap. Static
aliases have one target; priority aliases sort ascending with deployment-ID tie breaks.
No compatible target yields a safe400; no permitted target yields403. A frozen
plan captures only this original candidate set; fallback may narrow it but
must not expand it. The HTTP layer makes no routing selection.

The planner performs no dispatch. The executor consumes this ordered authorized
subset with the same snapshot. See [reliability](reliability.md) for admission,
backoff and replay rules. Dynamic revocation and pricing certification remain
later gates.
