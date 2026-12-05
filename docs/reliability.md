# Alpha routing, admission and reliability

The runner uses an immutable authorized plan from the catalog snapshot. Static
has one target. Priority sorts by ascending configured priority and then by
deployment ID. The runner checks each ordered candidate against the same
snapshot and capability set. It acquires a permit for the first available
candidate atomically. Saturated candidates can be skipped without consuming
attempt budget. No candidate can enter execution from outside the plan. The
public alias stays pinned and provider credentials are resolved only for the
selected deployment.

## Admission

The front header/body semaphore is separate from application admission.
One mutex controls the logical global and tenant active limits, per-deployment
attempt limits, queues and rate buckets. Logical and attempt waiters each have
FIFO order and share the global and per-tenant queue caps. Queue wait is capped
by queue_wait_ms and the original request deadline. Cancellation removes the
waiter; every successful grant has one idempotent release. The deployment slot
covers upstream body/stream ownership and is released before retry backoff.
The logical slot remains held during backoff and public completion delivery.

Default capacities are 32 logical requests, 8 per tenant and 8 attempts per
deployment. Up to 16 waiters globally and 4 per tenant wait at most 100 ms.
Over-capacity or queue expiration yields 429 gateway_concurrency_limit.
Draining yields 503 gateway_overloaded.

The accepted inference request charges one per-key RPM debit. Retries reuse
that debit. Configured keys are preallocated; unknown/unauthorized IDs cannot
create state. The bucket has capacity RPM and earns RPM tokens per minute with
monotonic fixed-point accounting. Default capacity is 60. Rejections return
429 gateway_rate_limit with a ceil-rounded Retry-After hint. Discovery is
separate and performs no inference. All counters reset with a process restart.

## Replay boundary

A logical request has one attempt budget, default two and hard maximum three.
Network work begins inside an individual attempt deadline derived from the
original deadline. The runner consumes budget on each allocated attempt,
including proven pre-write network failures, and closes resources before
another attempt. A safe network failure advances to a later permitted priority
candidate when one remains; the final or static candidate can be retried
within the same budget.

The safe_only allowlist requires NotDispatched plus NotSent and a dial-stage
network failure or a proven pre-write TLS timeout. TLS verification failures,
egress policy errors and missing credentials fail closed. Upstream 429/5xx,
ambiguous writes, malformed success responses and stream failures after headers
never authorize replay in this profile. No adapter currently certifies a
replayable upstream rejection. Once a stream is handed off to the API there
can be no further attempts, including preflight errors from that body.

Retry delay uses uniform full jitter over 0..min(2s,100ms*2^(retry-1)), floored
by any valid Retry-After. If the delay cannot fit the inherited deadline, the
last typed result is returned. Backoff and both admission queues are cancellable.
No exactly-once or aggregate charge claim is made. The public response contains
only successful generation usage. Attempt outcomes remain distinct in logs.

## Readiness, cleanup and security coverage

The management readiness endpoint requires authentication. A composed runtime
with deployments reports ready until drain. Neither readiness nor process
liveness invokes a provider. Runtime.Shutdown stops admission and retries,
drains active contexts for the configured interval, cancels remaining requests,
and waits a bounded cleanup interval before closing idle transport pools.
Signal wiring and the serving command belong to the embedding host and the
Alpha operating stage.

Replay and fallback do not alter tenant, capabilities or model alias. A
nonempty POST without an idempotency key or GetBody prevents HTTP/1.1 transport
replay. Counted wire tests cover a reused connection failure, authorized
fallback, forbidden fallback and upstream failures. Request/attempt logs have
bounded attempt ordinals, active count, duration and typed failure categories.
No arbitrary labels, credential values or inference content are logged.

Circuit breaking, health-aware routing and provider retry credits belong to
v0.2. The metrics exporter and operating acceptance belong to F5. No state is
distributed or durable.
