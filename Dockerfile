FROM golang AS build

COPY main.go go.mod go.sum /replay-proccessor/

RUN cd /replay-proccessor && \ 
	go mod download && \ 
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o replay-proccessor -ldflags="-extldflags=-static"

FROM scratch
COPY --from=build /replay-proccessor/replay-proccessor .
COPY --from=build /etc/ssl/certs/ /etc/ssl/certs/

ENTRYPOINT ["./replay-proccessor"]