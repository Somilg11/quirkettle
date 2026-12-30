FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd cmd
COPY demo demo
COPY internal internal
COPY scenarios scenarios
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api && mkdir /data

FROM scratch
COPY --from=build /api /api
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=65532:65532 /data /data
USER 65532
ENTRYPOINT ["/api", "--listen", "0.0.0.0:8787", "--allow-nonloopback", "--data", "/data"]
