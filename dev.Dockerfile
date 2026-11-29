FROM golang:1.27.1-alpine

RUN go install github.com/air-verse/air@v1.67.4 # pinned: bump deliberately, newer airs may require a newer Go

WORKDIR /app

COPY go.mod .
COPY go.sum .

RUN go mod download

COPY . .
