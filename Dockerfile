FROM golang:1.27.4-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34 AS build
WORKDIR /src
COPY go.mod .
COPY cmd ./cmd
COPY internal ./internal
ARG TARGETOS=linux
ARG TARGETARCH=amd64
ARG VERSION=v0.1.0-rc.1
ENV GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off CGO_ENABLED=0
RUN test "$(go env GOVERSION)" = go1.27.4 && go mod verify && \
    GOOS="$TARGETOS" GOARCH="$TARGETARCH" go build -trimpath -buildvcs=false \
    -ldflags "-X github.com/puchkovs/gateway-core/internal/cli.Version=$VERSION" \
    -o /out/gatewaycore ./cmd/gatewaycore

FROM scratch
COPY --from=build /out/gatewaycore /gatewaycore
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /usr/share/doc/ca-certificates/copyright /licenses/ca-certificates
COPY LICENSE /licenses/Gateway-Core-MIT
COPY docs/notices /licenses/go
USER 65532:65532
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s CMD ["/gatewaycore","healthcheck"]
ENTRYPOINT ["/gatewaycore"]
CMD ["serve","--config","/config/gateway.json"]
