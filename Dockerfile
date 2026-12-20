FROM node:24-alpine AS web
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
COPY web/embed.go ./web/embed.go
COPY --from=web /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/station-mini2-panel ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/station-mini2-panel /station-mini2-panel
EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/station-mini2-panel"]
