FROM golang:1.27 AS builder
ARG VERSION
RUN test -n "$VERSION"
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ENV CGO_ENABLED=0
RUN go build -ldflags="-X main.Version=$VERSION" -o url-shortner cmd/main.go

FROM gcr.io/distroless/static-debian13
COPY --from=builder /app/url-shortner /app/url-shortner
ENTRYPOINT ["/app/url-shortner"]
