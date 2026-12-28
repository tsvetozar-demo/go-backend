# Protocol description

Details on the communication protocol `websocket-protocol.md`.

Run `react-frontend` to connect to the backend and view as a spectator the game of life progress.

# Running

## From local computer

You need to have `Go` installed

```sh
cd /path-to-project/go-backend
go run .
```

## Tests
I've added a few tests to make sure bits and update frames with deltas are corretly produced.

Run tests with:
```sh
go test ./...
```

## Docker

If you don't have `Go` installed, you can use docker, which will create and run an isolated container and environment (nothing will be installed on your computer you can remove the container any time).

The docker image is based on `golang:1.24-alpine`
It exposes port 3003 (the same one if you run the backend locally).

```sh
# running from docker-componse.yml
docker composer up --build
```
