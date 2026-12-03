# Canonical F1 contracts

internal/domain imports only the standard library, without HTTP, SQL, config,
telemetry or providers. Typed IDs, Operation and ProtocolProfile are distinct.
NewRequestID uses128 random bits; NewRequest validates gateway identity and chat.
Message, ChatRequest, CapabilityProfile and RequestPlan keep state private and
copy every supplied/returned slice. Temperature values are copied. System instruction is separated from ordinary
user/assistant messages during DTO conversion. Plans bind the
request/principal/tenant, config/alias revisions, required capabilities, ordered
eligible candidates, attempt count, safe_only policy, deadline and gc-chat-1.
Pricing revision is explicitly absent in Alpha. No credentials or endpoint refs
enter the plan. Canonical request content is not a loggable event.

Count distinguishes known zero from unknown. Usage preserves independent optional
input total/uncached/cached/cache-write, output total and reasoning counts, quality,
completeness and contract/event revisions. Cached and reasoning counts are subsets,
not additive totals. Constructors reject inconsistent known dimensions; they do
not infer missing totals. Unknown finish remains unknown, never stop. ChatResult
has no successful provider source on this stage; it is a bounded typed contract.
AttemptError separates safe code, execution certainty and send state, rejects
impossible not-dispatched/sent combinations and does not decide replay policy.

Go zero values can be constructed; protected boundaries reject incomplete requests,
subjects and plans before consumption. Read-only getters and constructors are the
supported path. No untyped maps cross authentication/planning/execution boundaries.
