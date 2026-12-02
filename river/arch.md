# Architecture

How the code is actually put together. Descriptive: where this and the code disagree, this file
is wrong.

## Shape

Two commands over a shared set of internal packages, plus six generators that write the committed
tables under `data/`, and a checker for deployments. Generators run by hand, never by the build.

```
cmd/birdview-ingest      compiles sources and data/ tables into web/data/species.json, and counties.gob.gz apart (build artifacts)
cmd/birdview             serves it on localhost, rendering HTML server-side
cmd/birdview-status      generator: data/status.tsv, BirdView's own occurrence status (the scope)
cmd/birdview-regions     generator: data/region-presence.tsv, per-region and per-month presence
cmd/birdview-gbifmap     generator: data/gbif-taxa.tsv, the GBIF -> AviList name bridge
cmd/birdview-boundaries  generator: data/region-boundaries.json (Natural Earth) and data/county-boundaries/ (U.S. Census + StatCan)
cmd/birdview-names       generator: data/source-names.tsv; only a test reads it
cmd/birdview-smoke       checks a running deployment from outside, after each deploy
internal/avilist         names, families, orders, sequence, and eBird codes from AviList
internal/avonet          traits from all three AVONET taxonomy sheets, with habitat and niche
internal/wingspan        empirical wingspans, and the regression fitted from them
internal/taxonomy        the name mapping: renames, near-matches, synonyms in both directions
internal/status          recurrence: episodes, the status they imply, and the committed table
internal/region          the regions, their two groupings, and their IDs
internal/month           the twelve months and the rule for presence in one
internal/boundary        the region boundary file and the reference lookup over it
internal/trait           the habitat and diet vocabularies, and BirdView's additions
internal/gbif            the GBIF -> AviList name bridge, and the paced API client
internal/morphology      the segment models, and the rounding that keeps them summing
internal/palette         generated order and family colors under the contrast rule
internal/dataset         the record and the provenance vocabulary
internal/view            ordering, sectioning, scale, and diagram geometry; pure, no HTML
internal/xlsx            the standard-library workbook reader behind the three source readers
internal/smoke           the post-deploy checks; a package so the server's tests can run them
web/static/              embedded templates (shared.html holds the tile and diagram), CSS, scripts, favicon
data/                    the committed generated tables; region-boundaries.json and county-boundaries/ are embedded
docs/                    the guides, embedded and served at /docs
.github/workflows/       CI: the standing checks on every push and pull request
Dockerfile               ingest, test, build; the test stage gates every image
```

## Why rendering is server-side

The ordering, sectioning, and geometry rules carry acceptance criteria, and property tests over
pure Go functions are the cheapest checker that would actually catch a violation. Putting those
rules in JavaScript would have meant either duplicating them in Go for the tests, or testing them
through a browser harness the project does not have.

So the server computes sections and geometry and renders HTML. Every control is a query parameter
and every detail view is a URL, which also makes any view shareable. The cost is a page load per
interaction, which is unnoticeable on localhost.

