FROM golang:1.27.4-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /out/seed ./infra/seed

FROM alpine:3.21
COPY --from=builder /out/seed /usr/local/bin/seed
ENTRYPOINT ["/usr/local/bin/seed"]
