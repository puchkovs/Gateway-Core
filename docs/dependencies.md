# Dependency and license inventory

Checked 2026-12-02. Runtime and tests use the Go standard library only. There are
zero direct/transitive external runtime modules; go.mod records the exact minimum
Go 1.27.4 baseline. No go.sum is generated without external modules.

| Item | Pin | License | Purpose |
|---|---|---|---|
| Gateway Core | development | MIT | Project source |
| Go compiler/standard library | go1.27.4 linux/amd64 | BSD-3-Clause (Go-LICENSE preserved) | Build and runtime |
| govulncheck | golang.org/x/vuln v1.10.0 | BSD-3-Clause | Developer/CI vulnerability scanner |
| Gitleaks | v8.30.1 | MIT | Developer/CI secret scanner |
| actions/checkout | d23441a48e516b6c34aea4fa41551a30e30af803 (v6) | MIT | Future CI checkout |
| actions/setup-go | 924ae3a1cded613372ab5595356fb5720e22ba16 (v6) | MIT | Future CI toolchain setup |

Go official archive SHA256:
7226736c2339719cda28fbf3a54d71aa63bcefe376e98cef00034268dab24840.
Gitleaks linux_x64 archive SHA256:
551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb.
Tool executables/caches are not included in the handoff. Their licenses apply to
their respective tools; there are no vendored runtime source trees. Scanner
build-dependency pins are recorded in toolchain-inventory.json. A Go standard
library build also incorporates third-party notices shipped with Go; see
notices/Go-THIRD-PARTY-NOTICES. make sbom emits the actual root module and standard
library inventory, failing on unaudited external module adoption.

Official evidence: https://go.dev/doc/devel/release and https://go.dev/dl/ list
1.27.4 as the current supported 1.27 patch at this check. Installation archive was
checksum verified and go version executed. Gitleaks release asset/checksum and
action tag commit IDs were resolved from their official repositories before use.
The vulnerability database freshness is recorded with scan results; scans have
no guarantee about undisclosed vulnerabilities. Prepared CI is not a completed
GitHub Actions run.

## GenAI mapping pin for future telemetry

Repository: https://github.com/open-telemetry/semantic-conventions-genai
Tag: v0.1.0; commit: d0e74ba6c48bcc4ded473b1828a8212f06b23753.
Source manifest: model/manifest.yaml at that commit.
schema_url: https://opentelemetry.io/schemas/semconv-genai-dev/0.1.0-dev
Dependency schema: https://opentelemetry.io/schemas/1.45.0
Stability: development, not a stable runtime contract.

This records a future mapping baseline only; no OTel SDK, traces or exporters are
implemented. Domain usage remains nullable and content collection stays disabled.
Future mapping needs a field-by-field compatibility ADR and acceptance before
emission, including handling unknown usage and revised inference metric names.
