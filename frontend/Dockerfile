ARG NODE_BASE_IMAGE=node:22-alpine
ARG NGINX_BASE_IMAGE=nginx:1.27-alpine

FROM ${NODE_BASE_IMAGE} AS build

ARG NPM_REGISTRY=https://registry.npmmirror.com

WORKDIR /app/frontend
COPY package*.json ./
RUN npm config set registry "${NPM_REGISTRY}" && \
    npm ci --prefer-offline --no-audit
COPY . .
RUN npm run build

FROM ${NGINX_BASE_IMAGE}

ENV TZ=Asia/Shanghai

COPY --from=build /app/frontend/dist /usr/share/nginx/html
COPY docker-config.sh /docker-entrypoint.d/10-hp-deploy-config.sh
RUN apk add --no-cache tzdata && \
    cp /usr/share/zoneinfo/${TZ} /etc/localtime && \
    echo ${TZ} > /etc/timezone && \
    chmod +x /docker-entrypoint.d/10-hp-deploy-config.sh

EXPOSE 80
