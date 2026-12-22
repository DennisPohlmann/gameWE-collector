# gameWE - collector
#   make build | test | vet | package | package-freebsd | package-windows | packages | schema | clean
#
# ARCH picks the CPU (default amd64): package builds the tar.gz for Linux
# (ARCH=amd64|arm64|riscv64), package-freebsd the one for FreeBSD (amd64),
# package-windows the zip for Windows (ARCH=amd64|arm64); packages builds
# all of them.
#
# The version comes from the git tag on HEAD (v1.2.3 -> 1.2.3), otherwise
# from the VERSION file. Override with: make package VERSION=1.2.3-rc1

GO      ?= go
GIT_TAG := $(shell git describe --tags --exact-match --match 'v*' 2>/dev/null)
VERSION ?= $(if $(GIT_TAG),$(patsubst v%,%,$(GIT_TAG)),$(shell cat VERSION))

# Not named GOFLAGS: that is an environment variable read by go itself.
BUILD_FLAGS := -trimpath
LDFLAGS     := -s -w -X gamewe-collector/internal/version.Version=$(VERSION)

ARCH   ?= amd64
# linux; package-freebsd sets freebsd
PKG_OS ?= linux

BUILD_DIR := build/$(PKG_OS)-$(ARCH)
BIN       := $(BUILD_DIR)/gamewe
STAGE     := build/stage-$(PKG_OS)-$(ARCH)
PKG       := gamewe-collector-$(VERSION)-$(PKG_OS)-$(ARCH)
OPT       := opt/gamewe/collector
DIST      := dist
WIN_BIN   := build/windows-$(ARCH)/gamewe.exe
WIN_STAGE := build/stage-windows-$(ARCH)
WIN_PKG   := gamewe-collector-$(VERSION)-windows-$(ARCH)

.PHONY: all build build-windows test vet package package-freebsd package-windows packages clean schema docker version geoip licenses

all: vet test build

build:
	CGO_ENABLED=0 GOOS=$(PKG_OS) GOARCH=$(ARCH) $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $(BIN) ./cmd/gamewe

