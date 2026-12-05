# ADR-0022 Alpha admission and safe replay

Status: accepted for F4.

Use immutable priority order, a shared attempt budget and one lock for local
admission state. Keep deployment permits separate from the logical lifecycle.
Replay is limited to evidenced pre-write failures. Release the deployment
permit before cancellable backoff. HTTP owns downstream commitment; handing a
stream out of the runner terminates route selection. Readiness is an
authenticated runtime state signal. Preserve schema v1 and Alpha defaults.
The existing F5 and v0.2 boundaries govern metrics, operating integration and
circuit breaking.
