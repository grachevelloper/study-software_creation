FROM node:25-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package*.json ./
RUN npm ci
COPY frontend ./
RUN npm run build

FROM golang:1.26.12-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY migrations ./migrations
COPY internal ./internal
COPY cmd ./cmd
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/markdown-notes . && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/smoke ./cmd/smoke

FROM alpine:3.23
RUN addgroup -g 10001 app && adduser -D -H -u 10001 -G app app
WORKDIR /app
ENV HOST=0.0.0.0 PORT=8080 FRONTEND_DIR=/app/frontend
COPY --from=backend /out/markdown-notes /out/smoke /usr/local/bin/
COPY --from=frontend /src/frontend/dist /app/frontend
USER 10001:10001
EXPOSE 8080
HEALTHCHECK --interval=10s --timeout=3s --start-period=15s --retries=6 \
  CMD wget -q -T 2 -O /dev/null http://127.0.0.1:8080/healthz || exit 1
CMD ["markdown-notes"]
