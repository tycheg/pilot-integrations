# The integration service image (the context is src): docker build -t taxi-integrations src
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /taxi-integrations .

FROM gcr.io/distroless/static-debian13
COPY --from=build /taxi-integrations /taxi-integrations
EXPOSE 8090
ENTRYPOINT ["/taxi-integrations"]
