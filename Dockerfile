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
# Distroless has no shell to make the files directory, so it is made here
# and copied in owned by the image's nonroot user.
RUN mkdir -p /out/data/files

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=server /markaz /markaz
COPY --from=web /web/dist /web
COPY --from=server --chown=65532:65532 /out/data /data
ENV MARKAZ_ENV=prod \
    MARKAZ_HTTP_ADDR=:8080 \
    MARKAZ_WEB_DIR=/web \
    MARKAZ_FILES_DIR=/data/files
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/markaz"]
CMD ["serve"]
