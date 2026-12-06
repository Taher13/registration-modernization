FROM golang:1.23.12-bookworm AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/mock-services .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/mock-services /mock-services
HEALTHCHECK --interval=2s --timeout=2s --retries=30 CMD ["/mock-services", "healthcheck"]
ENTRYPOINT ["/mock-services"]
