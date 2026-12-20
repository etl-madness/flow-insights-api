FROM golang:1.26 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/flow-insights-api ./cmd/flow-insights-api

FROM scratch
COPY --from=build /out/flow-insights-api /flow-insights-api
EXPOSE 8081
ENTRYPOINT ["/flow-insights-api"]
