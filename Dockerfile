# noah as a service: `noah serve` behind your reverse proxy (Dokploy/Traefik gives it TLS).
FROM golang:1.26 AS build
ARG VERSION=dev
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=${VERSION}" -o /noah ./cmd/noah
RUN mkdir /data

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /noah /noah
# Owned by the non-root user, so a new volume mounted here is writable.
COPY --from=build --chown=65532:65532 /data /data
# The database lives in the /data volume. NOAH_TOKEN is required and is never baked into the image.
ENV NOAH_DB=/data/noah.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/noah"]
CMD ["serve", "-addr", ":8080"]
