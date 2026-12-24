FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=secret,id=ca,target=/etc/ssl/certs/ca-certificates.crt go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /bin/deskpilot ./cmd/api && \
    CGO_ENABLED=0 go build -o /bin/simulator ./starter && \
    CGO_ENABLED=0 go build -o /bin/replay ./cmd/replay

FROM alpine:3.23
WORKDIR /app
COPY --from=build /bin/deskpilot /bin/simulator /bin/replay /
COPY starter/inbox.json starter/inbox.json
RUN chown nobody /app
USER nobody
CMD ["/deskpilot"]
