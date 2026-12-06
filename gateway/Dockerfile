FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /gateway ./cmd/gateway

FROM alpine:3.20
RUN adduser -D -u 10001 waf
WORKDIR /app
COPY --from=build /gateway /app/gateway
COPY rules.yaml /app/rules.yaml
USER waf
EXPOSE 8080 9090
CMD ["/app/gateway"]
