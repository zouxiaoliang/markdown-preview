# Build for the current OS and architecture.
build:
    make build

# Run the Go test suite.
test:
    make test

# Cross-compile for Windows, Linux, and macOS.
release:
    make release

windows:
    make windows

linux:
    make linux

macos:
    make macos

# Build one target, such as windows-amd64 or darwin-arm64.
target platform:
    make -- {{quote(platform)}}

clean:
    make clean
