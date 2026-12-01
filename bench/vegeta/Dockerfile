FROM golang:1.26-alpine AS build
ARG VEGETA_VERSION=12.13.0
RUN CGO_ENABLED=0 go install github.com/tsenart/vegeta/v12@v${VEGETA_VERSION}

FROM alpine:3
RUN addgroup -S vegeta && adduser -S -G vegeta vegeta
COPY --from=build /go/bin/vegeta /usr/local/bin/vegeta
USER vegeta
WORKDIR /results
