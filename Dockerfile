FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
COPY *.go ./
COPY web ./web
RUN go mod tidy && go build -o /out/installment-go .

FROM alpine:3.20

WORKDIR /app
RUN apk add --no-cache tesseract-ocr tesseract-ocr-data-rus tesseract-ocr-data-eng
COPY --from=build /out/installment-go /app/installment-go
EXPOSE 8080
ENV ADDR=:8080
ENV INSTALLMENT_DATA=/app/data/store.json
CMD ["/app/installment-go"]
