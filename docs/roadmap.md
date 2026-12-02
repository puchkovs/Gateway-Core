# Roadmap

| Stage | Planned outcome | Gate |
|---|---|---|
| F0 | Toolchain, config, CLI, logging, transport fixture, developer tooling | Offline foundation checks and scans |
| F1 | Domain/API, auth, safe plan | Invalid input never dispatches |
| F2 | OpenAI/Ollama/mock single attempt | Counted wire fixtures |
| F3 | SSE/NDJSON, cancellation, terminal/usage | Byte splits, truncation, cleanup |
| F4 | Deadlines, bounded admission, retries/fallback | Certainty and concurrency tests |
| F5 / 0.1 | Complete text Alpha gateway | All 0.1 requirements, laptop resources |
| 0.2 | Tools/schema/embeddings, more adapters, circuit and selectors | New dialects and races |
| 0.3 | SQLite accounting, persistent quotas, Gemini, optional vision | Crash/budget math and bounds |
| 0.5 | Cache, tracing, reload, backups, experimental latency routing | Isolation/soak/restore |
| 1.0 | Stable single-instance contract | Full acceptance and advertised live profiles |

No release has been made. Durable budgets, distributed quotas, high availability,
full OpenAI compatibility and measured performance are not F0 capabilities.
Distributed storage and new API profiles require later ADRs and independent gates.

Current checkpoint: F1 validation/access/catalog/planning implemented and verified.
F2 single-attempt adapters, F3 streaming, F4 reliability/admission and F5 Alpha
completion remain unimplemented; no v0.1.0 release has occurred.
