FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build

ARG TARGETOS TARGETARCH
ARG VERSION=dev

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN go test ./...
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" \
    -o /out/prometheus-apache2-exporter ./cmd/prometheus-apache2-exporter

FROM scratch

# Root certificates for HTTPS status URLs.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/prometheus-apache2-exporter /prometheus-apache2-exporter

USER 65534:65534

EXPOSE 9117

ENTRYPOINT ["/prometheus-apache2-exporter"]
