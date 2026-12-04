UNAME_S := $(shell uname -s)

# Docker Desktop (macOS, and on Linux too) runs the daemon in a VM, so the
# backend-dev container never sees /dev/ttyACM* even with privileged + /dev:/dev.
# In that case run the Go backend natively on the host instead.
DOCKER_ENDPOINT := $(shell docker context inspect -f '{{.Endpoints.docker.Host}}' 2>/dev/null)
DOCKER_DESKTOP := $(findstring desktop,$(DOCKER_ENDPOINT))
NATIVE_BACKEND := $(if $(filter Darwin,$(UNAME_S)),1,$(if $(DOCKER_DESKTOP),1,))

# Go is not always on PATH (it lives in /usr/local/go/bin on the bench PC).
GO := $(shell command -v go 2>/dev/null || echo /usr/local/go/bin/go)

# The build first: the images install the dependencies (npm install, go mod
# download), so a new one in package.json or go.mod needs a rebuild -- cached
# when nothing changed. With no internet a changed dependency cannot be
# fetched, so a failed build starts the images already built (`make offline`
# prepares them). -V: node_modules lives in an anonymous volume that would
# otherwise keep the old image's copy across rebuilds.
BUILD_OR_KEEP = || echo "==> Build failed (no internet?): starting the images already built"

.PHONY: up
up:
ifeq ($(NATIVE_BACKEND),1)
	docker compose --profile dev stop backend-dev
	docker compose --profile dev build frontend-dev $(BUILD_OR_KEEP)
	BACKEND_URL=http://host.docker.internal:8080 docker compose --profile dev up -d --wait -V frontend-dev
	cd backend && $(GO) run .
else
	docker compose --profile dev build $(BUILD_OR_KEEP)
	docker compose --profile dev up -V
endif

# Everything ARX needs from the internet, fetched now so it runs at the launch
# site without any: the base images in the local store (a build then resolves
# them without the registry), the dev and hook images, the Go modules for
# run.sh/run.ps1, and the host's frontend node_modules. Then fetch the site's
# map with `make map-tiles`.
.PHONY: offline
offline:
	docker pull node:25.2.1-alpine3.22
	docker pull golang:1.26-alpine3.22
	docker pull golang:1.26-alpine
	docker compose --profile dev --profile test build
	docker run --rm -v "$(CURDIR)/backend:/src" -w /src -v arx-gomod:/go/pkg/mod golang:1.26-alpine go mod download
	cd backend && $(GO) mod download

.PHONY: down
down: 
	docker compose --profile dev down

.PHONY: lint
lint:
	cd frontend && npm run lint:fix

# The map panel's tiles for one site, so the map works there with no internet
# (backend/tiles, gitignored). LAT and LON are required; RADIUS is km, ZOOM a
# range. OSM forbids bulk downloads, and cmd/tiles refuses more than 2000.
#   make map-tiles LAT=39.6 LON=-8.4
.PHONY: map-tiles
map-tiles:
	cd backend && $(GO) run ./cmd/tiles -lat $(LAT) -lon $(LON) $(if $(RADIUS),-radius $(RADIUS)) $(if $(ZOOM),-zoom $(ZOOM))

# The simulator's cortex: the flight firmware's tick compiled to WebAssembly
# from a COMMITTED revision (git archive), with wasi-sdk in Docker. Rebuild it
# after every firmware wire break -- the backend refuses a module whose struct
# sizes differ from its own. FIRMWARE defaults to ../INV2_Firmware, REV to HEAD.
.PHONY: sim-wasm
sim-wasm:
	sim/cortex/build.sh $(FIRMWARE) $(REV)
