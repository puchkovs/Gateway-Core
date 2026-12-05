# Streaming and lifecycle

A gc-chat-1 request with stream=true uses the same immutable plan, credential
binding, egress policy and HTTP/1.1 pool as non-streaming execution. A deployment
must include the stream capability. One handed-off stream has exactly one upstream body. Earlier proven pre-write
failures may consume part of the shared F4 budget. OpenAI sends stream_options.include_usage=true upstream;
Ollama uses native stream=true. The mock endpoint accepts SSE or NDJSON fixtures.

The adapter produces a typed record with assistant role metadata, text, finish,
cumulative usage or protocol terminal. The configured response media type is
checked before framing. OpenAI SSE accepts LF, CRLF and CR, the initial BOM,
comments and multiline data. Ollama consumes newline-terminated JSON records.
Each path validates UTF-8 before JSON decoding. The terminal marker must be
followed only by bounded whitespace and HTTP body closure. Another frame after
the marker fails, even across reads. Closure alone never implies success.

## Ownership

The runner owns body and attempt context. The API owns the public lifecycle.

| Phase | Transition |
|---|---|
| Upstream open | Execute the first authorized candidate using the shared transport |
| Preflight | Await validated text or a supported semantic finish; metadata alone does not commit |
| Delivering | Write and flush role and text chunks under the first-write commit boundary |
| Draining | Emit finish and accept bounded usage/terminal tail |
| Closed | Emit one optional final usage chunk and one DONE only on verified success |

Before a write or flush, failures use a safe JSON HTTP error. After commitment a
live connection can receive a stream_interrupted SSE error. The stream then ends
without DONE. A write failure stops consumption and cancels upstream. An unknown
finish is a protocol failure. No raw wire event or provider identifier is
serialized. Last-Event-ID does not resume a request.

## Timing, memory and accounting

The first meaningful deadline spans upstream opening and preflight. Comments,
empty records, role-only frames and usage-only frames cannot extend it. While
awaiting the next useful event, the idle timeout bounds upstream silence.
Following semantic finish, the tail deadline bounds usage and terminal reads.
The overall deadline and attempt timeout remain in force across all phases.
Downstream writes use a write-idle deadline capped by the request deadline and
are interrupted on client cancellation.

The F3 parser retains one in-progress frame and a small read-ahead buffer. It
counts raw field sizes against frame and buffer budgets. It does not accumulate
output text or queue events. The next frame is read only after the previous
public write and flush. Runtime streaming requires a buffer of at least 32
bytes to leave space for bounded read-ahead. There is no separate producer
goroutine. Cleanup cancels the context and closes the body once.

Cumulative usage dimensions replace or extend the previous snapshot, and
regressing counters fail. Cached/reasoning subsets are not added to totals.
Until verified termination, counts are partial. Complete input and output
counts produce the optional public usage chunk; absent dimensions produce null.
Generation certainty, public delivery and usage completeness are independent.
A disconnected client does not prove that the remote inference stopped.

## Verification scope

Counted localhost fixtures exercise fragmented frames, a verified local OpenAI
TLS stream, native Ollama NDJSON and public SSE. Local fixture coverage does not
establish live provider compatibility. Tool/reasoning events and durable accounting are outside the Alpha stream
profile. See [reliability](reliability.md) for the pre-handoff retry boundary.

## Threat coverage

Credential access and outbound origin validation remain on the execution boundary.
The public writer emits only typed text/finish/usage and a fixed error envelope.
A provider refusal emits a fixed message and content_filter, with provider detail
discarded. Repeated refusal fragments cannot duplicate the public message.
Oversized or malformed records terminate the attempt. Client-controlled headers
are not forwarded. Neither reconnect nor an interrupted stream can replay work.
