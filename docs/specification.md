# Gateway Core engineering specification

Status: accepted design. This file describes the target product; Implemented behavior is listed in README and the requirement registry. It does not imply a
released API, live provider certification or measured performance.

## Product boundary

A standalone single-instance AI gateway normalizes bounded inference requests,
authenticates keys, filters permitted model aliases, selects deployments and owns
request reliability and usage metadata. It is not a training runtime, RAG engine,
agent orchestrator, tool executor, conversation store or billing platform.
The target host is Ubuntu, four logical CPUs and 8 GiB RAM, with no required GPU.
Go 1.27.4 is the implementation baseline; dependencies require explicit adoption.

## Public protocols (planned)

| Endpoint | First version | Contract |
|---|---|---|
| POST /v1/chat/completions | 0.1 | gc-chat-1 text, n=1, optional streaming |
| GET /v1/models | 0.1 | Authorized aliases only |
| POST /v1/embeddings | 0.2 | gc-embed-1 ordered finite vectors |
| POST /v1/responses | After 1.0 | 501 until separately implemented |
| /healthz | 0.1 | Liveness, no provider call |
| /readyz and /metrics | 0.1 | Separate management listener |

Unknown paths return 404, wrong methods 405. See api.md for the implemented route behavior.
JSON request/response/error schemas are in schemas/. gc-chat-1 requires alias
[A-Za-z0-9._-]{1,128}, 1..256 messages and exactly one of max_tokens or
max_completion_tokens in 1..4096. At most one system message, first only; other
roles user/assistant, string content. stream defaults false, temperature 0..2 only
if supported, n=1, stop is a string or 1..4 strings each <=256 UTF-8 bytes.
stream_options only include_usage:boolean and requires stream=true. store may only
be false and is forced false upstream where supported. Unsupported fields are
rejected before dispatch. Public IDs are gateway generated; public model is the
requested alias. Unknown usage is null, never fabricated zero.

gc-chat-2 adds 1..64 unique function tools, names [A-Za-z0-9_-]{1,64}, bounded
schema and complete call-ID/result references. No tool execution. Structured
outputs use strict=true and a bounded Draft 2020-12 subset: type, properties,
required, additionalProperties, items, enum, description, $defs and local $ref.
No recursive/remote/dynamic references, regex or composition keywords. Schema
<=32 KiB, depth<=16, nodes<=1024, enum<=256. Final output validation can fail a
stream after partial deltas; no success terminal on invalid output.

gc-embed-1 accepts 1..64 nonempty texts, total <=256 KiB UTF-8, float encoding,
optional supported dimensions 1..8192. Return finite equal-length vectors in input
order; invalid/missing vectors fail the entire response. Ollama truncate=false.
Optional vision from 0.3 accepts inline PNG/JPEG/WebP only: <=4 images, decoded
sum<=4 MiB, body<=6 MiB, <=16 MP per image, eight parse slots and separate memory
acceptance. Remote images, audio/video, hosted tools and opaque reasoning replay
are outside the stable contract.

X-Request-ID is generated; X-Correlation-ID is bounded opaque ASCII and never a
metric label. X-Gateway-Timeout-Ms is 100..120000 and only reduces the server
deadline. Idempotency-Key replay is unsupported. Responses contain no raw upstream
errors, credentials, URL query or prompt/tool content. Provider auth failure is
502, not client 401. Admission limits use 429; ledger unavailability uses 503;
deadline 504; internal error 500. Client cancellation is an internal outcome, not
a promised wire status 499. Retry-After uses nonnegative rounded-up seconds.

## Provider and canonical contracts (planned)

Domain separates request/result/event types from HTTP. Canonical usage preserves
nullable input total/uncached/cached/cache-write, output total and reasoning
subset, quality reported/estimated/unknown, partial/final completeness and revision.
Never add cached/reasoning subsets on top of totals. Unknown finish is not stop.
One Execute/OpenStream is one attempt. AttemptError includes safe class/code,
HTTP status, send state, execution certainty, stage and bounded retry-after;
only runner chooses retry. Static registry, no arbitrary overrides or plugins.

