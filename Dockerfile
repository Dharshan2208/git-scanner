FROM golang:1.25-alpine AS builder

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/git-scanner .

FROM alpine:3.21

RUN apk add --no-cache ca-certificates git openssh-client \
    && adduser -D -u 10001 scanner

COPY --from=builder /out/git-scanner /usr/local/bin/git-scanner

USER scanner
WORKDIR /workspace
ENTRYPOINT ["git-scanner"]
