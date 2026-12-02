# ADR-0012: Budgets

Status: accepted design, 2026-12-02. Implementation is limited to the stage recorded
in the requirement registry.

Decision: Checked integer nanodollars and rational prices; per-attempt durable holds; strict bounds distinguished from estimates.

Context: keep the gateway independently maintainable on a 4-CPU, 8-GiB machine.
Consequence: narrow explicit contracts need their own negative/fault tests;
this decision alone does not establish runtime support or measured performance.
Changes require a new ADR with API/state and acceptance impact.
