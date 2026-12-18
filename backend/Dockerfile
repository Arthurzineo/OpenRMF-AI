FROM golang:1.27.5-alpine AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=0.1.0-beta.4
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w -X main.version=${VERSION}" -o /out/api ./cmd/api \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w -X main.version=${VERSION}" -o /out/migrate ./cmd/migrate \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o /out/platform_bootstrap ./cmd/platform_bootstrap \
    && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o /out/invitation_worker ./cmd/invitation_worker

# Writable uploads dir staged in the build image so its ownership can be
# carried into the distroless stage (which has no shell to mkdir/chown).
RUN mkdir -p /data/uploads

FROM gcr.io/distroless/static:nonroot

WORKDIR /

COPY --from=build /out/api /api
COPY --from=build /out/migrate /migrate
COPY --from=build /out/platform_bootstrap /platform_bootstrap
COPY --from=build /out/invitation_worker /invitation_worker
COPY --from=build /src/migrations /migrations
# Owned by the distroless nonroot user (uid 65532) so the app can write uploads.
COPY --from=build --chown=65532:65532 /data /data

# Container writes uploads here; back this path with a volume for persistence.
ENV UPLOAD_DIR=/data/uploads

EXPOSE 8080
ENTRYPOINT ["/api"]
