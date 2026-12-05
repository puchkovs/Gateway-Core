# Gateway Core

Gateway Core is a standalone AI gateway under development. The Go modular
monolith separates strict API validation, HMAC bearer access, model discovery,
safe planning, bounded request execution and provider wire normalization.

Status: v0.1.0-rc.1 candidate. The final v0.1.0 release is pending acceptance.

The HTTP application composes through internal/app.BuildExecution. It supports
authorized gc-chat-1 text completion and incremental SSE through OpenAI, Ollama and a
counted local mock profile. Provider evidence comes from local wire fixtures.
The composed runtime adds ordered fallback, safe retry, bounded admission and
local per-key RPM. Management readiness reflects runtime drain state. The
executable serves public and management HTTP listeners.

Requires Go 1.27.4, Git and GNU Make; race checks additionally need a supported
C toolchain (GCC on Linux). Python 3 is used only for the optional SBOM script.
Docker, GPU, databases, provider credentials and runtime downloads are not needed.

From a local checkout or a restored bundle:

```sh
git clone gateway-core-v0.1.0-rc1.bundle gateway-core
cd gateway-core
make build VERSION=v0.1.0-rc.1
bin/gatewaycore version
bin/gatewaycore help
bin/gatewaycore config validate --config examples/f0.json
make check
make test-race
make smoke
```

Install the pinned Go toolchain from https://go.dev/dl/ and verify its official
checksum. Put its bin directory first on PATH. The go executable must be the Go
language toolchain. GOTOOLCHAIN=local prevents automatic toolchain downloads.
After preparation, GOPROXY=off GOSUMDB=off suffice for the standard-library build.

| Command | Result |
|---|---|
| make help | Lists local developer commands |
| make fmt / fmt-check | Formats / verifies formatting |
| make vet | Static checks |
| make test / test-race | Offline suite / race detector |
| make coverage | coverage.out and coverage.html |
| make build | bin/gatewaycore, development version |
| make check | Formatting, vet, tests, build, module verification |
| make smoke | Counted local HTTP transport test |
| make verify | Module integrity verification |
| make sbom | CycloneDX JSON on stdout (Python 3 required) |
| make vuln / secrets | Prepared pinned scanners on PATH |
| make clean | Only known binary and coverage files |

See [configuration](docs/configuration.md), [architecture](docs/architecture.md),
[engineering specification](docs/specification.md), [roadmap](docs/roadmap.md),
[testing](docs/testing.md), [dependencies](docs/dependencies.md) and
[requirement status](docs/requirements-status.json). See [execution](docs/execution.md) and [streaming](docs/streaming.md) for wire, lifecycle and deployment bounds.

All original project code is licensed under [MIT](LICENSE). The Go standard
library notice is preserved in docs/notices. No external runtime modules are
adopted, so no artificial go.sum is present.

HTTP and planning details: [HTTP API](docs/api.md), [domain](docs/domain.md),
[access](docs/access.md), [planning/catalog](docs/planning.md), and
[policy ADR](docs/adr/0019-f1-access-and-planning.md). The design specification
records later target behavior; current status is in the requirement registry.


Start with the [local quickstart](docs/operations.md). See
[provider compatibility](docs/provider-support.md), [metrics](docs/metrics.md)
and [reference laptop acceptance](docs/laptop-acceptance.md) for the candidate
evidence and remaining gates.
