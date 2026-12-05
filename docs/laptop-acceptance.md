# Gateway Core v0.1.0 laptop acceptance

Use the reference Ubuntu laptop with four available logical CPUs and about
8 GiB RAM. Keep the laptop on AC power and stop unrelated builds, tests and
inference processes during timing. Keep all release artifacts in one directory.

```sh
sha256sum -c SHA256SUMS
git clone gateway-core-v0.1.0-rc1.bundle gateway-core
cd gateway-core
git bundle verify ../gateway-core-v0.1.0-rc1.bundle
git fsck --full --strict
git rev-parse HEAD
git status --porcelain
go version
test "$(go env GOVERSION)" = go1.27.4
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOMAXPROCS=4
make check test-race smoke
make build VERSION=v0.1.0-rc.1
unshare -Urn python3 scripts/isolated_alpha.py
```

Compare HEAD to the F5 report. The SHA256SUMS may also cover the packaged
executable and benchmark evidence. Network namespace verification requires
unprivileged user namespaces and Linux loopback address configuration.

## Timed profiles

Start these only after tests and builds have ended. Each full point runs a
15-second warm-up and five 60-second paired measurements. The harness separates
gateway CPU affinity from generator/mock affinity. It stores raw samples,
resource timelines, per-run counts, paired overhead and host metadata.

```sh
python3 scripts/benchmark_alpha.py --profile B1 --full --reference --output ../laptop-b1
python3 scripts/check_benchmark.py ../laptop-b1/summary.json --output ../laptop-b1-thresholds.json
for scenario in normal slow cancel; do
  python3 scripts/benchmark_alpha.py --profile B4 --full --reference --scenario "$scenario" --output "../laptop-b4-$scenario"
done
for rate in 10 50 100; do
  python3 scripts/benchmark_alpha.py --profile B6 --full --reference --concurrency 16 --rate "$rate" --output "../laptop-b6-$rate"
done
for scenario in rate-fault fault drop header-stall partial; do
  python3 scripts/benchmark_alpha.py --profile B7 --full --reference --scenario "$scenario" --output "../laptop-b7-$scenario"
done
du -sh ../laptop-* ../gateway-core ~/.cache/go-build
```

The automated B1 checks require median paired C8 p95 ≤ 10 ms and p99 ≤ 25 ms
at both delays and C32 gateway peak RSS ≤ 512 MiB. Verify combined gateway,
generator and mock RSS ≤ 2 GiB and retained artifacts ≤ 2 GiB excluding Go
toolchain caches. Review the rejection denominator, timestamp gaps, provider
attempt amplification, B4 cancellation cleanup (target ≤ 2 seconds), FD
settling and load interference. Save host OS/CPU/RAM/governor details and all
raw results. The 30-minute mixed C8 B8 soak is a later release profile and can
be run separately with `--profile B8 --full`.

Live provider and GitHub CI evidence are separate from this host gate. The
local fixtures require neither a paid API key nor a model download.
