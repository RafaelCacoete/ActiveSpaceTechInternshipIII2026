#!/bin/sh
# Builds backend/sim/cortex.wasm from a COMMITTED firmware revision.
#
#   sim/cortex/build.sh [FIRMWARE_DIR] [REV]      defaults: ../INV2_Firmware HEAD
#
# The sources come out of git (git archive), never the working tree: a
# half-edited firmware must not end up in the simulator, and the revision
# baked into the module is then the exact one it was built from. Compiled with
# wasi-sdk in Docker, so nothing is installed on the host; the module is pure
# WebAssembly and the Go backend runs it with wazero, so ARX itself still
# builds with CGO_ENABLED=0 (run.ps1).
set -eu
here=$(cd "$(dirname "$0")" && pwd)
arx=$(cd "$here/../.." && pwd)
fw=$(cd "${1:-$arx/../INV2_Firmware}" && pwd)
rev=$(git -C "$fw" rev-parse --short "${2:-HEAD}")

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
git -C "$fw" archive "$rev" lib/comms lib/CRC src/cortex/include src/cortex/src | tar -x -C "$work"
cp "$here/shim.cpp" "$work/"

units="tick state_machine dispatcher reconciler aggregator health routing pressure downlink schedule link"
srcs="shim.cpp lib/comms/comms.cpp lib/CRC/CRC.cpp"
for u in $units; do srcs="$srcs src/cortex/src/$u.cpp"; done

docker run --rm -u "$(id -u):$(id -g)" -v "$work:/w" -w /w ghcr.io/webassembly/wasi-sdk:wasi-sdk-25 \
  /opt/wasi-sdk/bin/clang++ --target=wasm32-wasip1 -mexec-model=reactor \
    -std=c++17 -O2 -fno-exceptions -fno-rtti \
    -DFIRMWARE_REV="\"$rev\"" \
    -I lib/comms -I lib/CRC -I src/cortex/include \
    -Wl,--strip-all \
    -o cortex.wasm $srcs

cp "$work/cortex.wasm" "$arx/backend/sim/cortex.wasm"
echo "$rev" > "$arx/backend/sim/cortex.rev"
echo "backend/sim/cortex.wasm built from firmware $rev ($(wc -c < "$arx/backend/sim/cortex.wasm") bytes)"
