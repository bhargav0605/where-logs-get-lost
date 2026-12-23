FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /shop-api .

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /shop-api /shop-api
EXPOSE 8080
ENTRYPOINT ["/shop-api"]
