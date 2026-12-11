FROM golang:1.27.4-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/e2e-seed ./infra/test/e2e-seed

FROM alpine:3.21
COPY --from=builder /out/e2e-seed /usr/local/bin/e2e-seed
ENTRYPOINT ["/usr/local/bin/e2e-seed"]
