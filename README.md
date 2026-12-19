# Hugo builds for Cerulean

This distribution builds [Hugo 0.172.4](https://github.com/gohugoio/hugo/releases/tag/v0.172.4)
with deploy support and two changes.

* The [minifier](https://github.com/jpg/hugo/commit/972dd3ef8cebb6cac93d08a961e183cfcce8b258)
  reuses the result of minifying repeated inline JavaScript, CSS and SVG.
  The cache lasts for one build.
* The [CSS integration](https://github.com/jpg/hugo/pull/2) can run
  [Rocketwind](https://github.com/jpg/rocketwind/commit/9545e8a2cfe29f441da95810979acf7a37be421a)
  inside Hugo. It targets Tailwind CSS 4.3.4. The default engine still runs the CLI.

## Install

Choose the [release](https://github.com/CeruleanJobs/hugo/releases/tag/v0.172.4-cerulean.1)
for Apple silicon (`darwin-arm64`), Linux x86-64 (`linux-amd64`) or Linux Arm
(`linux-arm64`). Download the archive and checksum file into an empty directory.
For example, on Apple silicon run

```sh
set -eu
version=0.172.4-cerulean.1
archive="hugo_withdeploy_${version}_darwin-arm64.tar.gz"
grep -F "  $archive" "hugo_${version}_checksums.txt" | shasum -a 256 -c -
tar -xzf "$archive"
./hugo version
```

Look for `VendorInfo=CeruleanJobs/0.172.4-cerulean.1`. Keep the archive digest
in the consuming project so an upgrade changes the version and digest together.
The macOS build is for local development and has no Apple notarisation.

## Compile CSS

Choose Rocketwind in the template and pass its output to Hugo for minification.

```go-html-template
{{ $css := resources.Get "style.css" | css.TailwindCSS (dict "engine" "rocketwind") | minify | fingerprint }}
<link rel="stylesheet" href="{{ $css.RelPermalink }}" integrity="{{ $css.Data.Integrity }}">
```

This step needs no Node installation. JavaScript configuration and plugins
still require the CLI. The engines have different optimisers. To compare their
output, keep Hugo's `minify` step and remove just `(dict "engine" "rocketwind")`
for the CLI build. Use the same source files and Tailwind version.

## Build from source

Run `make` in a fresh checkout with Git, Make, tar and Go 1.27.4. The
[Makefile](Makefile) pins every source commit. It applies the patches to the
upstream release, runs the affected Go package tests and builds three archives
and a SHA-256 manifest in `build/dist/`. The Go compiler uses the release's
dependencies and a local replacement for Rocketwind.

The archives include Hugo's Apache 2.0 licence and the MIT licences for
Rocketwind and Tailwind CSS. This is an independent distribution.
