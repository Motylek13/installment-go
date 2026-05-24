FROM golang:1.24-alpine AS build

RUN apk add --no-cache ca-certificates git

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/installment-go .

FROM alpine:3.20

RUN apk add --no-cache ca-certificates tzdata \
  && addgroup -S app && adduser -S app -G app

WORKDIR /app
COPY --from=build /out/installment-go /app/installment-go
RUN chown -R app:app /app

USER app
EXPOSE 8080
ENV ADDR=:8080
ENV INSTALLMENT_DATA=/app/data/store.json
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/health/ready || wget -qO- http://127.0.0.1:8080/health || exit 1
CMD ["/app/installment-go"]
