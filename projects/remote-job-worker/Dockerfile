# แม่แบบ image ของ Job ภายนอก: build static binary แล้วรันบน distroless (ไม่มี shell, ผู้ใช้ non-root)
# ค่าตั้งทั้งหมดมาจาก environment variable ดู README.md — image เดียวกันใช้ได้ทุกเซิร์ฟเวอร์
FROM golang:1.26-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /job-worker ./cmd/worker

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /job-worker /job-worker
ENTRYPOINT ["/job-worker"]
