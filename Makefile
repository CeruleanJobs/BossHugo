# Upstream releases and the public patch sets are pinned by commit.
VERSION := 0.172.4-cerulean.3
DATE := 2026-12-20T06:32:00Z
HUGO := b4adbf220adc65d60aad30d633a4e1d5e525f4b2
BASE := 355f32f6f6e1b2fe6d24f81940c00379050014cd
CACHE := 972dd3ef8cebb6cac93d08a961e183cfcce8b258
ENGINE := b3d7705323de093da5d2cb6c63b8a0fb907fccb0
COMPILER := 9545e8a2cfe29f441da95810979acf7a37be421a
DEPLOY_BASE := 80038c0a748e989a428468055c4cb0baa8ba5b81
DEPLOY := 73475b59a78378e4390c292aaa18a70583aa0edb
PLATFORMS := darwin-arm64 linux-amd64 linux-arm64
LD := -s -w -X github.com/gohugoio/hugo/common/hugo.vendorInfo=CeruleanJobs/$(VERSION) -X github.com/gohugoio/hugo/common/hugo.buildDate=$(DATE)
export GOTOOLCHAIN := go1.27.4
export CGO_ENABLED := 0
export GOWORK := off

.PHONY: all prepare test package $(PLATFORMS)
all: test package

# Always build from a fresh checkout. Do not apply an overlay twice.
prepare:
	mkdir build
	git init -q build/upstream
	git -C build/upstream fetch --no-tags --depth=1 https://github.com/gohugoio/hugo.git $(HUGO)
	git -C build/upstream fetch --no-tags --depth=1 https://github.com/jpg/hugo.git $(BASE) $(CACHE) $(ENGINE) $(DEPLOY_BASE) $(DEPLOY)
	git init -q build/rocketwind
	git -C build/rocketwind fetch --no-tags --depth=1 https://github.com/jpg/rocketwind.git $(COMPILER)
	git -C build/upstream archive --prefix=src/ -o ../hugo.tar $(HUGO)
	git -C build/rocketwind archive --prefix=compiler/ -o ../rocketwind.tar $(COMPILER)
	cd build && tar -xf hugo.tar && tar -xf rocketwind.tar
	git -C build/upstream diff $(BASE) $(CACHE) > build/cache.patch
	# Keep the release's Chroma and worker pool. The deployment prototype uses errgroup on its base.
	git -C build/upstream diff $(BASE) $(ENGINE) -- . ':!go.mod' ':!go.sum' > build/engine.patch
	git -C build/upstream diff -U1 $(DEPLOY_BASE) $(DEPLOY) -- deploy ':!deploy/BENCHMARK.md' > build/deploy.patch
	git apply --directory=build/src build/cache.patch build/engine.patch build/deploy.patch
	git apply --directory=build/src patches/shared-listing.patch
	test -s build/src/minifiers/fragments.go && test -s build/src/deploy/compression_cache.go && test -s build/src/resources/resource_transformers/cssjs/rocketwind.go
	cd build/src && go mod edit -require=github.com/andybalholm/brotli@v1.2.6 -require=github.com/andreyvit/rocketwind@v0.1.0 -replace=github.com/andreyvit/rocketwind=../compiler

test: prepare
	cd build/src && go test -mod=readonly -tags withdeploy,withrocketwind ./minifiers ./common/hexec ./resources/resource_transformers/cssjs ./deploy ./deploy/deployconfig

$(PLATFORMS): prepare
	mkdir -p build/bin/$@
	cd build/src && GOOS=$(word 1,$(subst -, ,$@)) GOARCH=$(word 2,$(subst -, ,$@)) go build -trimpath -buildvcs=false -mod=readonly -tags withdeploy,withrocketwind -pgo=../../render.pprof -ldflags "$(LD)" -o ../bin/$@/hugo .

package: $(PLATFORMS)
	cd build/src && cp "$$(go list -mod=readonly -m -f '{{.Dir}}' github.com/andybalholm/brotli)/LICENSE" ../LICENSE-Brotli
	go run archive.go build $(VERSION) $(PLATFORMS)
