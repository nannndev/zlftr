# Stage 1: Build Frontend SPA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go Single Binary (dengan embedded UI)
FROM golang:1.25-alpine AS go-builder
WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
COPY --from=web-builder /src/web/dist ./web/dist
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /zlftr ./cmd/zlftr

# Stage 3: Minimal Runtime + FFmpeg
FROM alpine:3.21
RUN apk add --no-cache ca-certificates ffmpeg tzdata
WORKDIR /app
COPY --from=go-builder /zlftr /usr/local/bin/zlftr
EXPOSE 8080
ENTRYPOINT ["zlftr"]
