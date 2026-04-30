FROM node:22-alpine AS build

WORKDIR /app/frontend
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM nginx:1.27-alpine

COPY --from=build /app/frontend/dist /usr/share/nginx/html
COPY docker-config.sh /docker-entrypoint.d/10-hp-deploy-config.sh
RUN chmod +x /docker-entrypoint.d/10-hp-deploy-config.sh

EXPOSE 80
