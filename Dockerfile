FROM golang:1.25 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal

RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -trimpath -tags timetzdata -ldflags="-s -w" -o /out/bot ./cmd/bot

FROM scratch

COPY --from=builder /out/bot /bot
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

ENV HTTP_LISTEN_ADDR=:8080
EXPOSE 8080

ENTRYPOINT ["/bot"]
