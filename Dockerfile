# Build stage
FROM golang:1.24-alpine AS builder

# Отримуємо архітектуру як аргумент (amd64 або arm64)
ARG TARGETARCH
ENV GOARCH=${TARGETARCH:-amd64}
ENV GOOS=linux
ENV CGO_ENABLED=0

# Встановлюємо робочу директорію
WORKDIR /app

# Копіюємо файли модулів
COPY go.mod ./
# COPY go.sum ./ (розкоментувати, коли з'являться зовнішні залежності)

# Завантажуємо залежності
RUN go mod download

# Копіюємо вихідний код
COPY . .

# Збираємо статичний бінарник під вибрану архітектуру
RUN go build -o /bin/s32p ./cmd/s32p

# Final stage
FROM alpine:latest

# Встановлюємо залежності для ZFS та FUSE, як вимагає архітектура
RUN apk --no-cache add ca-certificates zfs fuse

WORKDIR /app

# Створюємо директорії для бази даних та сокетів
RUN mkdir -p /var/lib/s32p /var/run

# Копіюємо зібраний бінарник
COPY --from=builder /bin/s32p /app/s32p

# Відкриваємо порти (наприклад: 9000 для S3 API, 4001 для libp2p)
EXPOSE 9000 4001

# Запуск
ENTRYPOINT ["/app/s32p"]
