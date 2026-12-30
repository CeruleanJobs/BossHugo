# Upstream releases and the public patch sets are pinned by commit.
VERSION := 0.173.1-cerulean.1
DATE := 2026-12-24T19:49:00Z
HUGO := 854946429e619704f4af9292bdd5557e05ee7c60
BASE := 355f32f6f6e1b2fe6d24f81940c00379050014cd
ENGINE := b3d7705323de093da5d2cb6c63b8a0fb907fccb0
COMPILER := 9545e8a2cfe29f441da95810979acf7a37be421a
DEPLOY_BASE := 80038c0a748e989a428468055c4cb0baa8ba5b81
DEPLOY := 73475b59a78378e4390c292aaa18a70583aa0edb
PLATFORMS := darwin-arm64 linux-amd64 linux-arm64
LD := -s -w -X github.com/gohugoio/hugo/common/hugo.vendorInfo=CeruleanJobs/$(VERSION) -X github.com/gohugoio/hugo/common/hugo.buildDate=$(DATE)
export GOTOOLCHAIN := go1.27.5
export CGO_ENABLED := 0
export GOWORK := off

.PHONY: all prepare test package $(PLATFORMS)
all: test package

# Always build from a fresh checkout. Do not apply an overlay twice.
prepare:
	mkdir build
	git init -q build/upstream
	git -C build/upstream fetch --no-tags --depth=1 https://github.com/gohugoio/hugo.git $(HUGO)
	git -C build/upstream fetch --no-tags --depth=1 https://github.com/jpg/hugo.git $(BASE) $(ENGINE) $(DEPLOY_BASE) $(DEPLOY)
	git init -q build/rocketwind
	git -C build/rocketwind fetch --no-tags --depth=1 https://github.com/jpg/rocketwind.git $(COMPILER)
	git -C build/upstream archive --prefix=src/ -o ../hugo.tar $(HUGO)
	git -C build/rocketwind archive --prefix=compiler/ -o ../rocketwind.tar $(COMPILER)
	cd build && tar -xf hugo.tar && tar -xf rocketwind.tar
	# Keep the release's Chroma and worker pool. The deployment prototype uses errgroup on its base.
	git -C build/upstream diff $(BASE) $(ENGINE) -- . ':!go.mod' ':!go.sum' > build/engine.patch
	git -C build/upstream diff -U1 $(DEPLOY_BASE) $(DEPLOY) -- deploy ':!deploy/BENCHMARK.md' > build/deploy.patch
	git apply --directory=build/src build/engine.patch
	# Hugo 0.173 changed an import beside one of the deployment changes, so match on one line of context.
	git apply -C1 --directory=build/src build/deploy.patch
	git apply --directory=build/src patches/shared-listing.patch
	test -s build/src/deploy/compression_cache.go && test -s build/src/resources/resource_transformers/cssjs/rocketwind.go
	cd build/src && go mod edit -require=github.com/andybalholm/brotli@v1.2.6 -require=github.com/andreyvit/rocketwind@v0.1.0 -replace=github.com/andreyvit/rocketwind=../compiler

test: prepare
	cd build/src && go test -mod=readonly -tags withdeploy,withrocketwind ./minifiers ./common/hexec ./resources/resource_transformers/cssjs ./deploy ./deploy/deployconfig

$(PLATFORMS): prepare
	mkdir -p build/bin/$@
	cd build/src && GOOS=$(word 1,$(subst -, ,$@)) GOARCH=$(word 2,$(subst -, ,$@)) go build -trimpath -buildvcs=false -mod=readonly -tags withdeploy,withrocketwind -pgo=../../render.pprof -ldflags "$(LD)" -o ../bin/$@/hugo .

package: $(PLATFORMS)
	cd build/src && cp "$$(go list -mod=readonly -m -f '{{.Dir}}' github.com/andybalholm/brotli)/LICENSE" ../LICENSE-Brotli
	go run archive.go build $(VERSION) $(PLATFORMS)

# Isolated experiment. Never applied to release sources or archives.
.PHONY: incremental
incremental: build/inc/go.mod
	cd incremental && go build -mod=readonly -trimpath -o ../build/replay ./cmd/replay
	cd build/inc && go build -trimpath -buildvcs=false -mod=readonly -tags withrocketwind -pgo=../../render.pprof -ldflags "-s -w -X github.com/gohugoio/hugo/common/hugo.vendorInfo=BossHugo/incremental -X github.com/gohugoio/hugo/common/hugo.buildDate=$(DATE)" -o ../hugo-incremental .
	cd incremental && TEST_INCREMENTAL_HUGO="$(CURDIR)/build/hugo-incremental" go test -mod=readonly -count=1 ./...

build/inc/go.mod: patches/incremental.patch
	test -d build/src || $(MAKE) prepare
	test ! -d build/inc
	cp -R build/src build/inc
	git apply --directory=build/inc patches/incremental.patch
	cd build/inc && go mod edit -require=github.com/CeruleanJobs/BossHugo/incremental@v0.0.0 -replace=github.com/CeruleanJobs/BossHugo/incremental=../../incremental
