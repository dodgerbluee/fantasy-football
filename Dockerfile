# syntax=docker/dockerfile:1

FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY data ./data
COPY --from=web /web/dist ./web/dist
RUN mkdir -p /empty && CGO_ENABLED=0 GOOS=linux go build -o /chopper-board .

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /chopper-board /app/chopper-board
COPY --from=build /src/web/dist /app/web/dist
COPY --from=build --chown=nonroot:nonroot /empty /app/data
ENV PORT=8791 \
    OLLAMA_URL=http://192.168.69.7:11434/api/generate \
    OLLAMA_MODEL=gemma4:26b \
    OLLAMA_TIMEOUT=90 \
    AI_PROVIDER=ollama
EXPOSE 8791
USER nonroot:nonroot
ENTRYPOINT ["/app/chopper-board"]
