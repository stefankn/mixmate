# Run `just` to see all commands.

wails := "go run github.com/wailsapp/wails/v2/cmd/wails@v2.17.5"
python := "tools/reference/.venv/bin/python"
tracks := "testdata/tracks"

# show all commands
default:
    @just --list --unsorted

# download the models and ONNX Runtime (needed once)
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

# make a zip file of the app for this computer in dist/
[group('app')]
package:
    go run ./tools/package

# tag a version and push it, so GitHub makes a draft release, e.g. just release 0.1.0
[group('app')]
release version:
    #!/usr/bin/env bash
    set -euo pipefail
    die() { echo "release: $*" >&2; exit 1; }

    version={{ quote(version) }}
    version="${version#v}"
    [[ "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || die "'$version' is not a version like 0.1.0"
    tag="v$version"

    [[ "$(git rev-parse --abbrev-ref HEAD)" == main ]] || die "switch to main first"
    [[ -z "$(git status --porcelain)" ]] || die "there are uncommitted changes; commit them first"
    git fetch --quiet --tags origin main
    [[ "$(git rev-parse HEAD)" == "$(git rev-parse origin/main)" ]] || die "main differs from GitHub; push or pull first"
    ! git rev-parse -q --verify "refs/tags/$tag" > /dev/null || die "$tag already exists"
    secrets=$(gh secret list --json name --jq '.[].name')
    for name in MACOS_SIGN_P12 MACOS_SIGN_PASSWORD MACOS_NOTARY_KEY MACOS_NOTARY_KEY_ID MACOS_NOTARY_ISSUER_ID; do
        grep -qx "$name" <<< "$secrets" || die "the GitHub secret $name is missing; see CLAUDE.md"
    done
    just test

    read -r -p "Tag $(git rev-parse --short HEAD) as $tag and push it? [y/N] " answer
    [[ "$answer" == [yY] ]] || die "cancelled; nothing was tagged"
    git tag -a "$tag" -m "Mixmate $version"
    git push origin "$tag"
    echo "GitHub is building $tag: https://github.com/stefankn/mixmate/actions"
    echo "The draft appears at https://github.com/stefankn/mixmate/releases"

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

# plan a mix of whole songs, e.g. just plan <folder> 60
[group('matching')]
plan folder=tracks minutes="60":
    go run ./cmd/analyze -plan {{ quote(minutes) }} {{ quote(folder) }}

# plan a megamix with a part of each song, e.g. just megamix <folder> 60 90
[group('matching')]
megamix folder=tracks minutes="60" seconds="90":
    go run ./cmd/analyze -plan {{ quote(minutes) }} -megamix -part {{ quote(seconds) }} {{ quote(folder) }}

# print where each track has vocals, and how often that is right for songs with stems
[group('matching')]
vocals folder=tracks:
    go run ./cmd/analyze -vocals {{ quote(folder) }}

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
