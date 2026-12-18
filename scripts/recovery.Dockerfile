# Only for the disposable, network-isolated recovery rehearsal.
FROM golang:1.27.5-alpine AS tools
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -o /out/migrate ./cmd/migrate && \
    CGO_ENABLED=0 go build -o /out/recoverycheck ./cmd/recoverycheck

FROM postgres:16
COPY --from=tools /out/ /usr/local/bin/
COPY migrations /migrations/
