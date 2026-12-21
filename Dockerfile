# syntax=docker/dockerfile:1
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY . .
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -ldflags="-s -w" -o /out/penny ./cmd/penny

FROM alpine:3.25
COPY --from=build /out/penny /usr/local/bin/penny
# A number needs no account in the image, so building for ARM needs no emulation.
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["penny"]
