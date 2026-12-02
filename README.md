# Gateway Core

Gateway Core is a standalone AI gateway under development. The planned modular
monolith separates API parsing, access, planning, admission, single-attempt provider
adapters, request execution and accounting. F0 establishes local configuration,
CLI and test infrastructure. No gateway listener or provider adapter is available.

Status: development, F0. Version 0.1.0 has not been released.

Implemented: strict bounded JSON configuration with exact field names and
structural Alpha catalog validation; offline version/help/config validate CLI;
JSON metadata logger with levels; counted localhost HTTP fixture with delay,
cancellation, status and connection-drop controls. There is no serve command.

Requires Go 1.27.4, Git and GNU Make; race checks additionally need a supported
C toolchain (GCC on Linux). Python 3 is used only for the optional SBOM script.
Docker, GPU, databases, provider credentials and runtime downloads are not needed.

From a local checkout or a restored bundle:

```sh
git clone gateway-core-f0.bundle gateway-core
cd gateway-core
make build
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
[requirement status](docs/requirements-status.json). Planned API schemas are
included for contract work; no public gateway API is implemented. FR-09 and
FR-10 remain partial. No provider support, production readiness, durable budgets,
distributed quotas, high availability or performance results are claimed.

All original project code is licensed under [MIT](LICENSE). The Go standard
library notice is preserved in docs/notices. No external runtime modules are
adopted, so no artificial go.sum is present.
