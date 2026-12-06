FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY handlers ./handlers
COPY metrics ./metrics
COPY models ./models
COPY services ./services
COPY utils ./utils
RUN CGO_ENABLED=0 go build -trimpath -o /go-microservice .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates
COPY --from=build /go-microservice /usr/local/bin/go-microservice
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/go-microservice"]
