# Engineering rules

Keep domain independent of HTTP, SQL and telemetry. API does not route; adapters
do not retry; the future runner owns request lifetime. Build components in the
composition root. Add only packages with a concrete consumer. Use the standard
library first. Never emit secrets or model content. Keep tests offline and use
counted localhost transport fixtures. Run make check and make test-race after
behavior changes. Record partial requirements honestly. Do not publish or tag
without an explicit request. Preserve third-party license notices.
