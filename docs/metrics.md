# Operational metrics

Scrape the authenticated management-only GET /metrics. The endpoint exposes
Prometheus text format 0.0.4 directly from a bounded process-local snapshot.

| Family | Type and meaning |
|---|---|
| gateway_requests_total | Logical HTTP outcomes, with pre-auth denial counted separately |
| gateway_attempts_total | Upstream dispatches or ambiguous transport writes |
| gateway_attempt_allocations_total | Runner allocations, including proven pre-write failures |
| gateway_attempt_duration_seconds | Attempt result timing, through open for handed-off streams |
| gateway_upstream_duration_seconds | Non-stream completion or stream body completion |
| gateway_request_duration_seconds | HTTP acceptance through response/error |
| gateway_stage_duration_seconds | Fixed auth, parse, route, admit and normalize stages |
| gateway_ttft_seconds / gateway_upstream_ttft_seconds | Public text and meaningful upstream event timing |
| gateway_stream_write_wait_seconds | Downstream write/flush time |
| gateway_retries_total / gateway_fallbacks_total | Extra attempts and next-deployment selection |
| gateway_streams_total / gateway_provider_errors_total | Typed stream outcome and attempted provider failures |
| gateway_active_requests / gateway_queued_requests | Current admission gauges |
| gateway_usage_tokens_total | Known input/output totals partitioned by quality |
| gateway_admission_rejections_total / gateway_deadline_exhausted_total | Admission and deadline failures |
| gateway_telemetry_dropped_total | Log queue overflow or sink write error |

Latency uses the 17 shared buckets through 120 seconds plus +Inf. Series use
only enumerated outcome, stage, direction and quality values. Per-request,
tenant, raw endpoint, inbound header and credential values cannot become labels.
Metric writes are detached from collector locks. The production log queue has
256 fixed-size slots and one writer; a slow or failed sink drops records.
