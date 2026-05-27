ARG GO_BASE_IMAGE=golang:1.22-bookworm
ARG BACKEND_RUNTIME_BASE_IMAGE=scratch

FROM ${GO_BASE_IMAGE} AS build

ARG GOPROXY=https://goproxy.cn,direct
ENV CGO_ENABLED=0 \
    GOPROXY=${GOPROXY}

WORKDIR /app/backend-go
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -trimpath -ldflags="-s -w" -o /out/hp-deploy-go ./cmd/server

FROM ${BACKEND_RUNTIME_BASE_IMAGE}

ENV TZ=Asia/Shanghai \
    SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt \
    HP_DEPLOY_GO_ADDR=:8000

WORKDIR /tmp
WORKDIR /app/backend-go
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /out/hp-deploy-go /usr/local/bin/hp-deploy-go

EXPOSE 8000
CMD ["hp-deploy-go"]
