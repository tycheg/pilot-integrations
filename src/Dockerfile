# The integration service image (the context is src): docker build -t fareline-integrations src
FROM golang:1.27.4 AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /fareline-integrations .

FROM gcr.io/distroless/static-debian13
COPY --from=build /fareline-integrations /fareline-integrations
EXPOSE 8090
ENTRYPOINT ["/fareline-integrations"]
