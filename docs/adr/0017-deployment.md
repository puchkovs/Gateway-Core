# ADR-0017: Deployment

Status: accepted design, 2026-12-02. Implementation is limited to the stage recorded
in the requirement registry.

Decision: One binary/config, single instance, optional nonroot containers; no mandatory external stores.

Context: keep the gateway independently maintainable on a 4-CPU, 8-GiB machine.
Consequence: narrow explicit contracts need their own negative/fault tests;
this decision alone does not establish runtime support or measured performance.
Changes require a new ADR with API/state and acceptance impact.
