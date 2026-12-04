#!/bin/sh
# Run ARX on Linux or macOS with nothing but Docker installed. Ctrl+C stops it.
#
#   ./run.sh          (on a Mac you can also double-click run.command)
#
# The same idea as run.ps1 on Windows: Docker Desktop (macOS, and Linux if you
# use it) cannot pass the USB serial port into a container, so the backend is
# compiled by Docker for this machine and runs on it directly, where it can
# open the board; the frontend runs in its compose container and reaches the
# backend through host.docker.internal. No Go, Node or make needed.
set -eu
root=$(cd "$(dirname "$0")" && pwd)
cd "$root"

say() { printf '\n==> %s\n' "$*"; }
die() { printf '\nERROR: %s\n' "$*" >&2; exit 1; }

command -v docker >/dev/null 2>&1 || die "Docker is not installed. Install Docker Desktop (macOS) or Docker Engine (Linux), then run this again."
docker info >/dev/null 2>&1 || die "Docker is installed but not running. Start Docker Desktop (or 'sudo systemctl start docker' on Linux) and run this again."

os=$(uname -s | tr '[:upper:]' '[:lower:]')        # linux or darwin
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) die "This computer's processor ($(uname -m)) is not supported." ;;
esac

# The board's serial port: on Linux the user must be allowed to open it.
if [ "$os" = linux ] && ! id -nG | grep -qwE 'dialout|uucp'; then
  echo "Note: your user is not in the 'dialout' group, so ARX may not be able to open the board."
  echo "      Fix it once with:  sudo usermod -aG dialout \$USER   (then log out and in again)"
fi

# A backend left in a container (make up) would hold port 8080.
docker compose --profile dev stop backend-dev >/dev/null 2>&1 || true

say "Building the backend for $os/$arch (the first time takes a few minutes)"
# Built as the container's root (the module cache volume is root's), then the
# binary handed back to you, so nothing in the folder ends up owned by root.
docker run --rm \
  -v "$root/backend:/src" -w /src \
  -v arx-gomod:/go/pkg/mod \
  -e GOOS="$os" -e GOARCH="$arch" -e CGO_ENABLED=0 \
  golang:1.26-alpine sh -c "go build -o bin/arx . && chown -R $(id -u):$(id -g) bin" ||
  { [ -x bin/arx ] || die "The backend did not build. The first start needs the internet."
    echo "The build failed (no internet?): starting the backend built last time."; }

say "Starting the page (http://localhost:3000)"
# With no internet a changed dependency cannot be fetched: keep the image built last time.
docker compose --profile dev build frontend-dev ||
  echo "The build failed (no internet?): starting the page built last time."
BACKEND_URL=http://host.docker.internal:8080 \
  docker compose --profile dev up -d -V --wait frontend-dev

stop() {
  say "Stopping"
  docker compose --profile dev stop frontend-dev >/dev/null 2>&1 || true
}
trap stop EXIT INT TERM

say "ARX is running at http://localhost:3000   (Ctrl+C here to stop it)"
( sleep 2
  if [ "$os" = darwin ]; then open http://localhost:3000
  elif command -v xdg-open >/dev/null 2>&1; then xdg-open http://localhost:3000 >/dev/null 2>&1
  fi ) &

# Working directory matters: recordings go to backend/log.
cd "$root/backend"
./bin/arx
