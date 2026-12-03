# Gateway Core F1 acceptance

Date: 2026-12-03. Scope: Domain, API, Authentication and Safe Request Planning.
Status: PASS for local F1 gates. F2 has not started. Version0.1.0 is not released.
Application source tested: `56ccdef12d620d7655ad474469088cd48fe5fff0`. Source fingerprint:
`640e6cec3df4b6514beab385857fc329fac4fda3c5cdfae451f849a47059f08c`. Later documentation commits do not change this fingerprint.
The external final handoff report identifies its exact final HEAD and restored copy.

## Recovery and baseline regression

The F0 bundle and ZIP matched their available SHA256SUMS entries. git bundle verify,
main HEAD31a7aa3e92d5d3254203549307e8f1e0939be322, git fsck and ten original commits
were checked. ZIP files matched restored tracked files except one historical CSV:
its ZIP working copy used CRLF while Git stored LF. Its normalized contents were
identical. No source/history was replaced. The separate F0 acceptance Markdown was
not downloaded for an independent checksum check; repository F0 evidence was read.
Fresh F0 make check, test-race, smoke and go mod verify all exited0 before changes.
Original SHA remains an ancestor. No push or release tag was made; no remote repository was created.

## Implemented architecture and behavior

Domain has typed request/identity/profile/message/result/usage/error/plan contracts,
private immutable state and defensive copies. System instruction is separated from
ordinary user/assistant messages. Unknown counts and finish remain explicit; cached
and reasoning subsets are not added to totals. Optional usage contract/revision,
served-model/request metadata and attempt certainty/send/stage/status fields are
retained without raw error maps. No HTTP, SQL, config or telemetry domain imports.

Strict JSON checks are shared with F0 through internal/strictjson. This includes
unpaired surrogate rejection, fixing silent string replacement in the earlier
parser with a separate regression commit. Config v1 has additive policies described
in ADR-0019. config validate remains offline and does not resolve secrets or DNS.

Access authenticates canonical bearer keys using HMAC-SHA256/hmac.Equal and copied
host-supplied versioned peppers. Tenant, principal and key permissions intersect.
No insecure default credential. Catalog snapshots freeze descriptors and explicit
capabilities. Planner filters and orders candidates, fixes revisions/attempt bounds
and deadline, and constructs a plan without credentials or endpoint references.

Public handlers: health200; authorized models200; chat validation/auth/authorization/
planning then503 without an executor; authenticated Responses501. Management-only
readiness503 and metrics501 intentionally do not claim later runtime capabilities.
Unknown paths404, wrong methods405 with Allow. DTO/header/body bounds, request IDs,
shortening timeout override, fixed safe errors, canary-free typed metadata logs and
safe panic handling are implemented. Early errors/unexpected GET bodies close the
connection, avoiding unbounded net/http drain. Incomplete body reads expire safely.

The PlanConsumer boundary accepts only context and a verified immutable plan.
Tests use a counted localhost HTTP upstream. There is no fake successful model,
no provider adapter, retry/fallback executor, SSE/NDJSON, database or admission
system. Frontend ingress slots are a parse bound, not complete tenant/RPM admission.
internal/app is the handler composition root; the executable retains only offline
CLI commands. Keys create and serve are not advertised as working commands.

## Actual verification

334 leaf test cases passed (352 pass events including parent suites;
47 top-level tests/fuzz targets; 11 seed cases). Statement coverage
is81.4%, informational rather than a release threshold. All F0 tests remain.
Race detector passed. Three requested five-second fuzz campaigns passed:
config24745, chat10914, authorization161374 executions,
197033 total. Warm Go fuzz cache seeds are reflected in raw logs.

Formatting, vet, all tests, coverage, build, mod verify, make check/smoke, CLI
regressions, HTTP integration/security tests, dependency review and schema/docs
checks passed. The full suite passed inside an isolated network namespace with
only loopback and an external-connect ENETUNREACH check. GOMAXPROCS=4 throughout.
Source bundle was independently cloned with matching HEAD; make check/race/clean
and clean status passed. Final exact artifacts are checked in the external report.

The negative integration matrix proves zero consumer calls AND zero actual counted
upstream hits for rejected requests; a valid authorized plan crosses the local HTTP
boundary once. Concurrent authentication/planning/handler tests pass under race.
Handler tests cover body/header/media errors; real TCP/HTTP tests cover repeated
Authorization, deadlines, client cancellation, incomplete body and early rejection
cleanup. Error mapping
keeps provider authentication502 distinct from client401 and exposes no raw input.

Verification command, exit, duration and output records are in verification-f1/.
Expected invalid CLI commands exit2. Development failures and their corrections
are retained separately; they are not final failing gates. Earlier verification
snapshots are labeled pre-audit. The tested source fingerprint is authoritative;
VCS modified=true in intermediate builds reflects pending documentation changes.

## Security, dependencies and environment

No external runtime dependency was added; go.sum remains absent intentionally.
Go1.27.4 was installed from its official checksum-verified archive without replacing
system tools. MIT and Go notices are retained. Updated CycloneDX module inventory
is verification-f1/sbom.cdx.json; no unrelated runtime/source tree is vendored.
Pinned scanner versions remain govulncheck1.10.0 and Gitleaks8.30.1; both local scans
passed with no findings, including reachable history and working files. The observed
vulnerability DB metadata is2026-11-24, so advisory freshness/unknown vulnerabilities
are limitations. No paid provider request or live smoke was executed.

This is remote Debian13 Linux x86_64,9 available logical CPUs,9967MiB RAM, no swap,
initial workspace free7.7GiB; tests constrained to4 Go processors. It is not the
Ubuntu4CPU/8GiB laptop and is not resource/performance acceptance. GitHub Actions
was reviewed and extended with parser/auth fuzz jobs but was not run remotely:
NOT_RUN. Existing immutable action and tool pins were retained.

## Requirement state and remaining scope

All60 IDs/target versions are preserved. State counts: {'PARTIAL': 16, 'IMPLEMENTED': 3, 'NOT_IMPLEMENTED': 41}.
New complete F1 portions: FR-02 canonical contracts and FR-05 authorized discovery.
FR-01 remains PARTIAL until actual inference/stream behavior; FR-06 remains planning
only; FR-09 lacks serving/key bootstrap/runtime certification; FR-10 lacks metrics.
Security/reliability rows explicitly retain future transport/revocation/exporter
work. No entire streaming, retry or threat-model requirement is claimed complete.
Detailed touched controls and residual risks are in f1-threat-coverage.json.

Known nonblocking boundaries: host supplies peppers and generates/reissues keys;
legacy F0 label-like IDs remain offline-only and fail runtime bootstrap. Permissions
change by restart; no live reload/durable revoke. Capabilities are operator-declared,
not model-name guesses or live proof. DNS/IP/redirect enforcement is F2. Trusted
consumers must honor context, and middleware must forward ResponseController for
network read deadlines. A blocking trusted log writer/consumer is not forcibly
killed by Go context. No production, inference availability, metrics, durable
budgets, distributed limits or complete OpenAI compatibility is claimed.

All15 local F1 acceptance gates passed, no known open mandatory blocker. F2–F5 and
reference-laptop/remote-CI release gates remain unimplemented or NOT_RUN. F1 is ready
for a separate F2 single-attempt implementation task after final handoff checks.
