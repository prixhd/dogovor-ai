# Build context: repository root.
FROM golang:1.27.5-alpine AS build
WORKDIR /src
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/admin ./cmd/admin

FROM alpine:3.20
# LibreOffice enables PDF export; DOCX works without it.
RUN apk upgrade --no-cache && apk add --no-cache ca-certificates libreoffice-writer font-dejavu poppler-utils && adduser -D -u 10001 app && \
    mkdir -p /app/uploads && chown app:app /app/uploads
# Initialise an empty profile once, before any application data is present.
# The runtime user can only read it. Each conversion gets a private copy.
RUN soffice --headless --terminate_after_init -env:UserInstallation=file:///opt/lo-empty && \
    test -f /opt/lo-empty/user/registrymodifications.xcu && chmod -R a+rX /opt/lo-empty
ENV PDF_PROFILE_SEED=/opt/lo-empty
WORKDIR /app
# Article images; mount a volume here so they survive container recreation.
ENV UPLOADS_DIR=/app/uploads
COPY --from=build /out/api /out/admin /app/
COPY templates /app/templates
COPY knowledge /app/knowledge
USER app
EXPOSE 8080
ENTRYPOINT ["/app/api"]
