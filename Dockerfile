# One image serves both the API and the UI: the Go binary embeds the built
# frontend. Build context is the repository root.

# 1. Frontend: Vite writes its build into backend/internal/web/dist.
FROM node:22-alpine AS web
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci
COPY frontend/ ./
RUN npm run build

# 2. Backend: a static binary with the frontend embedded.
FROM golang:1.27 AS build
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
COPY --from=web /src/backend/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -tags embed -trimpath -ldflags="-s -w" -o /atlas-engine-server ./cmd/server

# 3. Runtime: nothing but the binary. No disk state; the cache is memory only.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /atlas-engine-server /atlas-engine-server
EXPOSE 8080
ENTRYPOINT ["/atlas-engine-server"]
CMD ["-addr", ":8080"]
