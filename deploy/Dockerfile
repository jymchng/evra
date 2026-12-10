# Multi-stage build for the EVRA server.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION}" \
    -o /out/evra ./cmd/evra

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/evra /usr/local/bin/evra
USER nonroot:nonroot
EXPOSE 8080
ENV EVRA_API_ADDR=:8080 \
    EVRA_DATA_DIR=/data
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/evra"]
CMD ["server"]
