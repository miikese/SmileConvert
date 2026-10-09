FROM golang:1.26.8-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -o /smartconvert ./cmd/smartconvert
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /smartconvert /app/smartconvert
USER 65532:65532
EXPOSE 8090
HEALTHCHECK --interval=30s --timeout=5s CMD ["/app/smartconvert", "health-check"]
ENTRYPOINT ["/app/smartconvert"]
