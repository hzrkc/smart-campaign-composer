FROM golang:1.26-alpine AS source
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

FROM source AS build
RUN CGO_ENABLED=0 go build -trimpath -o /api ./cmd/api

FROM source AS build-seed
RUN CGO_ENABLED=0 go build -trimpath -o /seed ./cmd/seed

FROM source AS build-provider
RUN CGO_ENABLED=0 go build -trimpath -o /mock-provider ./cmd/mockprovider

FROM source AS build-worker
RUN CGO_ENABLED=0 go build -trimpath -o /worker ./cmd/worker

FROM alpine:3.23 AS worker
COPY --from=build-worker /worker /usr/local/bin/worker
USER 10001
ENTRYPOINT ["worker"]

FROM alpine:3.23 AS mock-provider
COPY --from=build-provider /mock-provider /usr/local/bin/mock-provider
USER 10001
EXPOSE 8080
ENTRYPOINT ["mock-provider"]

FROM alpine:3.23 AS seed
COPY --from=build-seed /seed /usr/local/bin/seed
USER 10001
ENTRYPOINT ["seed"]

FROM alpine:3.23 AS api
COPY --from=build /api /usr/local/bin/api
USER 10001
EXPOSE 8080
ENTRYPOINT ["api"]
