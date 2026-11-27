FROM golang:1.23-alpine AS builder

WORKDIR /app

COPY go.mod ./
COPY . .

RUN go mod tidy && go test ./... && CGO_ENABLED=0 GOOS=linux go build -o /server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /
COPY --from=builder /server /server

ENV PORT=8080
ENV STORAGE_DRIVER=firestore

EXPOSE 8080
USER nonroot:nonroot
ENTRYPOINT ["/server"]
