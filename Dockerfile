FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd cmd
COPY internal internal
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -o /chaoslab ./cmd/chaoslab

# Mọi service và lệnh chạy lab trong terminal
FROM alpine:3.25 AS app
COPY --from=build /chaoslab /usr/local/bin/chaoslab
USER nobody
ENTRYPOINT ["chaoslab"]

FROM node:24-alpine AS ui
WORKDIR /src
ENV NEXT_TELEMETRY_DISABLED=1
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web ./
RUN npm run build

# Như app, thêm các file tĩnh của giao diện
FROM app AS web
COPY --from=ui /src/out /srv/web
ENV WEB_DIR=/srv/web
