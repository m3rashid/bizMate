FROM golang:1.27.4-alpine

RUN go install github.com/air-verse/air@v1.67.4 # pinned: bump deliberately, newer airs may require a newer Go
# thumbnail worker dependencies (pdf first page, video frame)
RUN apk add --no-cache ffmpeg poppler-utils

WORKDIR /app

COPY go.mod .
COPY go.sum .

RUN go mod download

COPY . .
