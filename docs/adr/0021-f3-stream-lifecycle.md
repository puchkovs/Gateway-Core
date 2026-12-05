# ADR-0021 Pull-based streaming lifecycle

Status: accepted for F3.

Framing and normalized events belong to provider. The runner opens one stream
using the current transport and owns its cancellation/body lifetime. The API
owns commitment and terminal output. Demand-driven reads keep buffering tied
to one frame and avoid a producer queue. A semantic finish and validated wire
terminal are both required. Detect events after the protocol terminal during
the bounded final read through HTTP closure. Public errors after commitment are
SSE errors. Fallback and replay remain outside F3.
