FROM golang:1.24-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /inventory-api .

FROM alpine:3.22
RUN apk add --no-cache ca-certificates
COPY --from=build /inventory-api /usr/local/bin/inventory-api
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["inventory-api"]