build-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=$(ARCH) $(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $(WIN_BIN) ./cmd/gamewe

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

# The DB-IP City Lite database shipped in the package and the image at
# /var/lib/gamewe/collector, where the collector also updates it
# (CC BY 4.0, packaging/geoip-NOTICE): downloaded once into geoip-data/,
# delete the file to fetch a newer one. Fetched by a binary for the build
# machine, whatever ARCH is.
GEOIP_DB := geoip-data/dbip-city-lite.mmdb
HOST_BIN := build/host/gamewe

geoip: $(GEOIP_DB)

$(GEOIP_DB):
	$(GO) build $(BUILD_FLAGS) -ldflags '$(LDFLAGS)' -o $(HOST_BIN) ./cmd/gamewe
	install -d geoip-data
	$(HOST_BIN) geoip-update --force -file $@
	install -m 0644 packaging/geoip-NOTICE geoip-data/NOTICE

package: build geoip
	rm -rf $(STAGE)
	umask 022 && install -d $(STAGE)/$(OPT)/bin $(STAGE)/$(OPT)/doc/schema/init \
		$(STAGE)/var/lib/gamewe/collector $(STAGE)/etc/gamewe/collector
	install -m 0755 $(BIN) $(STAGE)/$(OPT)/bin/gamewe
	install -m 0644 $(GEOIP_DB) $(STAGE)/var/lib/gamewe/collector/
	install -m 0644 geoip-data/NOTICE $(STAGE)/$(OPT)/doc/GEOIP-NOTICE
	install -m 0644 THIRD-PARTY-LICENSES.md $(STAGE)/$(OPT)/doc/
	cp -r licenses $(STAGE)/$(OPT)/doc/licenses && chmod -R u=rwX,go=rX $(STAGE)/$(OPT)/doc/licenses
	install -m 0644 README.md CHANGELOG.md LICENSE docs/*.md $(STAGE)/$(OPT)/doc/
	install -m 0644 schema/init/00_create_database.sql $(STAGE)/$(OPT)/doc/schema/init/
	install -m 0755 schema/init/init-db.sh $(STAGE)/$(OPT)/doc/schema/init/
	install -m 0640 config.example.yaml $(STAGE)/etc/gamewe/collector/config.example.yaml
	$(if $(filter linux,$(PKG_OS)),umask 022 && install -d $(STAGE)/etc/systemd/system && \
		install -m 0644 packaging/gamewe-collector.service $(STAGE)/etc/systemd/system/gamewe-collector.service)
	umask 022 && install -d $(STAGE)/$(OPT)/doc/schema/postgres/init
	install -m 0644 schema/postgres/init/00_create_database.sql $(STAGE)/$(OPT)/doc/schema/postgres/init/
	install -m 0755 schema/postgres/init/init-db.sh $(STAGE)/$(OPT)/doc/schema/postgres/init/
	umask 022 && install -d $(STAGE)/$(OPT)/doc/schema/mssql/init
	install -m 0644 schema/mssql/init/00_create_database.sql $(STAGE)/$(OPT)/doc/schema/mssql/init/
	install -m 0755 schema/mssql/init/init-db.sh $(STAGE)/$(OPT)/doc/schema/mssql/init/
	umask 022 && install -d $(STAGE)/$(OPT)/doc/schema/move
	install -m 0755 schema/move/move-db.sh $(STAGE)/$(OPT)/doc/schema/move/
	install -d $(DIST)
	tar --sort=name --owner=0 --group=0 --numeric-owner -C $(STAGE) -czf $(DIST)/$(PKG).tar.gz etc opt var
	cd $(DIST) && sha256sum $(PKG).tar.gz > $(PKG).tar.gz.sha256
	@echo "built $(DIST)/$(PKG).tar.gz"

# FreeBSD: the same tar.gz as for Linux, without the systemd unit.
package-freebsd:
	$(MAKE) package PKG_OS=freebsd

# Every archive a release ships.
packages:
	for a in amd64 arm64 riscv64; do $(MAKE) package ARCH=$$a || exit; done
	$(MAKE) package-freebsd ARCH=amd64
	for a in amd64 arm64; do $(MAKE) package-windows ARCH=$$a || exit; done

# The zip for Windows (docs/INSTALLATION.md, Windows): gamewe.exe, the docs
# and the config example in one folder, the GeoIP database in its data\
# (copied to %ProgramData%\gameWE\collector\data).
package-windows: build-windows geoip
	rm -rf $(WIN_STAGE)
	install -d $(WIN_STAGE)/$(WIN_PKG)/data $(WIN_STAGE)/$(WIN_PKG)/doc/schema
	install -m 0755 $(WIN_BIN) $(WIN_STAGE)/$(WIN_PKG)/
	install -m 0644 config.example.yaml $(WIN_STAGE)/$(WIN_PKG)/
	install -m 0644 $(GEOIP_DB) $(WIN_STAGE)/$(WIN_PKG)/data/
	install -m 0644 geoip-data/NOTICE $(WIN_STAGE)/$(WIN_PKG)/doc/GEOIP-NOTICE
	install -m 0644 README.md CHANGELOG.md LICENSE THIRD-PARTY-LICENSES.md docs/*.md $(WIN_STAGE)/$(WIN_PKG)/doc/
	cp -r licenses $(WIN_STAGE)/$(WIN_PKG)/doc/licenses
	cp -r schema/init schema/postgres schema/mssql $(WIN_STAGE)/$(WIN_PKG)/doc/schema/
	install -d $(DIST)
	rm -f $(DIST)/$(WIN_PKG).zip
	cd $(WIN_STAGE) && zip -qrX ../../$(DIST)/$(WIN_PKG).zip $(WIN_PKG)
	cd $(DIST) && sha256sum $(WIN_PKG).zip > $(WIN_PKG).zip.sha256
	@echo "built $(DIST)/$(WIN_PKG).zip"

version:
	@echo $(VERSION)

IMAGE ?= gamewe-collector
docker: geoip
	docker build --build-arg VERSION=$(VERSION) -t $(IMAGE):$(VERSION) .

# Generate the PostgreSQL files (internal/schema/postgres/) and from them the
# SQL Server files (internal/schema/mssql/) from the MariaDB
# ones (internal/schema/mysql/). All are compiled into the binary; the
# package ships only the init scripts (schema/init/: database and users).
schema:
	$(GO) run ./tools/schemagen

# License texts of the Go modules (licenses/, with modules.json) from the
# module cache; run after a dependency change, then update
# THIRD-PARTY-LICENSES.md (the license test in cmd/gamewe checks both).
licenses:
	$(GO) run ./tools/licensegen

clean:
	rm -rf build $(DIST)
