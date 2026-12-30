# Incremental HTML experiment

How much of a one-shot Hugo build can we avoid when a record enters,
moves between or leaves a few filtered lists? This branch tests explicit
queries and an independent optimization to output preparation. Use it
on disposable local builds. It does not discover arbitrary template reads.

## Run the experiment

Like the release targets, start from a clean checkout. The target uses
the pinned upstream source and patches from `make prepare`, creates an
isolated copy in `build/inc`, applies `patches/incremental.patch`, builds
without `withdeploy`, then runs the Go and Hugo tests. The release targets
and `build/src` never receive the experimental patch.

```sh
make incremental
cd incremental
go test -race ./...
```

The end-to-end example is `TestHugo` in [replay_test.go](replay_test.go).
It creates a site, changes an inactive record into the first match of a
list, moves a record, shrinks pagers, removes pages and compares every
path and digest against clean Hugo after each change. The make target
sets `TEST_INCREMENTAL_HUGO` to run it.

A site adapter supplies a JSON snapshot **from the exact inputs Hugo
will read**. For example, a site with an item and two tag pages could use

```json
{
  "global": "theme-4/config-7/shared-inputs-19",
  "records": {
    "item-7": {
      "revision": "all-field-and-join-digest-5",
      "tags": ["id=7", "lang=en", "tag=red", "active"]
    }
  },
  "queries": {
    "items/7/index.html": ["id=7"],
    "tags/red/index.html": ["lang=en", "tag=red", "active"],
    "tags/blue/index.html": ["lang=en", "tag=blue", "active"]
  }
}
```

Query keys are primary HTML file paths relative to the destination.
A record must carry every tag in the array. Scope the tags by site and
language as needed. Register only regular pages and taxonomy terms that
this model covers completely. Leave everything else out to render it.
An empty `queries` object tests the traversal optimization alone.

From the site directory, with the binary directory on PATH, choose
fresh run directories **outside** the site. Keep the inputs, environment
and clock fixed for all controls.

```sh
clock=2026-01-01T00:00:00Z
bin=$(command -v hugo-incremental)
replay -hugo "$bin" -clock "$clock" -snapshot ../before.json -out ../run1

# Now apply the content change and supply its new snapshot.
"$bin" --minify --clock "$clock" --destination "$PWD/../clean"
replay -hugo "$bin" -clock "$clock" -snapshot ../after.json \
  -previous ../run1 -out ../run2 -reference ../clean
```

The optional `-reference` check reads both full trees and rejects any
missing, unexpected or different bytes before accepting a run. Always
use a fresh clean destination. Omit the check for a timing run only
when doing a separate comparison. Snapshot generation, transferring a
cache and checking a reference have their own costs.

## What a hit means

1. **Forward check.** Goardex builds a new index and evaluates every
   predicate, including empty lists. It hashes stable IDs, tags and
   revisions in ID order. No bitmap position crosses a build boundary.
2. **Reverse prediction.** Goarbell subscribes unchanged targets to
   their predicates. Every changed record is offered in its old and
   new forms as applicable. A disappearing member, a first entrant,
   a move and an edit that leaves membership intact all invalidate
   the corresponding outputs. A changed global revision, binary,
   clock or predicate forces rendering. An unchanged prediction with
   a different forward result fails the run. Both libraries use
   Goaring bitmaps. The forward pass is deliberate verification work.
3. **Actual visits.** Hugo still loads all sources, constructs the page
   graph, selects templates and computes paths. Within a single render
   it remembers each site's ordered traversal of pages and bundled
   resources, while still shifting every page on every format. Only
   visiting the same primary target can request reuse. On a miss the
   hook records the page, page-one alias and every subsequent pager
   as one family. An old target Hugo no longer visits stays absent.
4. **Complete output.** Hugo writes to a fresh `public/`. After Hugo
   exits successfully the runner copies only the requested old files
   with verified SHA-256 digests and exclusive creation. It hashes
   newly rendered family members and writes a checksummed receipt
   via rename. Missing old bytes, corruption, conflicting destinations
   or an interrupted render leave no usable new receipt. Discard the
   run on any error and run ordinary Hugo into a fresh directory.

## Boundaries

The site owns the dependency contract. Include every visible field,
sort key, weight, join, translation and eligibility decision in tags
or revisions. Invalidate the full list on any matching edit, even if
only six items are shown. Include all other shared inputs in `global`,
including templates, data, assets, configuration, build environment
and the adapter version. Stable record order alone says nothing about
a template's order. Both indexes can agree on a stale result if a
read was omitted. `TestUnmodelledRead` demonstrates that failure.

Use trusted, immutable, local snapshots with unique keys and one
producer per target. The receipt detects accidental damage. It is
not an authenticity guarantee. Avoid server mode, mutable stores,
deferred work, render hooks with side effects, shared resources
created on demand, implicit navigation or related content, time
windows and external inputs unless separately accounted for.
Unmodelled targets render normally. An unmodelled dependency of a
registered target is a correctness bug.

No publish, cleanup, garbage collection or remote cache policy is
implemented. A directory partway through a run is incomplete.
An upload diff against a sparse directory may delete healthy objects.
A completed receipt records a build, never the state of an origin.
