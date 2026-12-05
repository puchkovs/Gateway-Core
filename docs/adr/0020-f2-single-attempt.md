# ADR-0020 Single non-streaming attempt

Status: accepted for F2.

Use a statically compiled registry for OpenAI, Ollama and mock. Adapters encode
one provider-specific request and decode one canonical response. Execution owns
network I/O, context lifetime, credential access, body limits and typed attempt
outcomes. The HTTP callback returns a canonical result or a safe error. One
authorized plan selects its first already eligible candidate. The remaining
candidates and the plan's configured attempt limit have no execution effect in F2.

Use one HTTP/1.1 transport with bounded connection pooling. Each dispatch is a
nonempty POST without GetBody or an idempotency header. Go 1.27.4 transport replay
rules and a reused connection failure fixture protect the one-attempt boundary.
RoundTrip handles no redirects. Environment proxies and automatic compression
are disabled. For new connections, validate every resolved address before dialing
one numeric IP. The configured host stays the TLS verification name. The only
local exception is an exact loopback literal plus port for mock or Ollama.
HTTPS profiles take a root origin. The adapter owns the complete upstream path.

A deployment explicitly selects the OpenAI output cap field. Provider credentials
come from operator environment or Linux absolute regular 0600 files opened without
following symlinks. No provider credential is inferred from the client request.
Canonical unknown finish remains unknown. The gc-chat-1 response schema has no
unknown finish value, so the public handler returns a protocol error for it.
Partial usage uses null on the public contract and preserves known dimensions
internally. 429 and 5xx keep unknown execution certainty. Provider 401/403 is
configuration rejection with no claim about charges and no replay.

F2 certifies local wire profiles. Stream execution, provider live certification
and serving/release integration have later acceptance gates.
