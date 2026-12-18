FROM node:25-alpine AS build

WORKDIR /app

COPY package*.json ./
RUN npm ci

COPY . .
# Served behind nginx which proxies /api to the backend, so the SPA must
# call the API on the same origin (relative), not the localhost:8080 default.
ENV VITE_API_BASE_URL=/api/v1
RUN npm run build

FROM nginx:alpine

COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /app/dist /usr/share/nginx/html

EXPOSE 80