| Adapter | Wire mapping | First version |
|---|---|---|
| Mock | Counted local HTTP JSON/SSE fault fixtures | 0.1 |
| OpenAI | POST /v1/chat/completions; Bearer; store=false; internal usage tail | 0.1 |
| Ollama | POST /api/chat NDJSON done=true; options.num_predict; native counts | 0.1 |
| Anthropic | POST /v1/messages; pinned anthropic-version; system top level, typed blocks | 0.2 |
| Groq | /openai/v1/chat/completions; n=1, explicit capability allowlist | 0.2 |
| Generic | Operator-pinned HTTPS dialect, features default denied | 0.2 |
| Gemini | generateContent/streamGenerateContent stateless; systemInstruction, user/model roles | 0.3 |

Each deployment requires its own wire fixture/version and live status. No model
name alone proves capabilities. Gemini Interactions is a separate future profile.
No candidates with safety block is a refusal, not panic. Unknown content is never
silently dropped. Shared transport has bounded pooling, no redirects and proxies
disabled by default. DNS/IP and endpoint/credential policy are validated per dial;
HTTP error bodies are bounded to 64 KiB and never logged. Credentials resolve only
at the transport boundary; never forward client Authorization upstream.

## Reliability and streaming (planned)

Retry and fallback share max_attempts (default 2, range 1..3). not_dispatched needs
proof that no request was sent. 5xx, timeout after write and malformed 2xx are
unknown by default. safe_only forbids replay of unknown outcomes. Provider
rejection is replayable only with a certified safe-rejection contract. No retry
on cancellation, semantic refusal or after any downstream headers/write/heartbeat.
Backoff is uniform(0,min(2000ms,100ms*2^(i-1))); Retry-After sets a minimum and is
not shortened to fit deadline. Overall monotonic deadline covers queue, reserve,
backoff, transport, stream and client writes; switching target never resets it.
Normative default resource/time bounds are in config-defaults.json.

From 0.2 retry credits are per provider: capacity 2, refill one per 10 primary
dispatches, zero at restart. Circuit scope is endpoint+credential+model+operation+
adapter revision: window20, min10, failures>=50%, open15s, single half-open probe,
failed probe doubles duration to120s; stale epochs ignored. Cancellation releases
the probe and delays next probe >=1s. No automatic paid health probes.

Streaming preflights a meaningful event before commitment. A role delta or
heartbeat commits the HTTP response. Distinguish semantic finish, protocol end
and usage finality. Success has one DONE; errors/truncation have none. Allow a
bounded final usage tail <=2s and remaining deadline. Unknown usage stays null.
SSE supports LF/CRLF/CR, split UTF-8, initial BOM, multiline data and comments;
invalid UTF-8 or unfinished EOF frame fails. NDJSON is parsed separately. No
reconnect/resume. Demand-driven reads or bounded queue <=16 events/256 KiB,
including parser+queue. line<=64 KiB, frame/buffer<=256 KiB. Tool fragments keep
stable IDs/index, <=64 calls, <=256 KiB args/call and <=1 MiB total response.
Cancellation closes the upstream body, joins producers and releases permits once.
SIGTERM makes readiness false immediately, forbids new retries, drains30s,
cancels then cleans up2s, total<=35s.

## Admission and accounting (planned)

Alpha token bucket RPM60 with capacity60/refill1 per second, active32 global,
8 per deployment/tenant, queue16 global/4 tenant, wait100ms. Tenant queues are
part of global. Header slots64 bound body parsing before request admission.
Alpha counters reset on restart. Persistent scopes from0.3 use atomic grants.
SQLite WAL/FULL, foreign keys, one writer, <=4 readers, queue64, busy<=100ms or
remaining deadline; local file lock prevents a second process. No network FS/HA.

