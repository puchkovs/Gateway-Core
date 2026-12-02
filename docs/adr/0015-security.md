# ADR-0015: Security

Status: accepted design, 2026-12-02. Implementation is limited to the stage recorded
in the requirement registry.

Decision: Typed default-deny policies; operator-only endpoints; no tool execution or dynamic code.

Context: keep the gateway independently maintainable on a 4-CPU, 8-GiB machine.
Consequence: narrow explicit contracts need their own negative/fault tests;
this decision alone does not establish runtime support or measured performance.
Changes require a new ADR with API/state and acceptance impact.
