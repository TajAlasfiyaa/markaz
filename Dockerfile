# Production image: one binary plus the built web UI.

FROM node:24-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

FROM golang:1.27-alpine AS server
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /markaz ./cmd/markaz

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /markaz /markaz
COPY --from=web /web/dist /web
ENV MARKAZ_ENV=prod \
    MARKAZ_HTTP_ADDR=:8080 \
    MARKAZ_WEB_DIR=/web
EXPOSE 8080
ENTRYPOINT ["/markaz"]
CMD ["serve"]
