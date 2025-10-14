
FROM golang:1.25.0-alpine AS builder


RUN apk add --no-cache git ca-certificates tzdata


WORKDIR /build


COPY go.mod go.sum ./
RUN go mod download


COPY . .


RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -ldflags '-w -s' -o qqbot ./cmd/main.go


FROM alpine:latest


RUN apk --no-cache add ca-certificates tzdata


ENV TZ=Asia/Shanghai

WORKDIR /app


COPY --from=builder /build/qqbot .


RUN mkdir -p /app/data /app/config /app/logs


# EXPOSE 8080

CMD ["./qqbot"]