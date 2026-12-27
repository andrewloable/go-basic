# Build Instructions

Run all commands from the root of the repository.

## Prerequisites

- Go 1.24 or later
- On Linux, the packages in the README section "Platform Dependencies"

## Build

```sh
go build -o go-basic .
./go-basic transpile examples/hello.bas
```

## Install

Puts `go-basic` into the `bin` directory of your Go installation (`GOBIN`, or `GOPATH/bin`):

```sh
go install .
```

## Test

```sh
go test ./...
```

The integration tests build and run many generated programs, so they take much longer than the other packages.

## Code Coverage

```sh
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## Vet and Format

```sh
go vet ./...
gofmt -l .
```

`gofmt -l .` lists the files that are not formatted; `gofmt -w .` formats them.

## Clean

```sh
rm -f go-basic coverage.out
```
