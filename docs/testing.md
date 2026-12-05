# Verification

Use standard Go testing, table cases, JSON fuzz seeds and counted localhost HTTP
requests. Normal tests require no credentials or external internet. The fixture
owns its server context, counts actual incoming requests atomically, supports
status/body/delay/drop scenarios and joins cancelled handlers on Close. Tests
verify cancellation using observable channels and bounded waits. They close
response bodies and idle client connections, then verify the listener is closed.
No adapter, SSE parser or gateway runner is hidden in the test fixture.

Run make help for command descriptions. make check runs formatting checks, vet,
all tests, build and dependency verification. Race, coverage, security and fuzz
are explicit separate commands. make smoke executes a counted localhost request.
After toolchain preparation, GOPROXY=off GOSUMDB=off GOTOOLCHAIN=local makes offline
operation explicit. A Linux network namespace or socket filtering can additionally
restrict tests to loopback; evidence records whether this was actually executed.

Useful fuzz campaign:

```sh
go test ./internal/config -run '^$' -fuzz FuzzParse -fuzztime 5s -parallel 2
```

Coverage is informational. Every test checks a specific contract; a percentage
is not evidence of full security, interoperability or performance acceptance.
GitHub Actions is prepared for the future repository and is not a recorded CI run.
Laptop resource benchmarks and provider live smoke are outside F0 acceptance.

On Linux with unprivileged user/network namespaces available, the egress-denied
run is reproducible with:

```sh
unshare -Urn python3 scripts/offline_test.py
```

This enables only loopback, requires an external connect to fail with
ENETUNREACH, then runs the full suite. It needs no netlink utility. Hosts that
disable user namespaces must report that separate run as unavailable.

## F1 regression and security coverage

F0 tests remain. F1 adds canonical invariant/immutability tests, strict chat/parser
and auth fuzz targets, scope/catalog/planner tests, safe HTTP error mappings and
real localhost ingress/deadline/cancellation tests. Negative integration cases
assert both zero consumer calls and zero counted upstream requests. A valid plan
crosses a real HTTP fixture once; its response is deliberately not exposed as a
model completion. Concurrent authentication, planning and handler tests run under
race detection. Scans are local; GitHub workflow execution remains NOT_RUN.

Fuzz each critical boundary separately with -parallel2: internal/config FuzzParse,
internal/api FuzzChat and internal/access FuzzAuthorization. Normal tests run all
seed corpora offline. Run the existing namespace script for explicit egress denial.


## F2 wire and transport checks

The integrated mock and Ollama fixtures count real HTTP requests. OpenAI wire
tests cover both configured output cap fields and a local HTTPS fixture with
fixture-only trust roots. Tests include certificate rejection, forwarding
boundaries, counted redirect and 429/5xx failures, malformed and oversized
body handling, cancellation, mixed DNS answers and connection reuse without
replay. Live provider verification is tracked separately.

```sh
go test ./internal/provider -run '^$' -fuzz '^FuzzDecode$' -fuzztime 5s -parallel 2
go test ./internal/execution -run '^$' -fuzz '^FuzzEgress$' -fuzztime 5s -parallel 2
```


## F3 streaming verification

TestStreamingIncrementalWire gates upstream completion until public text is
observed. TestStreamingCommitOutcomes checks both sides of commitment.
TestOpenAIStreamingTLSWire verifies the upstream TLS and wire path with local
fixture trust. TestStreamingClientCancellation, TestStreamingSlowClientBounds
and TestStreamingOverallDeadline check cleanup. Framing, parser, lifecycle and
usage invariants have dedicated fuzz campaigns.


## F4 reliability verification

Counted fallback fixtures cover the public wire and the proven pre-dispatch
network boundary. An immutable restricted plan cannot contact the reserve
deployment. Admission tests check queue capacity, cancellation, concurrent
rate debits, expired deadlines, double release and drain. Token bucket and
Retry-After parser invariants run under dedicated fuzz campaigns.
