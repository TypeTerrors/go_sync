FROM --platform=$BUILDPLATFORM golang:1.25 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG TARGETOS
ARG TARGETARCH
ARG GOSYNC_COMMIT
RUN if [ -n "$GOSYNC_COMMIT" ]; then test "${#GOSYNC_COMMIT}" -eq 40 && printf "%s" "$GOSYNC_COMMIT" | grep -Eq '^[0-9a-f]{40}$' || exit 1; fi && \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags "-X github.com/TypeTerrors/go_sync/internal/version.Commit=$GOSYNC_COMMIT" -o /gosync ./cmd/server
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /gosync /gosync
USER 65532:65532
EXPOSE 50051/tcp 50052/tcp 5353/udp
ENTRYPOINT ["/gosync"]
