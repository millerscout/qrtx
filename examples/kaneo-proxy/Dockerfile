# Builds qrtx-kaneo-proxy. Run from the repository root:
#   docker build -f examples/kaneo-proxy/Dockerfile -t kaneo-proxy .
# No secret is baked in: the shared key and the allowlist are mounted as files
# at run time (see service.yaml and docs/kaneo-sso.md).
FROM golang:1.24 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY src ./src
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/qrtx-kaneo-proxy ./src/qrtx-kaneo-proxy

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/qrtx-kaneo-proxy /qrtx-kaneo-proxy
EXPOSE 8080
ENTRYPOINT ["/qrtx-kaneo-proxy"]
