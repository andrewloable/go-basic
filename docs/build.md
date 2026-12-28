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

## Release

The constant `version` in `main.go` is the version of the release. Change it before you set the git tag of the same name. The binaries need no C compiler:

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/go-basic-linux-amd64 .
```

## Test

```sh
go test ./...
```

The integration tests build and run many generated programs, so they take much longer than the other packages.

### Tests with real devices

Tests with a real window, keyboard and sound card are skipped unless `GOBASIC_DEVICE_TESTS` is `1`. CI runs them for every tag that starts with `v`:

```sh
GOBASIC_DEVICE_TESTS=1 go test -p 1 -run 'TestWindow|TestGorilla|TestSound|TestProgramWithDevices' . ./internal/integration
```

On Linux they need `xvfb`, `xdotool`, `openbox`, `imagemagick`, `pulseaudio`, `pulseaudio-utils` and `libasound2-plugins`. The other systems run only `TestProgramWithDevices`, which opens a window for a moment, and `TestSoundSpeed`.

The window tests compare the window with the pictures in `testdata/window`. After a wanted change, take them again and look at every changed picture:

```sh
GOBASIC_DEVICE_TESTS=1 go test -run 'TestWindow|TestGorilla' ./internal/integration -args -update-pictures
```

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
