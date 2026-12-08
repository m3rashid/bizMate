FROM golang:1.27.4-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
# build the goose CLI in its own module context (the @version form) so its
# optional database drivers resolve from goose's requirements, not ours
RUN go install github.com/pressly/goose/v3/cmd/goose@$(go list -m -f '{{.Version}}' github.com/pressly/goose/v3)

FROM alpine:3.21
COPY --from=builder /go/bin/goose /usr/local/bin/goose
ENTRYPOINT ["goose"]