USD nanodollars checked int64; prices are decimal rational USD per million units.
Cost=ceil(sum(units*price*1000)), one rounding per attempt; intermediate big
integers/rationals, budget/reservation<=10^15 nanodollars. Example: input1000,
cached200, output100 with input1/cached0.1/output2 USD/M yields1,020,000 nanodollars.
Reasoning40 inside output100 is not added again. Unknown price/bounds reject
strict mode; estimate_guard is explicitly a soft guard with possible debt.

Reserve all accounts atomically before durable DISPATCH_INTENT and network send.
State: RESERVED → intent → reported settlement, or uncertain held; unsent reserve
can release. Crash after intent is uncertain, even if send may not have happened.
Unknown dispatched holds do not expire or release on restart. Each retry has its
own hold. Settlement revisions are unique/idempotent; holds decrease and settled
cost increases atomically. An operator can conservatively settle the full hold
with audit evidence; later actual usage makes one correction in the same period.
Overrun records debt and disables deployment; never clip actual cost. No network
or telemetry within a ledger transaction. Recovery does not resend model work.
Tables: migrations, tenants, keys, config revisions, budget accounts, quota buckets,
requests, attempts, reservations/account links, usage/settlement/audit events and
pricing revisions. No bodies/secrets. Requests30d, audit/settlements/prices180d;
never purge open holds. Retention batches<=1000, state budget1GiB; consistent
backup/restore preserves holds and rejects unknown/corrupt migration checksums.

## Security, cache and telemetry (planned)

Client keys: gc_live_<random128-bit-id>.<base64url(random32)>, HMAC-SHA256 with
versioned pepper and constant-time comparison. No plaintext secrets/default keys.
Keys identify tenant; caller cannot override tenant/model rights. Before every
attempt recheck active key, expiry, enabled tenant and permissions. In-flight
work may finish after revocation. Secret files regular, no symlinks, mode0600;
state directory0700. Endpoint policy rejects private/reserved/metadata IPs unless
explicitly authorized, including mapped IPv6/NAT64/6to4 and mixed DNS results.
No redirects, remote refs or request-controlled URL. Root/host compromise remains
outside the gateway boundary; prompt injection is not solved by string rules.

Exact nonstream cache from0.5 is tenant+permission+alias+deployment+model+adapter+
policy revision scoped. All influential fields are canonicalized in an HMAC key.
Auth/revocation/RPM run before lookup. Mutable models need explicit acceptance
and TTL<=60s. TTL default60s/ceiling300s; memory32MiB, entry256KiB, entries1024,
LRU+expiry. Single-flight same tenant/scope, waiters<=8, inflight<=64; cancelled
leader never creates automatic follower dispatch. Cache hits have zero provider
attempt/cost, new public IDs and usage=null. No cache of errors, tools or streams.

Only metadata is logged. Metrics use bounded configured labels and cap20000
series; no client-supplied strings as labels. Duration buckets in seconds:
.0005,.001,.0025,.005,.01,.025,.05,.1,.25,.5,1,2.5,5,10,30,60,120.
Trace success sampling1%, exporter timeout<=1s, queue<=512; exporter failure drops
telemetry and cannot block inference/accounting. Content attributes/events disabled.
Config reload from0.5 validates a whole immutable snapshot then atomically swaps;
old requests retain snapshot, new attempts recheck permissions/revocation.

## Acceptance and operational boundaries

Default verification is offline, counted local transport plus deterministic
fixtures; fuzz, race, fault and crash tests cover actual invariants. Live tests
are opt-in and limited; advertised stable provider profiles need release live
smoke. Local F2 wire fixtures establish offline profile behavior. Provisional text RSS
<=512MiB at C32, overhead C8 p95<=10ms/p99<=25ms require reference-laptop evidence,
paired five-repeat benchmarks and errors/manifest. Soak requires cleanup<=2s
and FD/goroutine baseline+10. None of these performance claims is measured in F0.
Deployment aims for one nonroot binary/config, optional read-only container and
TLS ingress, management firewall, persistent local volume and restore rehearsal.
No remote publication, release tag or next-stage implementation is authorized here.
