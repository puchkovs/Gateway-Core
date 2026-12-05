# F4 HTTP surface

The runtime handlers are composed by internal/app.BuildExecution. Foundation.Server
provides HTTP server configuration for an embedding host. The CLI remains offline.

| Listener | Route/method | Implemented behavior |
|---|---|---|
| Public | GET /healthz | Liveness200, no auth/provider access |
| Public | GET /v1/models | Authenticated authorized aliases only, sorted, no upstream |
| Public | POST /v1/chat/completions | Auth, strict gc-chat-1, permissions/capabilities, bounded attempt budget and canonical completion |
| Public | POST /v1/responses | Authenticated501 unsupported_endpoint |
| Management | GET /readyz | Authenticated200 while a composed runtime is ready, otherwise 503 |
| Management | GET /metrics | Authenticated501; metrics implementation pending |

Unknown paths404, wrong methods405 with Allow. No automatic slash redirects or
implicit HEAD support. Other-listener endpoints are unknown. Authentication is
required on everything except public health; route/method and bounded header
checks happen first. Duplicate security/protocol headers fail400. Missing or
malformed single bearer returns401 with WWW-Authenticate. Denied/unknown aliases
share403. Unsupported capability is400. Oversize413, media415, unavailable503,
deadline504, internal500, provider authentication502, provider rate limit429. No HTTP499 promise.

Errors match error.schema.json: message, type, param (nullable), code, request_id.
Only fixed public param names are emitted. No raw exception/provider body, URL,
credential, prompt, model response or stack trace is copied. A panicking consumer
becomes a safe500. A consumer that ignores
cancellation is trusted host code and cannot be forcibly terminated by the handler.

Every request gets a random gateway X-Request-ID; inbound ID is never trusted.
X-Correlation-ID must match ASCII [A-Za-z0-9._-]{1,128}; it is validated but neither
logged nor used as identity/labels. Timeout header is integer100..120000 and only
reduces the existing timeout/context deadline. Idempotency-Key is rejected even
when empty. Authorization never enters RequestPlan or the consumer callback.

The gc-chat-1 schema in docs/schemas is the public request contract. Parser
additionally enforces byte/depth limits, exact-case names, duplicates, valid Unicode
scalars, UTF-8 byte lengths and role positions. JSON only (optional UTF-8 charset),
no compression. Defaults preserve absence; explicit null is rejected. Exactly one
token cap is mandatory. stop supports one string or1..4 strings <=256UTF-8 bytes;
stream_options only include_usage and requires stream=true. Tools, images,
embeddings, schemas, extension bodies and tenant overrides are rejected.
Streaming requests require the stream capability and use the public SSE profile.

Discovery has object=list and model rows id/object/created/owned_by. IDs are public
aliases, owned_by is gateway-core and created=0 is a deterministic unset catalog
creation time. No provider data is queried. Both models and chat share scope
intersection, including deployment eligibility; no internal endpoint/key/tenant
metadata is returned. Discovery does not claim live model availability.

Integer DTO values use integer tokens without decimal/exponent notation; numeric
strings are not coerced. Server read deadlines require a normal net/http response
writer (or middleware forwarding ResponseController through Unwrap). Arbitrary
trusted in-process readers/consumers cannot be forcibly interrupted by Go context.
Early errors and unexpected GET bodies close the connection instead of draining
untrusted input. These boundaries are covered by localhost transport tests.


A successful response has one assistant choice, server-generated ID/time,
requested alias and nullable usage. The OpenAI or Ollama model identifier and
provider request ID are internal. An unknown finish produces a safe 502 under
the closed gc-chat-1 finish enum. See [execution](execution.md) for transport
and classification details.


Stream responses flush assistant role/text, a semantic finish, optional usage and
one DONE after the upstream terminal gate. Errors after the first write use a
safe stream_interrupted SSE event when delivery is still possible. See the
[streaming contract](streaming.md).


Local rate admission returns 429 gateway_rate_limit and Retry-After. Queue
saturation or wait expiration returns 429 gateway_concurrency_limit. Draining
returns 503 gateway_overloaded. These errors preserve the public error envelope.
