FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /chaoslab ./cmd/chaoslab

FROM alpine:3.25
COPY --from=build /chaoslab /usr/local/bin/chaoslab
USER nobody
ENTRYPOINT ["chaoslab"]
