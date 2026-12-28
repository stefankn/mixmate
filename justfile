# Run `just` to see all commands.

wails := "go run github.com/wailsapp/wails/v2/cmd/wails@v2.17.5"
python := "tools/reference/.venv/bin/python"
tracks := "testdata/tracks"

# show all commands
default:
    @just --list --unsorted

# download the model and ONNX Runtime (needed once)
[group('app')]
setup:
    go run ./tools/fetch

# build build/bin/Mixmate.app
[group('app')]
build:
    {{ wails }} build -skipbindings

# build the app and open it (quit Mixmate first)
[group('app')]
[macos]
run: build
    open build/bin/Mixmate.app

# check the code and run all tests
[group('code')]
test:
    go vet ./...
    go test ./...

# format the Go code
[group('code')]
format:
    gofmt -w *.go cmd internal tools

# rebuild frontend/style.css (build does this too)
[group('code')]
css:
    go run ./tools/css

# rebuild frontend/icons.js after adding an icon
[group('code')]
icons:
    go run ./tools/icons

# rebuild the app icons after changing frontend/logo.svg
[group('code')]
logo:
    go run ./tools/logo

# print the top 10 matches for each track in a folder
[group('matching')]
analyze folder=tracks:
    go run ./cmd/analyze {{ quote(folder) }}

# print how high the known good pairs rank
[group('matching')]
pairs folder=tracks:
    go run ./cmd/analyze -pairs testdata/pairs.txt {{ quote(folder) }}

# make a blind listening test in .mixmate/
[group('matching')]
listen folder count="20":
    go run ./cmd/analyze -listen {{ quote(count) }} -pairs testdata/pairs.txt {{ quote(folder) }}

# install Essentia for the reference values (needs uv)
[group('reference')]
reference-setup:
    uv venv --python 3.14 tools/reference/.venv
    uv pip install --python {{ python }} -r tools/reference/requirements.txt

# calculate the reference values with Essentia
[group('reference')]
reference:
    {{ python }} tools/reference/reference.py
    {{ python }} tools/reference/features.py
