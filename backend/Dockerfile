FROM golang:1.26-alpine AS source
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api

FROM source AS build-seed
RUN CGO_ENABLED=0 go build -trimpath -o /seed ./cmd/seed

FROM alpine:3.23 AS seed
COPY --from=build-seed /seed /usr/local/bin/seed
USER 10001
ENTRYPOINT ["seed"]

FROM alpine:3.23 AS api
COPY --from=build /api /usr/local/bin/api
USER 10001
EXPOSE 8080
ENTRYPOINT ["api"]
