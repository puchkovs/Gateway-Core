# Gateway Core F0 foundations acceptance

Date: 2026-12-02. Scope: F0 only. Development, no release tag or publication.
Tested application source: a841cd940b43d88a3878b50166090480d66464a6. Subsequent acceptance documentation commits
must leave the source fingerprint unchanged: 5583cb3cfc8089b357c1a6624a790e648a2bcfd411816924bd5c5e3a78d7e066.
A preliminary source bundle was restored with matching HEAD; make check, smoke
and clean passed with an empty git status. The final handoff report independently
identifies and checks its exact final HEAD and bundle restoration.

## Implemented

Independent Go module; bounded strict JSON config, typed Alpha descriptors,
structural references, defaults and bounds; offline version/help/config validate;
JSON logging with typed events; real counted localhost HTTP upstream with fault,
delay/cancellation and joined resource cleanup; developer Make targets, future
immutable-action CI, SBOM/dependency inventory, own design/ADRs and 60-entry trace.
No database, external runtime module, provider adapter, API listener or runner.

## Environment and toolchain

Debian GNU/Linux13 (trixie), x86_64, 9 logical CPUs available, 9967MiB RAM,
no swap; workspace had 7.7GiB free initially. Tests set GOMAXPROCS=4. This is a
remote environment, not the Ubuntu4CPU/8GiB reference laptop. No laptop or gateway
performance claim is made. Git2.56.1; GCC available; Docker absent and optional.
The preinstalled command named go was unrelated software and rejected version;
the official Go1.27.4 archive was checksum verified and used from a dedicated bin
path. No system tool was replaced. See dependencies.md for official pins/notices.

## Executed verification

194 leaf test cases passed, including five fuzz seeds; 202 passing
Go test events include parent suites. 17 top-level tests/fuzz targets,
four packages with tests. cmd/gatewaycore is exercised through real binary smoke;
its direct main function remains uninstrumented by unit coverage. Total statement
coverage93.6%. A five-second fuzz campaign executed3266 cases and passed. Race,
formatting, vet, all tests, build, mod verify, all required Make targets, version,
help, config validation, counted local transport and real exit-code smoke passed.

Network-denied execution used an isolated user/network namespace, enabled only
loopback via ioctl, proved an external connect had ENETUNREACH, then ran all tests.
The optional strace route failed because ptrace is forbidden; it is not evidence
for network behavior and does not replace the successful namespace test.

Every verification run in verification/*.json records command, exit code,
stdout/stderr and duration when available. Expected invalid CLI invocations have
exit2. runs.json preserves the ordered Make/test campaign; individual run files
include the supplementary binary/offline/security checks.

## Security and dependencies

No external runtime dependency; no fake go.sum. go mod verify passed. CycloneDX
inventory generated from the module graph; Go BSD notices retained. Tool-only
scanner transitive versions are captured in toolchain-inventory.json.
govulncheck v1.10.0 initially passed, a later repeated fetch was denied with
Forbidden, and an actual retry completed with No vulnerabilities found. Both
the failed attempt and successful retry are retained. The observed database
metadata reports update2026-11-24, so this is not a guarantee of full advisory
freshness or absence of unknown vulnerabilities. Gitleaks8.30.1 passed working
files and reachable history; final archive/history scans are in the handoff.
Prepared GitHub Actions was not executed remotely.

## Review

Parser checks duplicate decoded names before typed binding, nesting before
recursion, document bytes before full decode, and rejects null/unknown exact names.
Defaults apply only to absent values; explicit zero is range checked. Error codes
never include user strings, filenames or raw system errors. Secret refs are not
resolved. Catalog references cannot express alias cycles; all targets are direct
deployments. Full capability compatibility, pricing, egress and permissions remain
pending, so FR-09 is PARTIAL. Logger foundation does not complete FR-10.
HTTP fixture owns cancellation and joins active handlers before Close returns.
Tests use observable channels and bounded timeouts, copy fixtures and close bodies.
Architecture contains no empty future packages or unnecessary external framework.
Four machine schemas, local documentation links and all60 requirement IDs/versions
were checked. There is no full gateway or fake provider demo.

Requirement state: one IMPLEMENTED (NFR-01), seven PARTIAL,52 NOT_IMPLEMENTED.
PASS results in the registry apply to implemented F0 portions only. Future stage
requirements are NOT_RUN. No complete API/security/runtime acceptance is implied.

## Remaining boundaries

F1 must add canonical types, authentication, permissions, capability validation
and safe planning; it has not started. No serve, key bootstrap, model discovery,
SSE, retries, quotas, metrics, persistence, real providers, performance benchmark,
production deployment or full API compatibility is claimed. Go/GenAI/tool pins
must be reconsidered before future adoption; GenAI v0.1.0 remains development.
F0 local foundations are ready for a separate F1 task after handoff verification.
