# Single-attempt execution

The HTTP handler accepts authorized gc-chat-1 text requests at
`POST /v1/chat/completions`. It validates the request and hands an immutable plan
to `app.BuildExecution`'s runner. Streaming shares deployment binding and egress with this path. See [streaming](streaming.md).

| Adapter | Route | Request details | Non-streaming result |
|---|---|---|---|
| OpenAI | POST /v1/chat/completions | Configured model, bearer credential, store=false and one explicit cap field | One assistant choice, finish, optional prompt/completion and subset counts |
| Ollama | POST /api/chat | Native options.num_predict, stream=false, optional operator bearer credential | Assistant text, done=true, done_reason, optional prompt/eval counts |
| Mock | POST /mock/chat | Local counted fixture, max_completion_tokens | Synthetic OpenAI-shaped success or enabled fixture fault |

OpenAI and Ollama receive ordered messages, with the system instruction first.
Sampling fields are sent only when present and supported. Response decoding is
bounded and rejects duplicate keys, invalid Unicode, unexpected structured
message content and invalid usage counts. Unknown finish and usage remain
explicit. Refusals use a fixed safe message. The public completion is serialized
under the requested alias and gateway-generated ID. Provider IDs, model metadata
and usage subsets are internal. Incomplete public usage is null.

A shared pooled HTTP/1.1 transport has configured dial/TLS/header deadlines, a
16 KiB response-header limit, bounded connection counts and a 30-second idle
pool expiry. The attempt timeout covers the full response read and is capped by
the plan deadline. The response body limit defaults to 1 MiB. Error bodies are normally closed unread. A bounded OpenAI 404 envelope is checked
for the model-not-found code. Raw provider messages are discarded. Cancellation interrupts DNS, TCP, TLS or body I/O.
Use Runtime.CloseIdleConnections when the embedding host retires the runtime.

Only operator-configured root origins are accepted. HTTPS verifies the original
hostname and system trust roots. Every DNS address is checked at each new
connection, and only the first validated numeric address is dialed. A mixed
answer fails closed. HTTP mock/Ollama and local TLS fixtures require an explicit
loopback literal and exact host:port. F2 has no general private-network exception.
Redirects, egress proxies from environment and gzip auto-decoding are disabled.

The deployment binds a credential reference to its origin, model and adapter.
OpenAI requires a credential reference. Ollama and mock accept optional bearer
credentials. The runner resolves the operator value immediately before sending.
Linux file credentials use canonical absolute paths and regular 0600 files, with
no symlink components. Environment credentials work on other platforms. Tokens
are bounded at 4096 printable ASCII bytes without spaces. A final LF or CRLF in
a file is removed.

Attempt errors carry safe code, execution certainty, send state and stage, with
HTTP status, bounded Retry-After and a validated request ID when available.
Pre-dispatch failures require evidence of no connection handed to HTTP. Once a
connection has been obtained, ambiguous write/read outcomes remain unknown.
An individual attempt never replays or selects another deployment. The logical
runner owns [optional safe retry and fallback](reliability.md). Logs contain fixed codes,
gateway-generated request ID, stage, status and duration, without raw provider
error, URL, credentials or message content. Metrics and live provider checks have
separate acceptance gates.
