# Multi-stage single-machine build for Mosaic (Web + Worker share the same binary)
FROM node:22-alpine AS frontend
WORKDIR /app
COPY package.json package-lock.json* ./
RUN if [ -f package-lock.json ]; then npm ci; else npm install; fi
COPY vite.config.ts tsconfig.json ./
COPY resources ./resources
RUN npm run build

FROM golang:1.27-alpine AS backend
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /app/public/build ./public/build
RUN CGO_ENABLED=0 GOOS=linux go build -o /mosaic .

FROM alpine:3.21
WORKDIR /app
RUN apk add --no-cache ca-certificates tzdata
COPY --from=backend /mosaic /app/mosaic
COPY --from=frontend /app/public/build /app/public/build
RUN mkdir -p /app/storage
EXPOSE 8000
CMD ["/app/mosaic"]
