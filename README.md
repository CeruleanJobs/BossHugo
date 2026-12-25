# BossHugo

BossHugo is an independent distribution of
[Hugo 0.173.1](https://github.com/gohugoio/hugo/releases/tag/v0.173.1).
It keeps the `hugo` command and includes `hugo deploy`.

* The [CSS integration](https://github.com/jpg/hugo/pull/2) can run
  [Rocketwind](https://github.com/jpg/rocketwind/commit/9545e8a2cfe29f441da95810979acf7a37be421a)
  inside Hugo. It targets Tailwind CSS 4.3.4. The default engine still runs the CLI.
* [Brotli and deployment caching](https://github.com/jpg/hugo/pull/5) let
  `hugo deploy` reuse compressed checksums when the source, encoder, settings,
  remote object size and remote checksum agree. Existing gzip rules benefit too.
* [Build state](https://github.com/jpg/hugo/pull/6) predicts which pages a build
  will change and reports how that compares with the result. It is off unless
  `build.stateFile` is set, and every page is still rendered.
* The Go compiler uses [profile-guided optimisation](https://go.dev/doc/pgo)
  trained on a full multilingual site build on Linux Arm64. The included
  profile retains call stacks, line numbers and weights. Machine addresses,
  filenames, labels and timestamps have been removed or anonymised.

## Minify HTML

Hugo 0.173 added [an optional minifier](https://github.com/gohugoio/hugo/pull/15798),
`myminify`, that reuses the result of minifying repeated inline JavaScript,
CSS and SVG. It replaces the cache earlier BossHugo releases patched into the
default minifier, so choose it in each site.

```toml
[minify]
minifier = "myminify"
```

It leaves SVG path data as written. Shorten the paths once, in the source.

## Deploy two targets with one listing

When fingerprinted assets and pages share a bucket, give them separate named
targets with the same URL and mutually exclusive file filters. For example,
if your targets are called `assets` and `pages`, run

```sh
hugo deploy --assetsTarget assets --target pages --dryRun
```

Review the plan before removing `--dryRun`. BossHugo lists the bucket once
per invocation and checks the keys for overlap. It publishes the assets
first, keeps old fingerprints and stops if the asset pass fails. The normal
`--maxDeletes` limit applies to pages. Each target has its own compression
cache. The asset summary and timing information go to stderr, leaving the
page summary on stdout.

Both target names must be explicit and different. Neither may use
`stripIndexHTML`. Keep other writers out of the bucket during publication.
Omit `--assetsTarget` for a single target.

## Deploy with Brotli

Apply `brotli` only to files that should be served with Content-Encoding br.
Choose an integer quality from 0 to 11. Keep gzip off on that matcher. The
first match wins. Provide a fallback at the origin or edge for viewers who
cannot decode Brotli.

```toml
[[deployment.matchers]]
pattern = '\.html$'
brotli = 5
```

Keep Hugo's miscellaneous file cache between builds to reuse the per-target
`deploy-*.bin` snapshots. Losing the cache only costs time. The listing is
always read again. A missing remote checksum triggers compression.

## Install

Choose the [release](https://github.com/CeruleanJobs/BossHugo/releases/tag/v0.173.1-cerulean.2)
for Apple silicon (`darwin-arm64`), Linux x86-64 (`linux-amd64`) or Linux Arm
(`linux-arm64`). Download the archive and checksum file into an empty directory.
For example, on Apple silicon run

```sh
set -eu
version=0.173.1-cerulean.2
archive="hugo_withdeploy_${version}_darwin-arm64.tar.gz"
grep -F "  $archive" "hugo_${version}_checksums.txt" | shasum -a 256 -c -
tar -xzf "$archive"
./hugo version
```

Look for `VendorInfo=CeruleanJobs/0.173.1-cerulean.2`. Keep the archive digest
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

Run `make` in a fresh checkout with Git, Make, tar and Go 1.27.5. The
[Makefile](Makefile) pins every source commit. It applies the patches to the
upstream release, runs the affected Go package tests and builds three archives
and a SHA-256 manifest in `build/dist/`. The Go compiler uses the release's
dependencies and a local replacement for Rocketwind.

The archives include Hugo's Apache 2.0 licence and the MIT licences for
Brotli, Rocketwind and Tailwind CSS. This is an independent distribution.
