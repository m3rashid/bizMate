FROM golang:1.24-alpine

RUN go install github.com/air-verse/air@v1.62.0 # pinned: air >= v1.63 requires go >= 1.25

WORKDIR /app

COPY go.mod .
COPY go.sum .

RUN go mod download

COPY . .
