ARG GO_BASE_IMAGE=golang:1.22-bookworm
ARG DEBIAN_BASE_IMAGE=debian:bookworm-slim

FROM ${GO_BASE_IMAGE} AS build

ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 \
    GOPROXY=${GOPROXY}

WORKDIR /app/backend-go
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/hp-deploy-go ./cmd/server

FROM ${DEBIAN_BASE_IMAGE}

ENV TZ=Asia/Shanghai \
    HP_DEPLOY_GO_ADDR=:8000

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app/backend-go
COPY --from=build /out/hp-deploy-go /usr/local/bin/hp-deploy-go

EXPOSE 8000
CMD ["hp-deploy-go"]