**Five exceptions, all deliberate**, all on the home page
([product.nextView](requirements/local/product/presentation.md#nextview)). The first is `here.js`,
behind Here in the Place setting and the welcome line's `#here-and-now`. It looks up the reader's
region in the browser so their position never reaches the server
([product.locationStaysInBrowser](requirements/local/product/filtering.md#locationstaysinbrowser)):
stage 1 tests the preloaded `region-boundaries.json` (states, provinces, islands, seas), and under
`-counties` stage 2 fetches `/boundaries/<hash>/<state>.json` to pinpoint the county or census
division locally ([decisions.herePinpointsCountyTwoStage](requirements/decisions/decisions.md#herepinpointscountytwostage)).
Tests hold it to the Go lookup in `internal/boundary`.

The second is `next-find.js`, which counts and lists the birds the find box matches as the reader
types, each with its pin, and offers **Filter list** whenever one or more birds match (building the
`q=` URL with `URLSearchParams.sort()` to match Go's `url.Values.Encode()`) while preventing empty
or punctuation-only **Enter** submissions. It reads each bird's search text from `/birds.json`,
which the server builds with the Go matcher's rule (`cmd/birdview/search.go`), and its pin links go
to the server's `bird=` toggle, which decides what pinning means; main-list text filtering (`q=`)
runs on the server in `cmd/birdview/main.go` and `cmd/birdview/next.go` using that same rule. Tests
hold the script to the server's page for the same query.

The third is `next-place.js`, which ranks and lists states, provinces, islands, seas, and (under
`-counties`) counties inside the Place popover as the reader types, reading `/places.json` and
applying the same matching, ranking, and state/county replacement rules as `cmd/birdview/place.go`.
A browser test holds it to the server's `place=` rendering.

The fourth, inline in `next.html`, moves an opened setting's choices left only as far as keeps them
on the screen, closes them on a tap elsewhere, and reopens the setting a choice was made in, at the
same scroll position. The fifth is `next-overlay.js`, inlined only in Overlay mode
(`show=overlay`), which waits until a bird is selected in the legend before enabling 2D canvas
drags and arrow-key nudges (bringing it forward, expanding the viewBox, and repositioning and
de-overlapping the on-canvas numbered badges on resize and drag) while syncing millimeter
`drag=<id>:<dx>,<dy>` offsets via `history.replaceState`, leaving layout geometry, stable `pin`-order
color and number assignment, and non-JavaScript alignment, spread, and reset links in Go
(`cmd/birdview/overlay.go`). The rule all five protect is that *logic* stays in Go, not
that the client is inert; without JavaScript the page still works, minus these five (the bird
search box submits `q=` directly on Enter while `/?find=...` still renders the server-side
quick-pin list, the place search box needs Enter, Overlay alignment, spread, and reset links reload
via URL, and a phone shows a setting's choices under the whole count line).

The routes: the home page `/`, species pages `/species/<id>`, the guides `/docs/`, `/added`,
`/excluded`, `/birds.json`, `/places.json`, the boundary file under `/boundaries/`, `/robots.txt`, and `/static/`.
The classic view, `/compare`, and `/now` were removed on 2026-10-27
([decisions.classicViewRemoved](requirements/decisions/decisions.md#classicviewremoved)).

This is what let [app.familyFilterSelectsAndClears](requirements/composed/internal/app/acceptance.md#familyfilterselectsandclears) and [app.unitToggleSwitches](requirements/composed/internal/app/acceptance.md#unittoggleswitches) be real checks rather than declared gaps.

## Data flow

The ingest, in outline; [docs/pipeline.md](../docs/pipeline.md) draws every source, field, and step.

```
data/status.tsv ─────────► scope: which species are drawn, and which are not and why
AviList ─────────────────► names, family, order, sequence, eBird code
AVONET ──────────────────► resolve each species to a trait row ──► segments ──┐
                             (own row, then renamed row, then a near-match)   │
Fox wingspans ───────────► empirical value, else the fitted order-level ──────┤
                             regression                                       ├─► species.json ─► server
data/region-presence.tsv ► regions, months, share of records ─────────────────┘
data/county-presence/ ───► counties, apart from the species ──────────────────► counties.gob.gz ─► server, with -counties
```

The generators that write those `data/` tables query GBIF (eBird and iNaturalist records) over
the network; the ingest itself reads only files in the repository. The species link goes to eBird
by the eBird code AviList supplies, so it needs no table ([product.ebirdLink](requirements/local/product/presentation.md#ebirdlink)).

Resolution order (`resolve` in `cmd/birdview-ingest`) is the substance of [decisions.abaSpeciesWithoutAvonet](requirements/decisions/decisions.md#abaspecieswithoutavonet): prefer any row that is genuinely *this* taxon —
whatever name or sheet it is filed under — over borrowing a relative's measurements. In order: a
sheet pinned per species (`taxonomy.OwnRowSheets`, [decisions.herringGullEuropeanRow](requirements/decisions/decisions.md#herringgulleuropeanrow)); the AviList
name in `AVONET2_eBird`; then that name, the name AviList renamed it from, and AVONET's older
labels, each across the eBird, BirdLife, and BirdTree sheets. All of these are `measured`. Only when
no such row exists does a near-match to the pre-split parent apply (`taxonomy.NearMatches`, with
`NearMatchSheets` pinning a narrower sheet, [decisions.whiteTernBorrows](requirements/decisions/decisions.md#whiteternborrows)), and the label then says so.

## The invariant that shapes the code

Segments must sum **exactly** to total length, because the drawn height of a diagram is what makes
two birds comparable. `morphology.BalanceToSum` rounds the total and four segments, then derives
the trunk as the remainder, so the rounded parts always reconcile. Rounding each part
independently leaves up to 0.2 mm adrift; the previous design did that and broke the invariant for
27.6% of its species.

## Where the scale decisions live

`view.Sections` groups by a metric's step rule, and `view.SectionsBy` by any key and break rule
(frequency uses it, breaking by decade). `view.Scales` picks one reference length per group — the
section's largest bird, or the whole set's in global mode. `view.Layout` turns a reference into pixels. Keeping the
reference separate from the pixel conversion is what lets `acceptance.sharedScale` assert that every bird in a
section shares a scale factor, which is the property [product.scaleToggle](requirements/local/product/diagram.md#scaletoggle) actually requires.

The server also computes a *width* reference per group, because a to-scale crossbar on a
wide-winged bird in a section of short ones would otherwise overflow. Both references come from
the same group, so one scale still serves the whole section.

## The network generators, and why they are not in the ingest

`birdview-gbifmap`, `birdview-regions`, `birdview-status`, and `birdview-names` all ask somebody
else's server about BirdView's species, and all write a committed table rather than running at
build time. The reasons are the same in each case: tests make no network request, a build that needs
the network fails on a plane, and a quarter of an hour of someone else's server time does not
belong in a `go build`. The tables go stale; a stale row fails visibly and the refresh is one
command. `birdview-boundaries` makes one hash-checked download of Natural Earth.

GBIF supplies a *name correspondence*, where the set of things that did not resolve is the
interesting output — so `gbif.Table` carries
every species GBIF reported, with a tier saying how it resolved or why it did not.

`gbif.Resolve` tries three tiers and refuses ambiguity at each: the accepted name, then the
synonyms GBIF files under it, then the epithet within GBIF's family after folding gender agreement
and Latin case. The last is the only fuzzy one, it contributes three rows out of 1,378, and it is
scoped and uniqueness-checked because AviList holds 369 (family, folded epithet) buckets with more
than one species in them.

**Nothing joins against `data/gbif-taxa.tsv` yet.** The bridge exists so that a later decision
about where species scope comes from can be made on measured ground; making that decision is not
this code's job.

## Known rough edges

Tracked in [GitHub Issues](https://github.com/Sajmani/birdview/issues) (pre-2026-11-28 items archived in [todo-closed.md](../todo-closed.md)).

## Gotchas

- **The neck/body ratio has no measured basis, and is surfaced anyway** ([product.neckModelPerFamily](requirements/local/product/diagram.md#neckmodelperfamily)).
  The neck length is serialized and shown with `kind: modeled` and a `model` naming the function
  and that family's ratio. Do not drop the model string: naming it is what makes showing the number
  defensible ([decisions.neckLengthAsMetric](requirements/decisions/decisions.md#necklengthasmetric), which
  superseded [decisions.neckSplitUnmeasured](requirements/decisions/decisions.md#necksplitunmeasured)).
- **Per-tile diagram scaling destroys the product** ([product.scaleToggle](requirements/local/product/diagram.md#scaletoggle)). It makes a hummingbird
  and a swan identical on screen. Scale is per-section or global, never per-tile.
- **The wing crossbar is to scale with the vertical axis** ([product.crossbarAtVerticalScale](requirements/local/product/diagram.md#crossbaratverticalscale)), which
  is why tiles are wide.
- **AVONET has no common names and no body length or wingspan.** Three designs foundered on
  assuming otherwise. Names come from AviList ([product.namesFromAvilist](requirements/local/product/dataset.md#namesfromavilist)); length and wingspan from
  [product.lengthAndWingspanSources](requirements/local/product/measurements.md#lengthandwingspansources).
- **Scope is recurrence, not abundance** ([product.scopeIsRecurringAvifauna](requirements/local/product/dataset.md#scopeisrecurringavifauna),
  [decisions.scopeFromRecurrence](requirements/decisions/decisions.md#scopefromrecurrence)). A record count measures observer effort, which under-reports
  pelagics and island endemics and over-reports vagrants.
- **Identify the client on outbound requests** ([tech.identifiedClient](requirements/local/tech/delivery.md#identifiedclient)). Go's default user agent
  earns a 403 from Wikimedia.

## Running the local server

`-data` defaults to the relative `web/data/species.json`, so the server must start from the repo
root. Build to a fixed path and stop that process before restarting; `kill %1` on `go run` leaves
its child holding the port. Start it detached, with its output in a file, so the shell that
launched it returns at once:

```
pkill -f /tmp/birdview-serve; go build -o /tmp/birdview-serve ./cmd/birdview && \
  nohup /tmp/birdview-serve > /tmp/birdview-serve.log 2>&1 &
```

A `-dev web` server reads templates and static files from `web/static/` per request but its Go
code is frozen at start, so `can't evaluate field X` after a struct change usually means a stale
process.
