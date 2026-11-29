package todo

# Closed work

Frozen historical archive of closed items and pre-2026-11-28 `todo.*` identifiers (open work lives at [GitHub Issues](https://github.com/Sajmani/birdview/issues); see [decisions.issuesReplaceTodo](river/requirements/decisions/decisions.md#issuesreplacetodo)). Search `## <id>`.

## moveToPersonalRepo

**Make `Sajmani/birdview` the source of truth and archive `google/birdview`, before accepting outside contributions**

Status: closed

Owner: Sameer

Closed: 2026-11-18. All steps completed: `Sajmani/birdview` detached from `google/birdview` with Issues and Pull requests enabled; all 13 issues and 15 comments copied (`#1`–`#12` unchanged, `#16` → `#13`); repository links, `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, and `README.md` updated in PR #14 (`060fbb0`); redeployed to Cloud Run as revision `birdview-00035-74x` with `-feedback https://github.com/Sajmani/birdview/issues` and all 11 `birdview-smoke` checks passing; `google/birdview` archived; and follow-up reply drafted to Joe Tobias (AVONET). Left pending River's open-sourcing: re-stamp `river/` once the `river` CLI is available.

Decided in [decisions.personalRepoIsSourceOfTruth](river/requirements/decisions/decisions.md#personalrepoissourceoftruth). Google's open-source office agreed
(2026-11-18) that `google/birdview` may be archived as long as **`Sajmani/birdview` is never
worked on from a Google laptop or with Google tools**. So step 1 was the last change made there, and
everything after it ran on the personal machine, with Sameer's own `gh` login and tokens; no
agent session on the work machine touches `Sajmani/birdview` again, not even `gh repo sync`.

1. **Freeze `google/birdview`.** Done 2026-11-18 (`e501bb6`, PR #21).
2. **Set up the personal machine.** Done 2026-11-18: Go 1.26.9, Chrome, `gh` (`Sajmani`), and
   `gcloud` (`ajmani@gmail.com`, project `birdview-site`); `go build`, `go vet`, `gofmt`,
   `birdview-ingest`, and `go test ./...` (including headless Chrome tests and `river/check`) all
   pass.
   - **The `river` CLI is not available here yet.** River's repository is at a Google-internal
     URL and is not published, so `river check`, `river sum`, `river compose`, and `river diff`
     cannot run until River is open-sourced. BirdView's own spec checks (`go test ./river/check/`)
     and the vendored skill (`.agents/skills/river/`) still work. Until River is published:
     note in each pull request that changes `river/` that `river check` was not run.
     Moving River is the same question, for River ([sourceOfTruth](#sourceoftruth) notes it).
   - **`fetched/` is not in the clone** (`tech.fetchRestrictedInputs`). The ingest needs none of
     it. Rebuilding the county tables or `data/sea-distance.tsv` needs the GBIF downloads:
     `go run ./cmd/birdview-gbifdownload -query data/gbif-queries/<query>.sql -key <key>`
     re-fetches each by the key recorded in `data/gbif-downloads.tsv`, with no credentials.
3. **Make the repository stand alone.** Done 2026-11-18: detached from the `google/birdview`
   fork network, Issues and Pull requests enabled.
4. **Copy the issues.** Done 2026-11-18: all 13 issues and 15 comments copied oldest-first to
   `Sajmani/birdview` (`#1`–`#12` kept their numbers, with `#11` and `#12` open and `#8` closed as
   not planned; `google/birdview#16` became `#13`).
5. **One commit for the new home**, in `Sajmani/birdview` (done 2026-11-18, PR #14 / `060fbb0`):
   - Renamed `github.com/google/birdview` to `github.com/Sajmani/birdview` in code, tests, docs,
     `river/check/birdview_test.go`, requirements/criteria, `CHANGELOG.md`, and issue links (`#16`
     renumbered to `#13`).
   - Updated `CONTRIBUTING.md` (Apache 2.0, no CLA, pointing to `CODE_OF_CONDUCT.md`),
     `CODE_OF_CONDUCT.md` (`birdview@ajmani.net`, Google escalation removed), and `README.md`
     (Google disclaimer and VRP section removed).
   - Closed [deploymentPlumbing](#deploymentplumbing)'s mirror steps and moved
     [sourceOfTruth](#sourceoftruth) here.
6. **Redeploy** from the repository root (done 2026-11-18): deployed `060fbb0` to Cloud Run as
   revision `birdview-00035-74x` with `-feedback https://github.com/Sajmani/birdview/issues` and
   `-canonical birdview.site` (no `-counties` until [countyRegions](#countyregions) is ready);
   all 11 `birdview-smoke` checks passed.
7. **Archive `google/birdview`.** Done 2026-11-18 from a Google-managed session.
8. **Tell AVONET's team** where to contribute. Reply drafted 2026-11-18 on the AVONET email thread.

## sourceOfTruth

**Move BirdView's source of truth to the personal repository**

Status: closed

Owner: Sameer

Closed: 2026-11-18, by [decisions.personalRepoIsSourceOfTruth](river/requirements/decisions/decisions.md#personalrepoissourceoftruth) and [moveToPersonalRepo](#movetopersonalrepo): `github.com/Sajmani/birdview` is detached from `google/birdview`, holds all 13 copied issues, and is the source of truth.

Planned 2026-10-22: an agent-driven software factory for BirdView, run from Sameer's own accounts
the way a customer would run one, belongs where the code lives; if this repository stayed the
source of truth, every change the factory made would be an outside contribution to it. So, once
approved, `github.com/Sajmani/birdview` becomes the source of truth and this repository is archived
with a note saying where development continues. Exactly one repository receives changes at any
time. **First, confirm** that continuing development there, on personal time and accounts, is
approved: the existing files carry this organization's copyright, and serving a clone is not the
same question as developing one. Afterwards BirdView is an outside adopter of River: re-pins copy
River's published parts until River itself is public, then come from River's public origin.

## tileCornersInCi

**The tile-corner browser check fails in CI at phone width, so `main` has been red since 2026-11-02**

Status: closed

Issue: [#13](https://github.com/Sajmani/birdview/issues/13)

Owner: Sameer

Closed: 2026-11-17. `main` is green again at `9e61571` (CI run on the merge of #19). Two causes: the line under the rule reserved a fixed 52px for the eBird link, now the link's own width (`5ded8a7`); and the measurement lines did not fit a 360px tile in wider fonts or in metric, so a tile narrower than its full width now wraps them between measurements ([decisions.measurementLinesWrapOnPhones](river/requirements/decisions/decisions.md#measurementlineswraponphones), #19). The tile check now also runs at 360px in metric and names what sticks out of a tile.

`checks` has failed in its `go test` step on every push to `main` since `391fcd1`, and PR #15 failed
the same way. `TestNextTileCornerAndRows` reports, at the 360px phone width, the scientific name
running 1px under the eBird link on 20 tiles, and four tiles with the longest names (`gnlthr`,
`anpswi`, `vauswi`) 8px wider than their box ([app.nextViewDrawsOneSet](river/requirements/composed/internal/app/acceptance.md#nextviewdrawsoneset),
[app.ebirdLinkOnTilesAndPages](river/requirements/composed/internal/app/acceptance.md#ebirdlinkontilesandpages)). Likely the runner's fallback fonts are
slightly wider than where the layout was tuned, and the probe allows no slack. Reproduce in Chrome,
leave room beside the eBird link and truncate long names rather than widen the tile, and decide
whether the probe allows 1px of rounding or names the font it assumes. Headless Chrome hangs on the
agent's cloudtop, so reproducing there needs `--no-sandbox` or a run in CI.

**Reproduced 2026-11-17** on a Mac by substituting DejaVu Sans, a wide Linux fallback, for every
face but the codes' monospace. Two causes. (1) Fixed: the line under the rule reserved a fixed 52px
for the eBird link, which is 47px wide in the Mac's system font and 53px in DejaVu; it now reserves
the link's own width, an invisible copy in the link's type. (2) Open, the owner's call: **the wing
line does not fit a 360px tile.** Measured with nothing truncated, it overflows on 4 imperial lines
in the Mac's font and 548 in DejaVu (up to 32px), and in metric on 997 lines in the Mac's font (up
to 38px) and 1,042 in DejaVu (up to 64px); the checks pass in the Mac's font only because they test
imperial. Without Inner, every wing line fits in both fonts and both units. Truncating would cut a
number ("Chord 33…"), which reads as a different value.

## adoptRiverWithdrawalCascade

**Adopt River's rule for what a withdrawn requirement leaves behind, then clean up and re-approve `app`**

Status: closed

Owner: Sameer

Closed: 2026-11-10. Upgraded to River 2.0 (at `.agents/skills/` pin `2b57ed5`, with
`implementationReachability` checks and `river graph`), recomposed `app`, `dataset`, and `repo`
with `*(excluded)*` markers on every withdrawn requirement, dropped all withdrawn criteria from
`composed/`, regenerated [conformance.md](river/conformance/conformance.md), fixed
`TestLumpsMergeIntoTheSpeciesBirdViewCarries` to cite
[dataset.scopeMatchesStatusTable](river/requirements/composed/internal/dataset/acceptance.md#scopematchesstatustable)
and `TestMassCubeIsRenderedAndExplained` to drop withdrawn
[product.pageExplainsItself](river/requirements/local/product/presentation.md#pageexplainsitself), deleted the
dead functions (`gbif.Load`, `gbif.validTier`, `gbif.Client.CountInBox`,
`gbif.Client.CountOffLandInBox`, `morphology.IsFamily`, `morphology.Review.Write`, `trait.GroupOf`),
moved `wingspan.publishedPredictions` to `testdata_helper_test.go`, and added
`TestNoUnreachableCode` ([repo.noUnreachableCode](river/requirements/composed/internal/repo/acceptance.md#nounreachablecode))
with its test-oracle allowlist.

River says what a withdrawn goal does to the requirements citing it, but not what a withdrawn
requirement does to its criteria, the tests citing them, and the code those tests keep alive.
BirdView has done that cascade by hand and missed things: `view.ScaleMode` and `Scales` outlived
[product.scaleToggle](river/requirements/local/product/diagram.md#scaletoggle) by two weeks, kept alive only by tests. Proposed to River on 2026-11-10 (Sameer's
call what it adopts): withdrawal cascades in the same change; `river check` fails a criterion in
force covering only withdrawn or excluded requirements, and a test citing only withdrawn criteria;
each binding names an unreachable-code check; recomposition drops withdrawn criteria.

Found 2026-11-10, to clean up once the new River is adopted:

- **Dead code.** `go run golang.org/x/tools/cmd/deadcode@latest ./...` finds no callers at all,
  tests included, for `gbif.Load` and `gbif.validTier` (`internal/gbif/gbif.go`),
  `gbif.Client.CountInBox` (`internal/gbif/resolve.go`), and `morphology.IsFamily` and
  `morphology.Review.Write` (`internal/morphology/review.go`); only tests call `trait.GroupOf` and
  `gbif.Client.CountOffLandInBox`. The palette's contrast functions and `boundary.Parse` and
  `Lookup` are test oracles on purpose and need an allowlist.
- **A wrong citation.** `TestLumpsMergeIntoTheSpeciesBirdViewCarries`
  (`cmd/birdview-status/main_test.go`) cites the withdrawn `acceptance.onlyNarrowsOneGroup`, but it
  tests the pipeline's merging of lumps; re-point it to the criterion it actually decides.
- **Found by River's new checks, 2026-11-10.** `TestMassCubeIsRenderedAndExplained`
  (`cmd/birdview/main_test.go`) cites the withdrawn
  [product.pageExplainsItself](river/requirements/local/product/presentation.md#pageexplainsitself). Three citations, in `TestSeaRefinementsDerived`,
  `months.md`, and `decisions.md`, name `dataset.seaDistanceDerived`, which
  is [product.seaDistanceDerived](river/requirements/local/product/dataset.md#seadistancederived): `dataset.md` is in package `product`.
  Both fixed in the closing change, along with two more `dataset.seaDistanceDerived` comments in
  `cmd/birdview-ingest/main.go`.
- **`app` is unapproved.** It was approved at `99c0811` and edited by hand in 55 commits since,
  though composed files change only by recomposing; the status line still reads as approved.
  [product.inaturalistLink](river/requirements/local/product/presentation.md#inaturalistlink) was dropped without an Excluded entry while the classic view's
  withdrawn requirements were listed under Excluded, so settle what Excluded is for, and whether
  the withdrawn search criteria stay. Then recompose, have Sameer approve, and regenerate
  [conformance.md](river/conformance/conformance.md), which now targets `app` as it stands rather than `99c0811`.

## composeDatasetAndRepo

**Compose `dataset` and `internal/repo`**

Status: closed

Owner: Sameer

Closed: 2026-11-10. Composed [dataset](river/requirements/composed/internal/dataset/dataset.md) (including
the four morphometric and badge-color models, by Sameer's ruling in
[decisions.riverV2PackagesAndSplits](river/requirements/decisions/decisions.md#riverv2packagesandsplits)) and
[repo](river/requirements/composed/internal/repo/repo.md), migrated all live criteria into
`composed/internal/{app,dataset,repo}/acceptance.md`, moved mutable guardrail citations and
`Watched failing:` records to [conformance.md](river/conformance/conformance.md), and retired
`requirements/acceptance.md` and `alignment.md`.

Account for the local requirements no package listed yet, move each criterion out of `acceptance.md`
into its package with `Covers:`, and delete the Traceability table once nothing is left in it.
**Four waited on the morphometric-model ruling** —
[product.craniumFromMass](river/requirements/local/product/diagram.md#craniumfrommass),
[product.trunkFromMass](river/requirements/local/product/diagram.md#trunkfrommass),
[product.neckModelPerFamily](river/requirements/local/product/diagram.md#neckmodelperfamily), and
[product.generatedBadgeColors](river/requirements/local/product/dataset.md#generatedbadgecolors): each
produces a value the app draws, and whether it is data (`dataset`) or a drawing instruction (`app`)
was the owner's call.

## separateRestatedRequirements

**Before composition, separate the requirements that restate an imported source**

Status: closed

Owner: Sameer

Closed: 2026-11-10. Split [tech.fetchRestrictedInputs](river/requirements/local/tech/delivery.md#fetchrestrictedinputs),
[product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue), and
[tech.localNowPublicLater](river/requirements/local/tech/posture.md#localnowpubliclater) into pure local
intent plus composed obligations ([app.sourceCreditsAndLicenses](river/requirements/composed/internal/app/app.md#sourcecreditsandlicenses),
[dataset.gbifOccurrenceAndApiTerms](river/requirements/composed/internal/dataset/dataset.md#gbifoccurrenceandapiterms),
and [dataset.noWileyMaterialIngestedOrAutomated](river/requirements/composed/internal/dataset/dataset.md#nowileymaterialingestedorautomated))
under [decisions.riverV2PackagesAndSplits](river/requirements/decisions/decisions.md#riverv2packagesandsplits).

Classified 2026-10-16, each of the 81 read individually. **Composed — wholly an imported obligation,
restated:**
[tech.badgeContrast](river/requirements/local/tech/accessibility.md#badgecontrast), and
[tech.textContrastFloor](river/requirements/local/tech/accessibility.md#textcontrastfloor) (WCAG 2.2 SC
1.4.6 and 1.4.11). **Mixed — a local requirement with an imported obligation inside it, to split:**
[tech.fetchRestrictedInputs](river/requirements/local/tech/delivery.md#fetchrestrictedinputs),
[product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue),
and [tech.localNowPublicLater](river/requirements/local/tech/posture.md#localnowpubliclater).

## licenseConditionFirst

**Statement-first: one requirement still leads with a license condition**

Status: closed

Owner: Sameer

Closed: 2026-11-10. Rewrote [product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue)
to lead with local guide currency and moved CC BY / CC BY-NC attribution to
[app.sourceCreditsAndLicenses](river/requirements/composed/internal/app/app.md#sourcecreditsandlicenses)
([decisions.riverV2PackagesAndSplits](river/requirements/decisions/decisions.md#riverv2packagesandsplits)).

[product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue) opened with the CC BY credit rule, which was the imported half of a
mixed requirement; its statement was fixed when split under [separateRestatedRequirements](#separaterestatedrequirements).

## attributionCriterionNamesAba

**[app.attributionComplete](river/requirements/composed/internal/app/acceptance.md#attributioncomplete) still asserts an ABA credit**

Status: closed

Owner: unassigned

Closed: 2026-11-10. Updated [app.attributionComplete](river/requirements/composed/internal/app/acceptance.md#attributioncomplete)
to match `TestAttributionIsComplete` after [decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence):
GBIF (eBird Observation Dataset and iNaturalist Research-grade Observations) is credited for
occurrence scope and region presence, and the stale ABA assertion is gone.

Found 2026-10-23 during step 4 of [todo.deploymentPlumbing](#deploymentplumbing). Its assertions said "the ABA checklist is credited
for the species list and *only* that", after [decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence) removed ABA on 2026-10-05.

## withdrawnWithClassic

**Leftovers of the classic view**

Status: closed

Owner: Sameer

Closed: 2026-11-09. Both leftovers are gone: the "Common birds" grouping's code, and `internal/view`'s
`ScaleMode` and `Scales`, replaced by `view.Reference`, the one scale the home page draws at.

Removed 2026-10-27 under [decisions.classicViewRemoved](river/requirements/decisions/decisions.md#classicviewremoved):
the "Common birds" region grouping ([decisions.regionsTwoWays](river/requirements/decisions/decisions.md#regionstwoways)). **The owner chose not to
restore it** (2026-11-09: groups of regions help find a region, not choose birds, and Here and
looking up a destination already narrow to the birds one is likely to see), and its code was
deleted from `internal/region` the same day. The Here-and-now link using the reader's month was
restored on 2026-10-27 under
[decisions.homeShowsEveryMonth](river/requirements/decisions/decisions.md#homeshowseverymonth). `internal/view`'s `ScaleMode` and `Scales`, left over from the classic scale control, were
deleted on 2026-11-09, since [homeSpeckScale](#homespeckscale) closed without bringing back a scale choice.

## wingspanErrorNaN

**A modeled wingspan's stated error reads NaN% for small orders**

Status: closed

Owner: Sameer

Closed: 2026-11-09. Groups of 5 to 9 empirical species are cross-validated leave-one-out, so every
fit states an error (Piciformes 2.7%, Gaviiformes_Podicipediformes 3.7%); 26 species were affected
([dataset.wingspanErrorStated](river/requirements/composed/internal/dataset/acceptance.md#wingspanerrorstated)).

Found 2026-11-09 while testing the proportions review: Clark's Grebe's modeled wingspan reads "log-log
regression of wingspan on wing chord, fitted on 9 empirical species in
Gaviiformes_Podicipediformes … cross-validated median error NaN%". The fit itself gives a value; the
cross-validated error is not computed for this pooled group, so the provenance states no error where
[product.lengthAndWingspanSources](river/requirements/local/product/measurements.md#lengthandwingspansources) promises one. Find where the error is computed for
pooled or small orders, and either compute it or say plainly that it could not be measured.

## plainMeasurementDefinitions

**A reader asks what each measurement means, in everyday words, and to see a found bird at once**

Status: closed

Owner: Sameer

Closed: 2026-11-03. Definitions lead every tooltip, table row, and the guide
([product.everydayDefinitions](river/requirements/local/product/measurements.md#everydaydefinitions)); found birds link to their species pages (option A, the owner's
choice). Option B, drawing the found birds' tiles at the top without a pin, was left for the picker
redesign ([todo.countyRegions](#countyregions), step 4).

Feedback from a reader (Tina), relayed by the owner on 2026-11-03:

1. **Definitions.** "Inner" and "Chord" were unfamiliar, the hover text was not clear, and the
   definitions under the stick-figure link "seemed to focus more on how the measurements were
   calculated rather than what they actually represent". Suggested: everyday language, such as
   wingspan as "the distance from the tip of one wing to the tip of the other when both wings are
   fully outstretched". Since 2026-11-03 each tooltip names where a value came from
   ([product.provenancePerMetric](river/requirements/local/product/measurements.md#provenancepermetric)), which says nothing about what it measures; and `docs/using.md`'s
   parts table describes how each part is drawn and sourced.
2. **Search.** "I wish that when you searched for a bird, its information box would automatically
   appear at the top without needing to pin it first", for looking up one bird's wingspan quickly.
   Today a match lists the bird with a pin, and only pinning draws its tile
   ([product.nextView](river/requirements/local/product/presentation.md#nextview)).

## gbifLicenseTerms

**GBIF's terms: cite the data, and decide what CC BY-NC means for BirdView**

Status: closed

Owner: Sameer

Closed: 2026-11-03, by the owner's call that BirdView is non-commercial and by citing both datasets ([decisions.gbifTermsMet](river/requirements/decisions/decisions.md#gbiftermsmet))

[imports.gbif-terms](river/requirements/imports/imports.md#gbif-terms) found two requirements BirdView does not meet:

1. **Citation** ([gbifterms.CiteApiDataByDerivedDataset](river/requirements/imported/gbif.org/gbifterms/gbifterms.md#citeapidatabyderiveddataset)). Data read from the search API carries no
   DOI; BirdView should acknowledge each publisher by its dataset DOI (eBird 10.15468/aomfnb,
   iNaturalist 10.15468/ab3s5x) where it credits sources, or register a derived dataset for one DOI.
   Downloads replace this with their own DOIs ([gbifterms.CiteDownloadDoi](river/requirements/imported/gbif.org/gbifterms/gbifterms.md#citedownloaddoi)).
2. **Non-commercial** ([gbifterms.PublisherLicencesPrevail](river/requirements/imported/gbif.org/gbifterms/gbifterms.md#publisherlicencesprevail)). iNaturalist's research-grade
   observations are CC BY-NC 4.0, and BirdView counts them where eBird withholds a species. Whether
   BirdView's use is non-commercial, and what follows if it is not (dropping iNaturalist counts, or
   keeping them out of anything served), is a decision for `decisions.md`.

## gbifPacingTestFlaky

**The GBIF pacing test fails on a loaded machine**

Status: closed

Owner: unassigned

Closed: 2026-11-03, by asserting the span from first arrival to last, with half an interval of slack, in place of each gap; it passed 15 runs beside the full suite, and still fails when the client does not wait

`TestTaxonIdentifiesItselfAndPaces` (`internal/gbif`) times the gaps between requests as the fake
server receives them, against the client's 60 ms interval less 5 ms. On 2026-11-01 Cloud Build saw
two arrive 54.6 ms apart and failed the image build, though it passes locally and nothing near it
had changed. Observing at the server is deliberate, since a client that sets the interval and never
waits must fail, but arrival times include scheduling the client does not control. Assert on the
average gap, or widen the tolerance with a reason ([tech.identifiedClient](river/requirements/local/tech/delivery.md#identifiedclient)).

## chordNamedOnBar

**The species page no longer says "Wing chord" on the bar**

Status: closed

Owner: Sameer

Closed: 2026-11-01, by the owner's call: the chord is drawn orchid and named Chord in orchid on the tile ([decisions.partColorsByMeasurement](river/requirements/decisions/decisions.md#partcolorsbymeasurement), [decisions.innerSpanDerived](river/requirements/decisions/decisions.md#innerspanderived))

The 2026-11-01 reader run ([summary](usertests/results/2026-11-01/summary.md)) found that the
leader labels' one advantage was a "Wing chord" label on the crossbar's outer segment; on the tile,
readers find the chord only from the note and the ticks, and on a bird whose wingspan is measured
the whole bar is solid. Options: draw the chord's outer segments in a second green, or mark them
with the Chord color's tint, so the name on the tile and the part match by color as Bill does.

## pinnedSideBySide

**Pinned birds stack in one column, one per tier**

Status: closed

Owner: Sameer

Closed: 2026-11-01, by the Pinned group, which under Pinned only is the whole page ([decisions.pinnedGroupLeads](river/requirements/decisions/decisions.md#pinnedgroupleads))

All four readers of the 2026-11-01 run who compared pinned birds found them in a single column,
each under its own tier heading, and called "side by side" scrolling. For a handful of pinned
birds, tier headings carry nothing; a row in one tier, or no tiers under Pinned only, would let the
reader look across ([product.nextView](river/requirements/local/product/presentation.md#nextview)).

## uncodedBirds

**198 drawn birds have no banding code**

Status: closed

Owner: Sameer

Closed: 2026-10-27, by the owner's call: they stay uncoded, recorded in [decisions.bandingCodesFromBbl](river/requirements/decisions/decisions.md#bandingcodesfrombbl)

[decisions.bandingCodesFromBbl](river/requirements/decisions/decisions.md#bandingcodesfrombbl) takes four-letter
codes from the USGS Bird Banding Lab list, joined by scientific name. 884 of 1,082 species get one;
the other 198 show none on tiles, the species page, or search. Options: leave them
blank, as now; or compute an unofficial code by the BBL's rules and mark it as computed, checking
that no computed code collides with an official one. Asked 2026-10-27.

**Closed 2026-10-27**, leaving them blank. Sameer: don't invent codes; BirdView presents facts, and
every species already has its eBird code.

## homeSpeckScale

**At one scale, small birds draw as specks beside large ones**

Status: closed

Owner: Sameer

Closed: 2026-10-27, by the owner's call: one scale stays, in both the size and frequency orders

The home page draws every bird to the longest shown. When a heron, goose, swan, crane, or vulture
is among the first 100 (as in most months' default sets), the commonest songbirds are about 13 px
long and hard to read. Raised 2026-10-26. Options: keep one scale (the point of
the comparison); shrink each tile's height to its bird so specks at least sit in small tiles; or
scale per run of similar sizes and say so. Pinned only and the welcome line's size comparisons
already avoid it by choosing similar birds.

**Closed 2026-10-27**, keeping one scale. Sameer: the Show setting's first-100 cap largely resolves
it, because sorted by size the largest birds usually fall beyond the first 100. In the default
order, by frequency, small birds beside large ones are the point: the reader should see the
relative sizes.

## approveAppComposition

**Approve the first composition, `app`, and decide whether to tag it**

Status: closed

Owner: Sameer

Closed: 2026-10-25, approved by Sameer

[requirements/composed/internal/app/](river/requirements/composed/internal/app/app.md) composes accessibility only: WCAG 1.4.6 and 1.4.11 over
every web page as [tech.webPages](river/requirements/local/tech/accessibility.md#webpages) defines one,
and the stylesheet's contract. An agent composed it; River requires a person to sign off. The
rulings it embeds: plain-text error pages are web pages (WCAG's definition leaves no choice), large
text gets no allowance ([decisions.oneContrastFloor](river/requirements/decisions/decisions.md#onecontrastfloor)), and closed panels are measured open

**done 2026-10-25**: approved as composed, rulings included. Not tagged: the commit that records the
approval identifies the published version.

## contrastCheckNeedsChrome

**The rendered contrast check gates only where Chrome is installed**

Status: closed

Owner: Sameer

Closed: 2026-10-23, by [tech.checksOnEveryChange](river/requirements/local/tech/release.md#checksoneverychange)

**done 2026-10-23**: CI (`.github/workflows/checks.yml`) runs on every push and pull request with
Chrome installed and fails on any skipped test. Its first run, on `7fcea0b`, ran
[app.renderedTextContrast](river/requirements/composed/internal/app/acceptance.md#renderedtextcontrast) over 15 pages and passed, with no test skipped

## stableSurface

**State what BirdView promises to keep stable, so the rest is free to change**

Status: closed

Owner: Sameer

Closed: 2026-10-23, by [tech.stableUrls](river/requirements/local/tech/delivery.md#stableurls) and [tech.oneCanonicalHost](river/requirements/local/tech/delivery.md#onecanonicalhost)

**done 2026-10-23**: [tech.stableUrls](river/requirements/local/tech/delivery.md#stableurls) names the
public interface (the index, species pages, the comparison, `/now`, the guides, the added and
excluded lists, and the eleven query parameters the pages write) and declares everything else
internal, `species.json` included. [tech.oneCanonicalHost](river/requirements/local/tech/delivery.md#onecanonicalhost)
gives a deployment one address. Its expected tension with publishing the dataset stays with
[publishDataset](#publishdataset): a publication is a separate, documented schema

## dockerBuildMissesData

**The container image does not build: its server stage omits `data/`**

Status: closed

Owner: Sameer

Closed: 2026-10-22, by `COPY data ./data` in the `builder` stage and [tech.containerImageBuilds](river/requirements/local/tech/delivery.md#containerimagebuilds)

Found and fixed 2026-10-22. `cmd/birdview` has imported `birdview/data`, which embeds
`region-boundaries.json`, since the Here button (`db8d1e7`, 2026-10-18), and the `builder` stage
did not copy it, so `docker build` failed. [repo.dockerStagesCopyWhatTheyBuild](river/requirements/composed/internal/repo/acceptance.md#dockerstagescopywhattheybuild) now checks
every stage's `COPY` list against what its command imports. Docker is not installed on the
maintainer's machine, so the fix was confirmed by building both stages from exactly the directories
they copy, running the ingest as the image does (1,082 species), and serving from the binary and
dataset alone. Nothing has yet run `docker build` itself

## marineShareDefinition

**Decide how a marine region's share is defined, or that it has none**

Status: closed

Owner: Sameer

Closed: 2026-10-05, by [decisions.honestSeaDenominator](river/requirements/decisions/decisions.md#honestseadenominator); moved here 2026-10-22

**done 2026-10-05**, option B: a sea's total is every bird record on open water inside its box,
taken by faceting the box by `gadmLevel0Gid` and subtracting the land (`gbif.CountOffLandInBox`), so
it is the same quantity a land region's total is. All five seas carry `total` rows in
`data/region-presence.tsv`, and `Commonest` is computed in the ingest from the same numbers the
index divides ([app.peakAndShareOneCalculation](river/requirements/composed/internal/app/acceptance.md#peakandshareonecalculation)).
The item stayed open by oversight after the decision landed. What the fix does not cover, records on
estuaries counting as sea, is in that decision

## vegaGullEvidence

**[decisions.vegaGullBorrows](river/requirements/decisions/decisions.md#vegagullborrows)'s evidence was gathered in a way BirdLife's terms forbid**

Status: closed

Owner: Sameer

Closed: 2026-10-14

**done 2026-10-14**: [decisions.vegaGullBorrows](river/requirements/decisions/decisions.md#vegagullborrows) re-based
onto the two CC BY 4.0 workbooks already vendored (`AVONET_Raw_Data` shows all 6 specimens of
`AVONET1_BirdLife`'s *Larus argentatus* are `argentatus/argenteus` while 4 of the 8 specimens of its
*Larus smithsonianus* are from Russia and Japan; AviList v2025b's `Decision_summary` for Proposal
`2025-1136` states that *L. vegae* is sometimes treated as a subspecies of *L. smithsonianus* and
that BirdLife's *L. argentatus* is European Herring Gull alone). The DataZone quotations were
removed and [`birdlife-checklist`](river/requirements/imports/imports.md#birdlife-checklist) moved to
`rejected`

## dependabotAlerts

**GitHub reports 15 Dependabot alerts on `google/birdview`'s default branch, 9 high and 6 moderate, as of the push of 2026-10-13. Not yet triaged**

Status: closed

Owner: unassigned

Closed: 2026-10-14

**done 2026-10-14**: all vulnerabilities reported by `govulncheck` were in `golang.org/x/net`
(bumped `v0.56.0` → `v0.60.0`) and standard-library `net/http` (`go.mod` bumped to `go 1.26.9`).
`govulncheck ./...` now reports zero vulnerabilities

## staleAbaDocs

**Spec and docs still describe the ABA era, or older counts**

Status: closed

Owner: unassigned

Closed: 2026-10-14

**done 2026-10-14**:
[tech.fetchRestrictedInputs](river/requirements/local/tech/delivery.md#fetchrestrictedinputs),
[tech.datasetNeverCommitted](river/requirements/local/tech/delivery.md#datasetnevercommitted),
[tech.goVersionFollowsDeps](river/requirements/local/tech/delivery.md#goversionfollowsdeps),
[tech.localNowPublicLater](river/requirements/local/tech/posture.md#localnowpubliclater),
[tech.pacedInaturalistMapping](river/requirements/local/tech/process.md#pacedinaturalistmapping) and
[product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue)
updated for post-[decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence);
[product.traitsFromAvonet](river/requirements/local/product/dataset.md#traitsfromavonet) qualified to
match
[product.lengthAndWingspanSources](river/requirements/local/product/measurements.md#lengthandwingspansources)'s
three-sheet lookup;
[dataset.scopeMatchesStatusTable](river/requirements/composed/internal/dataset/acceptance.md#scopematchesstatustable),
[dataset.noRarityCodes](river/requirements/composed/internal/dataset/acceptance.md#noraritycodes),
[dataset.allFiveTraits](river/requirements/composed/internal/dataset/acceptance.md#allfivetraits),
[dataset.joinCoversEverySpecies](river/requirements/composed/internal/dataset/acceptance.md#joincoverseveryspecies) and the "no
code" notes in [`acceptance.md`](river/conformance/conformance.md) updated to the 1,082-species derived
scope; `AGENTS.md`, `README.md`, `web/web.go`, [docs/building.md](docs/building.md)
([decisions.speciesUrlOutlivesSpecies](river/requirements/decisions/decisions.md#speciesurloutlivesspecies) bookmark
note), [docs/data.md](docs/data.md) (1,082 counts, withdrawn Böhmer neck derivation,
dropped-species count, [decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence) status) and [docs/using.md](docs/using.md)
(rarity codes sentence) updated

## keptSpeciesEstablished

**Species kept going by people are drawn as established, which [product.declaredExceptions](river/requirements/local/product/dataset.md#declaredexceptions) forbids**

Status: closed

Owner: Sameer

Closed: 2026-10-14

**done 2026-10-14**,
[decisions.escapedBirdsOffIndex](river/requirements/decisions/decisions.md#escapedbirdsoffindex),
[product.escapedBirdsListed](river/requirements/local/product/measurements.md#escapedbirdslisted),
[app.escapedBirdsListedAndServed](river/requirements/composed/internal/app/acceptance.md#escapedbirdslistedandserved). 41
escaped cage, aviary and farm birds, Emu among them, are declared in `status.Exotic`, left off the
index and its controls, and listed at `/excluded`; their pages stay. Long-feral populations such as
Indian Peafowl in Florida and Red Junglefowl on Kauai are not listed

## hbwConsulted

**Register the HBW-BirdLife checklist as consulted, not ingested**

Status: closed

Owner: Sameer

Closed: 2026-10-13

**done 2026-10-13**: [`birdlife-checklist`](river/requirements/imports/imports.md#birdlife-checklist).
Checking its terms found the problem closed above

## europeanHerringGullRow

**European Herring Gull is read from the combined 2022 row**

Status: closed

Owner: Sameer

Closed: 2026-10-13

**done 2026-10-13**,
[decisions.herringGullEuropeanRow](river/requirements/decisions/decisions.md#herringgulleuropeanrow),
[dataset.herringGullFromEuropeanRow](river/requirements/composed/internal/dataset/acceptance.md#herringgullfromeuropeanrow). It
now reads `AVONET1_BirdLife`'s European-only *Larus argentatus*, labeled `measured`

## americanHerringGullRow

**American Herring Gull is labeled `measured` from a three-species row**

Status: closed

Owner: Sameer

Closed: 2026-10-13

**decided 2026-10-13: kept as it is**,
[decisions.herringGullEuropeanRow](river/requirements/decisions/decisions.md#herringgulleuropeanrow).
`AVONET1_BirdLife`'s *Larus smithsonianus* is the narrowest row AVONET has; 4 of its 8 specimens are
tagged American Herring Gull and the other 4 carry no subspecies

## vegaGullDonor

**Vega Gull's donor**

Status: closed

Owner: Sameer

Closed: 2026-10-13

**done 2026-10-13**, [decisions.vegaGullBorrows](river/requirements/decisions/decisions.md#vegagullborrows)
(evidence re-based 2026-10-14 on `AVONET_Raw_Data` and `AviList`). `AVONET1_BirdLife`'s *Larus
smithsonianus* holds the four Russian and Japanese specimens alongside four North American ones, so
Vega Gull borrows that row, as American Herring Gull uses it, and both tiles say *Same measurements
as* the other
([product.borrowedMeasurementsSaySo](river/requirements/local/product/measurements.md#borrowedmeasurementssayso),
[app.sharedMeasurementsDisclosed](river/requirements/composed/internal/app/acceptance.md#sharedmeasurementsdisclosed))

## regionsTrinomials

**`birdview-regions` does not fold iNaturalist trinomials**

Status: closed

Owner: Sameer

Closed: 2026-10-06

**done 2026-10-06**,
[dataset.occurrenceReadersAgree](river/requirements/composed/internal/dataset/acceptance.md#occurrencereadersagree). The rank
reduction moved into `taxonomy.Binomial` and runs inside `taxonomy.Occurrence` *before* either
naming table is consulted, so `dryobates villosus harrisi` reaches `Leuconotopicus villosus` instead
of nothing. The last of the three asymmetries
[decisions.regionJoinNormalizes](river/requirements/decisions/decisions.md#regionjoinnormalizes) found, and the
criterion now asserts the property the three shared — that both readers land on the same AviList
species — rather than the three bugs. The orphan residue was 0.0431% before the fold; what stays is
hybrids, which must never match a species, and subspecies of birds BirdView does not draw

## regionsRenames

**`birdview-regions` applies neither `AviListRenames` nor `CountedAs`**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**done 2026-10-05**,
[decisions.regionJoinNormalizes](river/requirements/decisions/decisions.md#regionjoinnormalizes). Both readers of
the occurrence data now call `taxonomy.Occurrence`, and the join reports every name it could not
match, refusing to write above 0.05% of records. The audit that justified it: 1,402 eBird names, 37
matching nothing, 9,954,362 recoverable records across ten species

## ebirdFirstCounting

**Count eBird alone, and use iNaturalist only where eBird says it is hiding a bird**

Status: closed

Owner: Sameer

Closed: 2026-10-12

Planned 2026-10-09; one change in four parts, in this order. **Done: parts (1) and (2) 2026-10-09**
([decisions.ebirdSilenceNotAbsence](river/requirements/decisions/decisions.md#ebirdsilencenotabsence),
[app.withheldMonthsExplained](river/requirements/composed/internal/app/acceptance.md#withheldmonthsexplained)) — the list
restated and confirmed, 202 cells flagged, the month filter fixed; **parts (3) and (4) 2026-10-12**
([decisions.countEbirdFirst](river/requirements/decisions/decisions.md#countebirdfirst),
[dataset.ebirdCountedInatFillsGaps](river/requirements/composed/internal/dataset/acceptance.md#ebirdcountedinatfillsgaps)) —
eBird counted, iNaturalist only in confirmed gaps, shared names carrying eBird's count,
`WithheldByEBird` derived, scope re-run: 1,083 drawn species to 1,082, Mottled Owl the one to leave.
**(1) A live bug comes first.** GBIF's eBird export applies eBird's published [Sensitive Species
list](https://support.ebird.org/en/support/solutions/articles/48000803210-sensitive-species-in-ebird),
including its *regional and seasonal* entries, so eBird is silent for some species in some regions
and months — and [decisions.monthPresence](river/requirements/decisions/decisions.md#monthpresence)'s month filter
reads that silence as absence. **Painted Bunting is hidden from Florida in January**, the heart of
its Florida season (eBird: 0 records October–March, 12,483 in April), and **Short-eared Owl from New
York in June** (0 in May and June, 3,709 in January). Suppressed region-months must abstain and say
*withheld by eBird*, not count as absent. **(2) Encode the list** for the US and Canada as a
committed table: species, region, date window. Of BirdView's species, 9 are on its global list —
exactly the mainland and Hawaiian entries of `WithheldByEBird` — and **26 more on its regional
list**, among them Long-eared, Short-eared, Burrowing, Boreal and Barn Owls, Golden Eagle, American
Goshawk, King Rail, Loggerhead Shrike, Painted Bunting and Whooping Crane; only Black Rail was
known. Verified against the export: Long-eared Owl has 15 eBird records in the US against 17,015 in
Canada. The list's formatting is irregular (a scrape missed Barn Owl's regional entry), so the table
needs building carefully, and eBird's terms checking before anything derived from it is committed.
**(3) Change what counts.** eBird alone everywhere; iNaturalist only in cells eBird declares hidden
— the 9 globally withheld species (100 presences) and the 57 region cells where eBird is silent all
year (Long-eared Owl in about 30 states, Whooping Crane, Burrowing Owl in the prairie provinces,
Spruce Grouse in New York, Black Rail) — judged on iNaturalist alone and labelled as such. This
drops **985 of the 1,228 presences that rest on iNaturalist today**: 406 species, almost all escapes
and domestic birds (Red Junglefowl in 42 regions, Japanese Quail in 27, Zebra Finch, Indian Peafowl,
Budgerigar, Emu) and out-of-range strays. The figures barely move — median +0.6% — because
iNaturalist is 1.24% of land records. It supersedes
[product.regionAndMonthFilter](river/requirements/local/product/filtering.md#regionandmonthfilter)'s "in
either source", which judges iNaturalist against its own small total so one observation passes.
**(4) Shared names and scope.** With iNaturalist out of the counts, Northern Yellow Warbler loses
all 53,887 records (eBird files them under *Setophaga petechia*), so both halves of a shared name
take eBird's shared count and regions, as
[product.namesRecordsFiledUnder](river/requirements/local/product/presentation.md#namesrecordsfiledunder)
already describes. `WithheldByEBird` is derived from the list rather than kept by hand, which
removes **Desertas Petrel**: it is not on eBird's list, so its missing records are probably a naming
issue, the error Blue-billed White-Tern was. And `birdview-status` must be re-run to see which
species leave scope without iNaturalist recurrence; the six mainland globally withheld species
probably need declaring under
[product.declaredExceptions](river/requirements/local/product/dataset.md#declaredexceptions), as the
three Hawaiian ones already are

## seaShareDenominator

**Restore the share at sea on an off-land denominator**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**done 2026-10-05**,
[decisions.honestSeaDenominator](river/requirements/decisions/decisions.md#honestseadenominator). Sea totals are now
every bird on open water in the box: North Atlantic 12,986,514 against the 429,535 shipped.
`Commonest` moved onto the same table the index divides, so the two pages cannot disagree again, and
**45 species peak at sea**. Remaining: the figure is *on water* rather than *at sea*, overstating by
~3% through estuaries, and a WKT polygon would fix that if it ever matters

## shoreDistance

**Is there a distance from shore that tightens the marine boxes?**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**answered 2026-10-05**, no: distance is the wrong instrument and there is no gradient to tune.
Composition does not taper offshore, it flips between the band holding coastline and the band that
does not — 4.9% off land and Northern Cardinal at one step, 100% off land and pure tubenoses at the
next. GADM membership does the job exactly and for free. Written up under
[decisions.seaShareDiffers](river/requirements/decisions/decisions.md#seasharediffers)

## pelagicExceptionWording

**Reword the four pelagic exceptions in [product.declaredExceptions](river/requirements/local/product/dataset.md#declaredexceptions)**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**done 2026-10-05** with [decisions.seaShareDiffers](river/requirements/decisions/decisions.md#seasharediffers).
They said the derivation sees these birds rarely "because almost nobody is on the water where it
is", which stated a measurement nobody made: the recurrence test runs on `gadmGid`, GBIF has no
`gadmGid` for open ocean, and `DatesIn` has no coordinate-box form, so pass 2 has never asked the
water anything. Each now says the records are at sea *where the test cannot yet look*, and names
what the derivation does see on land. **The exceptions stand** — whether these species would clear
the bar unaided remains unknown, and that is now what the table says

## vendorFoxWingspan

**Retrieve, hash and vendor `fox-wingspan`; write its `PROVENANCE.md`**

Status: closed

Owner: unassigned

Closed: 2026-10-04

done: `spec/sources/foxwingspan/PROVENANCE.md` exists, `spec/check/pins.py` verifies the hash, and
the ingest reads it for 300 measured wingspans

## writeAcceptance

**Write `acceptance.md` — Gate 2, before any code**

Status: closed

Owner: unassigned

Closed: 2026-10-04

done: 68 criteria, and Gate 2 passed long before the current work

## scopeChangeUrls

**Decide what happens to a URL when the derived scope changes**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**done 2026-10-05**,
[decisions.speciesUrlOutlivesSpecies](river/requirements/decisions/decisions.md#speciesurloutlivesspecies) and
[product.undrawnSpeciesAnswer](river/requirements/local/product/presentation.md#undrawnspeciesanswer).
`/species/<id>` for a bird the status table classified but left out of scope now answers **404 with
the bird named and its measured reason**, covering **328 of the 334 species** the derivation
rejected — 124 vagrant, 167 absent, 37 historical; the other six have no AviList row, so no name and
no stable id. [decisions.compareUrlContract](river/requirements/decisions/decisions.md#compareurlcontract)'s *name what was lost* carries over; its **200 does
not**, because a comparison minus one bird is still a comparison and a detail page minus its bird is
nothing. 410 was rejected for overclaiming: scope is regenerated, so a bird out today can be in
after the next run. Cost a tenth column in `data/status.tsv` — the date last recorded — without
which "historical" could be asserted and not shown

## abaDecision

**ABA has not replied. Decide between chasing the permission and publishing a derived list**

Status: closed

Owner: Sameer

Closed: 2026-10-02

decided: stop waiting, use public data. Names moved to AviList
([decisions.avilistReplacesAba](river/requirements/decisions/decisions.md#avilistreplacesaba)); **scope is what
remains**

## derivedScope

**Replace ABA scope with a list BirdView derives and owns**

Status: closed

Owner: Sameer

Closed: 2026-10-05

**done 2026-10-05, and this was the deployment blocker.**
[decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence): scope is recurrence,
not abundance. `birdview-ingest` reads the committed [`data/status.tsv`](data/status.tsv);
`internal/aba` is deleted; nothing reads `fetched/`; the ABA credit is gone from all three footers
because nothing on a page comes from it. **1,083 species in 99 families**, up from 839 — 830 of the
old list kept on measured evidence, 9 kept by hand under
[product.declaredExceptions](river/requirements/local/product/dataset.md#declaredexceptions), and the
rest admitted because they recur. Every input the build reads is now CC BY 4.0 or the project's own
work

## abaPermission

**Ask ABA for written permission to redistribute the checklist**

Status: closed

Owner: Sameer

Closed: 2026-10-02, superseded by abaDecision

**sent 2026-09-27**, awaiting reply

## neckFlightPosture

**Decide the neck's flight posture**

Status: closed

Owner: Sameer

Closed: 2026-09-23

done, [decisions.foldedNeckAsS](river/requirements/decisions/decisions.md#foldedneckass)

## cervicalVertebrae

**Investigate cervical vertebra counts as an anchor for the neck model**

Status: closed

Owner: unassigned

Closed: 2026-10-04

answered twice, and both answers are no. As a **calibration** anchor: counts are dimensionless and
the trunk's are conserved, so they cannot do it;
[`bohmer-neck`](river/requirements/imports/imports.md#bohmer-neck) measures neck *lengths* instead and now
calibrates [product.trunkFromMass](river/requirements/local/product/diagram.md#trunkfrommass). As a
**display** device — one dash per vertebra in the neck stroke — the neck is too short to carry them,
measured 2026-10-04 over all 839 species with each bird filling its box: the median neck is **14.8px
on the detail page and 7.8px on a tile**, which at a typical fourteen cervicals is **1.06px per
vertebra**. Only American Flamingo (76px), Trumpeter Swan (68px) and Great Blue Heron (65px) reach
even 4px per vertebra, and only on the detail page. Two further blocks if the geometry had worked:
dash style already carries provenance
([product.measuredVersusModeled](river/requirements/local/product/measurements.md#measuredversusmodeled)),
so dash *count* would overload the one mark that says "not a measurement"; and Böhmer covers 103
species against BirdView's 839, so ~88% of counts would be invented

## cubeClearanceTest

**Promote the cube/crossbar clearance invariant from prose into a test over the real dataset**

Status: closed

Owner: unassigned

Closed: 2026-10-04

done 2026-10-04: `TestTileCubeNeverReachesTheCrossbar` asserts it over 839 species at both scales
and all three metrics, and **logs the tightest margin** (33–41px) rather than asserting a figure
read off a run. A boolean check was tried first and rejected as too weak: the cube is bottom-left
and the crossbar upper-middle, so only a gross change breaks the conjunction

## comparisonSort

**Add a Sort by control to the comparison view**

Status: closed

Owner: Sameer

Closed: 2026-10-01

built, `acceptance.comparisonSortRewritesUrl`

## massWaterCube

**Decide whether mass gets an equal-mass cube of water drawn in the diagram**

Status: closed

Owner: Sameer

Closed: 2026-10-01

built, [decisions.massAsWaterCube](river/requirements/decisions/decisions.md#massaswatercube)

## cubeColor

**Give the mass cube a colour that is not the crossbar's**

Status: closed

Owner: Sameer

Closed: 2026-10-02

resolved the other way round: the **crossbar** moved to green `#4ade80`, because the cube's blue
depicts the water and should keep it. The recolour also fixed a live 7:1 violation, the labels
sharing that colour being text

## massOneUnit

**Mass units switch at 16 oz, so one section can print `14.5 oz` beside `1.2 lb`**

Status: closed

Owner: unassigned

Closed: 2026-10-04

done 2026-10-04,
[product.oneUnitInComparison](river/requirements/local/product/presentation.md#oneunitincomparison) and
[app.massInOneUnit](river/requirements/composed/internal/app/acceptance.md#massinoneunit): the mass unit is now a
property of the comparison **scope** — a section or the whole set on the index, following the scale
setting; the birds named in the address on the comparison page — and the **smallest** bird in the
scope chooses it. A swan beside a sparrow reads `390.5 oz` and `0.93 oz`; two large birds keep
pounds. Taking the largest instead was tried and rejected: it crushes a 27 g sparrow to `0.1 lb`

## staleDocs

**`README.md` and `docs/` do not describe the current product**

Status: closed

Owner: Sameer

Closed: 2026-10-04

done 2026-10-04. `using.md` rewritten (it said Global was the default scale, the opposite of the
page, and documented none of Regions, Diet and Habitat, compare, `/added` or the served spec);
`building.md` had a mangled code fence rendering four paragraphs of prose as code on the served
page, listed two of six commands and eight of fourteen packages, and said the ABA permission request
was "drafted and unsent" when it was sent 2026-09-27; `data.md` claimed "Taxonomy is ABA's" two
paragraphs after saying every name comes from AviList. README gained the GBIF row and the
[decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence) status.
[product.selfDescriptionStaysTrue](river/requirements/local/product/presentation.md#selfdescriptionstaystrue)
keeps the reading gate: none of this was catchable by
[app.creditsComplete](river/requirements/composed/internal/app/acceptance.md#creditscomplete), which compares counts and
credits, not whether prose is true

## deadSwatchRules

**Delete the dead `.sw.*` swatch rules in `styles.css`**

Status: closed

Owner: unassigned

Closed: 2026-10-04

done 2026-10-04: eight rules removed, no template has emitted `class="sw …"` since
[decisions.perSectionDefault](river/requirements/decisions/decisions.md#persectiondefault)

## classicViewFate

**Keep, change, or retire the classic view at /classic**

Status: closed

Owner: Sameer

Closed: 2026-10-27, retired by Sameer

The index moved to `/classic` on 2026-10-26, unchanged, with its own links, `/now`, compare mode
(`/compare`), and the guide's examples (`docs/using.md`'s Some things to try) pointing at it. It is
not linked from the home page except in the credits. Decide whether it stays, and if it goes, what
replaces compare mode and the guide's examples. Either way, the requirements still say "the index"
in about 37 places; [product.nextView](river/requirements/local/product/presentation.md#nextview) says that now means the classic view, but a pass
should name the classic view or the home page in each. `docs/using.md` also still describes the
classic view's panels (Regions and months, Presentation) as the way in.

Closed 2026-10-27: the owner removed the classic view, `/compare`, `/now`, and pick mode
([decisions.classicViewRemoved](river/requirements/decisions/decisions.md#classicviewremoved)). The home page's pins replace compare mode, the guide's examples and panels now describe the
home page, and the requirements that only the classic view satisfied are withdrawn; the rest name
the home page.

## togglesStartSelected

**Tapping a month or region when all are selected removes it**

Status: closed

Owner: Sameer

Closed: 2026-10-27

All four simulated readers, on both revisions, tapped October or New York and lost it, because
everything starts selected and a tap drops one ([product.regionAndMonthFilter](river/requirements/local/product/filtering.md#regionandmonthfilter)); three of the
four built the address by hand instead. Karen's wording complaint
([#1](https://github.com/Sajmani/birdview/issues/1)) was the same problem seen from the help text.
One answer: when everything is selected, a tap on one item selects only it, as Only does, and
later taps add and remove. That changes the requirement, and families too. The home page adopted
this rule on 2026-10-26 ([product.nextView](river/requirements/local/product/presentation.md#nextview)); what is left is the classic view, if it stays
([classicViewFate](#classicviewfate)).

Closed 2026-10-27: the classic view went ([decisions.classicViewRemoved](river/requirements/decisions/decisions.md#classicviewremoved)), so the home page's rule is the only one left.

## compareNumbersUnreadable

**The comparison's numbers cannot be read on a phone**

Status: closed

Owner: unassigned

Closed: 2026-10-27

Both phone readers, on both revisions, could not read the length, wingspan, and mass labels inside
the comparison's drawings, and opened each bird's page instead
([product.comparisonOneScale](river/requirements/local/product/presentation.md#comparisononescale)). Show the three numbers as text under each panel, or scale the
labels with the drawing. The home page writes the three numbers as text under every drawing;
what is left is `/compare`, which the classic view's compare mode reaches
([classicViewFate](#classicviewfate)).

Closed 2026-10-27: `/compare` went with the classic view ([decisions.classicViewRemoved](river/requirements/decisions/decisions.md#classicviewremoved)); the home page's comparisons, made
with pins, write the three numbers as text under every drawing.

## wingspanSectionWidth

**Per-section scale under Wingspan is not bounded in total length**

Status: closed

Owner: Sameer

Closed: 2026-10-27

Found 2026-10-19 while setting Bill and Tail's default scale
([product.scaleToggle](river/requirements/local/product/diagram.md#scaletoggle)): with 15% sections, one
wingspan section runs from the 146 mm Elf Owl to the 1,789 mm Emu, 12.3× in total length, because a
flightless bird's short wings sort it among small owls. Length sections stay within 1.1× and mass
within 3.1×. Either Wingspan should default to Global as Bill, Tail, and Frequency do, or flightless
birds need handling in the wingspan sort.

Closed 2026-10-27: per-section scale went with the classic view
([decisions.classicViewRemoved](river/requirements/decisions/decisions.md#classicviewremoved)); the home page draws
every bird to one scale, so no section's width decides a scale.

## countyRegions

**Regions down to counties, coded as the data codes them**

Status: closed

Issue: [#11](https://github.com/Sajmani/birdview/issues/11)

Owner: Sameer

Closed: 2026-11-28. Steps 1–5 completed and deployed live on `birdview.site` with `-counties` enabled (all 64 US states/DC and Canadian provinces/territories, 3,441 counties and census divisions, unified Place control in PR #16, and two-stage Here county lookup in PR #17). Remaining Step 6 (Seas / Marine Regions) was handed off to [worldwideExpansion](#worldwideexpansion) as Milestone 1 of [#27](https://github.com/Sajmani/birdview/issues/27) under umbrella [#23](https://github.com/Sajmani/birdview/issues/23).

[decisions.regionCodesFromData](river/requirements/decisions/decisions.md#regioncodesfromdata) names regions by GADM code on land and Marine Regions id at sea, and
redirects every value BirdView wrote before. Step 1, land regions by GADM code with postal codes
and island names redirecting, was done 2026-11-03. Left, in order:

2. *Done 2026-11-03:* both downloads recorded in `data/gbif-downloads.tsv` (New York counties,
   10.15468/dl.ttkwue; uncoded cells, 10.15468/dl.4jngjn). The uncoded cells turned out to be mostly
   inland and near-shore water, not open sea: lakes, rivers, and bays GADM leaves out, with Lake
   Saint-Louis at Montreal the busiest cell. Step 6 handed off to [#27](https://github.com/Sajmani/birdview/issues/27) to separate inland, coastal, and open water.
   Original plan: **a GBIF download** in place of per-region queries, which county scale would multiply about
   fortyfold and which is kinder to GBIF: species by county by month for New York, and species by
   grid cell by month for records with no GADM code, offshore. Needs a GBIF account and SQL download
   access; each download has a DOI to cite, which changes [imports.gbif](river/requirements/imports/imports.md#gbif) and the credits.
3. *Done 2026-11-03 (eBird only):* 63 units, 112 k to 4.9 M eBird records each; at today's rule a
   county lists 235 to 410 species, 9% of listings on fewer than 5 records; 50 species reach a county
   list but not the state's, cage birds and vagrants; NYC's five counties together list 428 of the
   state's 450, so in dense counties the share ordering matters more than the set; ~40 MB of
   presence for the US by county. Details in [notes: The New York county spike](river/notes.md#the-new-york-county-spike).
   **Answered 2026-11-03** ([decisions.countyListingRule](river/requirements/decisions/decisions.md#countylistingrule)): a floor of 5 records over all years
   with the state list required, counties narrowing and ordering like states, and per-state tables
   for the server; alternatives to the floor parked in [countyFloorRevisit](#countyfloorrevisit). The questions as asked:
   - *Minimum record count:* a fixed floor (5 or 10 records) or one per year, since records
     accumulate over decades.
   - *Vagrants:* whether a county listing also requires the bird to be on its state's list, or to
     recur as [product.scopeIsRecurringAvifauna](river/requirements/local/product/dataset.md#scopeisrecurringavifauna) requires, rather than only to reach a count.
   - *What a county view is for:* narrowing the set, or chiefly ordering it by local share; it
     shapes the picker more than the bar does.
   - *Storage and delivery:* about 40 MB for the US, which the server cannot embed as it does
     today: per-state files loaded on demand, or a compact binary table.
   - *Loose ends:* the download's eBird total is 2.6% under October's state table, unexplained; and
     GADM's Lake Ontario unit takes in shoreline (American Robin is its sixth-commonest bird).
   Original plan: a New York spike on that data: records per county, file size, and a minimum record count for
   small counties, where one record per million is less than one record.
4. *Prototype done 2026-11-03:* New York's county table (now `data/county-presence/USA.33_1.tsv.gz`, built
   by `birdview-regions -counties`), joined by the ingest and served as regions; a **County**
   setting follows Region when New York or its counties are chosen. Left: searching counties by name,
   since the setting lists 63 alphabetically; Here to a county, which needs step 5; how the setting
   scales to Texas's 254; and the remaining states' downloads and tables, and Canada's census
   divisions (the owner's call, 2026-11-03). Served only with `-counties` until then
   ([decisions.countiesBehindFlag](river/requirements/decisions/decisions.md#countiesbehindflag)).
   Original plan: a county picker prototype (drill-down, search, Here to a county) on the New York data, sized so
   no link lists many county codes.
   **Grouping counties is deferred** (the owner, 2026-11-09): Region is for narrowing to the birds
   one is likely to see, Here does that from where one stands, and a traveler looks up the
   destination, so groups of counties do not help; finding a county by name and Here to a county
   do. Compared before deferring: NYSOA's ten Kingbird regions (New York only, which makes them a
   special case); clusters of counties by shared species, which on all listings sort counties by
   how well birded they are and on commoner birds alone find the coast, the Adirondacks, and the
   North Country but leave a 30-county remainder; and Bird Conservation Regions, uniform across the
   continent but four or five to a large state.
   **In progress 2026-11-12: every state and province in one download.**
   `data/gbif-queries/us-ca-counties.sql` widens the New York query to `level0gid IN ('USA', 'CAN')`;
   the owner requested it from GBIF's website, and it is fetched and recorded with
   `birdview-gbifdownload -key` once it finishes. The first request, 0002857-261110092616502,
   returned no rows: GBIF's 2026-11-10 snapshot renamed occurrence status `PRESENT` to `DETECTED`,
   found by two probe downloads (0002893-… and 0002968-…, none of them read or recorded). Rerun
   today, `ny-counties.sql` and `offshore-cells.sql` would also return nothing. **Fetched
   2026-11-12** as 0004730-261110092616502 (10.15468/dl.g5frng, 8.0 M rows): 51 states with DC and
   13 provinces and territories, 3,148 US counties and 293 Canadian units, which match the census
   divisions. `birdview-regions -counties … -state all` builds all 64 tables, **39 MB** (Texas 3.2 MB),
   kept out of the repository until the decision below. **Measured, joined as the prototype joins New York:**
   `species.json` grows from 14.7 MB to 213 MB (18.7 MB gzipped), the server from 65 MB to 910 MB
   resident, and a Texas page from 0.04 s to 0.76 s; Cloud Run's default is 512 MiB. Kept gzipped,
   one per state ([decisions.countyTablesCompressed](river/requirements/decisions/decisions.md#countytablescompressed), the owner, 2026-11-12). **All 64 committed
   2026-11-12**, 11 MB, with counties held apart from the species ([decisions.countiesServedApart](river/requirements/decisions/decisions.md#countiesservedapart)):
   `species.json` is 10.5 MB and `counties.gob.gz` 10.2 MB; with `-counties` the server is 170 MB
   resident against 63 MB without, and a Texas page with every bird takes 0.16 s. **Unified Place
   search done 2026-11-21** ([decisions.placeControlUnifiesRegionsAndCounties](river/requirements/decisions/decisions.md#placecontrolunifiesregionsandcounties)):
   one **Place** setting replaces Region and County, with live search over all 74 regions and
   3,441 counties (`/places.json`, states ranked ahead of counties, top 12 always shown, state/county
   replacement, cross-state county sets, no-JS `place=` fallback, and a collapsed *"Browse states,
   provinces, and seas"* disclosure).
5. *Done 2026-11-21* ([decisions.herePinpointsCountyTwoStage](river/requirements/decisions/decisions.md#herepinpointscountytwostage)):
   all 64 per-state county and census-division boundary files (`data/county-boundaries/<state>.json.gz`,
   683 KB total compressed, largest 157 KB) generated by `birdview-boundaries -counties` from
   hash-pinned U.S. Census 2021 1:5m county boundaries and Statistics Canada 2021 census-division
   boundaries (inverse-projected from EPSG:3347). Served immutable at `/boundaries/<hash>/<state>.json`
   when `-counties` is enabled; `here.js` resolves state first from preloaded `region-boundaries.json`
   and then fetches that single state's county file to pinpoint the county (falling back to the state
   on water/outside polygons), with U.S. Census Bureau and verbatim Statistics Canada attribution in
   the home page footer. `-counties` is live on `birdview.site`.
6. Seas: moved to [#27](https://github.com/Sajmani/birdview/issues/27) under [#23](https://github.com/Sajmani/birdview/issues/23) ([worldwideExpansion](#worldwideexpansion)). Adopt [imports.marine-regions](river/requirements/imports/imports.md#marine-regions), assign the download's offshore grid cells to its
   areas while building the data, replace the five sea boxes, and redirect their names. Asking VLIZ
   about serving its boundaries gates only Here at sea, the one use that sends them to readers.

## testersAskedBack

**Ask the first readers back to the new home page**

Status: closed

Owner: Sameer

Closed: 2026-11-28. Sameer confirmed the readers were asked back to try `birdview.site` ([homeSpeckScale](#homespeckscale)).

Ryan, Karen, and Joe gave the first feedback (2026-10-25), and Shai Mitra is also to be asked; none
has seen the home page that answers it. They were deliberately not contacted while the redesign
was in progress. Ask them to try birdview.site on a phone and a laptop, with the same questions as
before, and record what they say under [scalableInterface](#scalableinterface).

## scalableInterface

**The interface is sized for North America by state, not for the world by county**

Status: migrated

Issue: [#28](https://github.com/Sajmani/birdview/issues/28)

Owner: Sameer

Migrated: 2026-11-28 to [#28](https://github.com/Sajmani/birdview/issues/28).

The dataset can grow to the whole world (about ten times the species) and to county-sized regions
(a hundred times the regions or more). The interface would not survive either: every region is a
chip listed under its zone, every family a chip under its order, the index is one scroll of every
tile, and the Presentation panel explains everything at once.

The first readers' feedback (2026-10-25) says it is already too much at 1,041 species and about 75
regions. Ryan found it "pretty intimidating with all of that text" and suggested a simpler interface
that just compares stick figures, picked from a list or a search bar; advanced filters behind a menu,
as in the iNaturalist app; and the explanations on their own page, as in the Sibley app. Joe doubted
the average field birder wants "so much info". Karen and Ryan both hit the phone layout
([#2](https://github.com/Sajmani/birdview/issues/2), fixed by
[product.fitsAPhone](river/requirements/local/product/presentation.md#fitsaphone)).

A redesign needs a decision first. The panels already start closed
([product.collapsibleControls](river/requirements/local/product/presentation.md#collapsiblecontrols)), and the 2026-10-25 prose pass cut the page text; beyond that,
from smallest to largest: move Presentation to the guide and leave a one-line key, or make
search-and-compare the landing view and the full index the advanced one. Region choice at county scale needs search or a map, not chips.
The search box ([product.searchBox](river/requirements/local/product/filtering.md#searchbox), [#3](https://github.com/Sajmani/birdview/issues/3)) is the first
step, done 2026-10-25. Next, decided 2026-10-25: move Presentation to the guide and leave a one-line
key (option (a)); option (b) waits for a discussion of options and for
[simulatedUserTests](#simulatedusertests).
[tightenProse](#tightenprose) is the text half of the same complaint.

Done 2026-10-26, option (b), by the owner's call and without the simulated comparison: the one-set
view built at `/next` became the home page ([product.nextView](river/requirements/local/product/presentation.md#nextview)), with search-and-pin, one
scale, a Show setting, and each setting on one count line; the index stayed a day as the classic
view at `/classic` and was removed 2026-10-27. Deployed as `82821a6`. Left: region choice at
county scale (search or a map, not chips) and the worldwide dataset;
[homeSpeckScale](#homespeckscale) followed from the redesign and is closed.

## simulatedUserTests

**Test the interface with simulated users**

Status: migrated

Issue: [#38](https://github.com/Sajmani/birdview/issues/38)

Owner: Sameer

Migrated: 2026-11-28 to [#38](https://github.com/Sajmani/birdview/issues/38).

Agents given a persona and a task drive the site in headless Chrome, at phone and laptop widths,
and report what they did, where they got stuck, and their answer with a confidence; answers are
scored against expected ones, as in River's concept suite (`usertests/concepts` in River). Personas:
a new birder on a phone, an experienced field birder, an ornithologist, someone outside North
America. Tasks such as: which is bigger, a Cooper's Hawk or an American Crow; which birds are around
you in October; compare three ducks; what does a dashed line mean.

Calibrate before trusting it: run it against `4f25193`, the revision the first readers saw, and see
whether the simulated users report what they did (the phone layout, the density, the missing
search). Then use it to compare designs.

Built and first run 2026-10-25 ([usertests/](usertests/README.md),
[summary](usertests/results/2026-10-25/summary.md)): four readers on `4f25193` and on
`b3b2f93`. The old run found the missing search, the density, and the backwards month toggle, but
saw the phone overflow only weakly; mean ease rose from 2.25 to 3.1. Left: run it before and after
Presentation moves to the guide, and decide whether results stay in the repository. Since
2026-10-27 the classic view is gone, so the run is the home page (`/`) against `4f25193` and
`b3b2f93`; the readers' tasks will need new instructions for pins and the Show setting.

## homePageReaderFeedback

**A reader's suggestions for the home page, 2026-10-30**

Status: migrated

Issue: [#31](https://github.com/Sajmani/birdview/issues/31)

Owner: Sameer

Migrated: 2026-11-28 to [#31](https://github.com/Sajmani/birdview/issues/31).

Feedback from a reader of the home page ([product.nextView](river/requirements/local/product/presentation.md#nextview)), relayed by the owner:

1. **Month:** say that several months can be chosen ("click as many as you want").
2. **Tile layout:** move length, wingspan, and mass up beside or below the name, above the stick
   figure, since they are what the page is for; move the banding codes and Latin name below the
   line. Set the measurements in a face designed for small text ("old eyes"). **Layout done
   2026-10-30, revised 2026-10-31** ([decisions.tileNumbersFirst](river/requirements/decisions/decisions.md#tilenumbersfirst),
   [decisions.tileMeasurementLines](river/requirements/decisions/decisions.md#tilemeasurementlines)). **Type
   enlarged 2026-11-01**: nothing below 13px, measurements in the system sans-serif with even-width
   figures ([decisions.textSizeFloor](river/requirements/decisions/decisions.md#textsizefloor)). Left: whether a bundled legibility face such as Atkinson
   Hyperlegible is worth an `imports.md` entry, and whether the measurements, still the dim gray,
   should be full-contrast ink.
3. **Pins:** keep the pinned bird at the top of the results as a reference, whatever the Show
   setting. **Done 2026-11-01** as the Pinned group ([decisions.pinnedGroupLeads](river/requirements/decisions/decisions.md#pinnedgroupleads)).
4. **Mass cube:** at first it looked like a button for a 3-D view, and among similar birds (gulls)
   the cubes were all about the same size, so their meaning did not come through. Show the hover
   text sooner, or draw a vessel of water (a fish tank, a water-cooler bottle) so the volume reads
   as water ([decisions.massAsWaterCube](river/requirements/decisions/decisions.md#massaswatercube); compare
   [massAsLine](#massasline)).
5. **iNaturalist link on every tile** (the owner's addition), not only on the detail view
   ([product.inaturalistLink](river/requirements/local/product/presentation.md#inaturalistlink)). The
   tile is one link to the detail view, so this one must be a sibling, like the pin. **Not with
   iNaturalist's logo:** its Terms of Use name "the iNaturalist Bird Logo Design" as a trademark
   and grant "no right or license to reproduce" it, and
   [inatterms](river/requirements/imported/inaturalist.org/inatterms/inatterms.md) adopted iNaturalist on
   the finding that BirdView names it in words rather than reproducing a logo. Use a word or a
   glyph of BirdView's own, unless iNaturalist grants permission in writing. **Done 2026-10-30**,
   as the word **iNat**, in the tile's lower-right corner since 2026-10-31. Replaced 2026-11-01 by
   an **eBird** link ([decisions.ebirdLinkReplacesInaturalist](river/requirements/decisions/decisions.md#ebirdlinkreplacesinaturalist)).

The reader also asked what "1 in 6,322 species observations" in New York means, so the line does
not explain itself ([product.shareOfRecords](river/requirements/local/product/presentation.md#shareofrecords)).

## massUnitConsistent

**A bird's mass changes unit between pages**

Status: migrated

Issue: [#32](https://github.com/Sajmani/birdview/issues/32)

Owner: unassigned

Migrated: 2026-11-28 to [#32](https://github.com/Sajmani/birdview/issues/32).

The unit follows the birds on screen, so the Mallard is 29.8 oz on the home page and 1.9 lb when
pinned or on its own page. Four of eight readers on 2026-11-01 tripped on it. Decide whether one
bird should read the same everywhere ([product.imperialByDefault](river/requirements/local/product/presentation.md#imperialbydefault)).

## harnessOpensSettings

**The simulated readers cannot open the home page's settings**

Status: migrated

Issue: [#38](https://github.com/Sajmani/birdview/issues/38)

Owner: unassigned

Migrated: 2026-11-28 to [#38](https://github.com/Sajmani/birdview/issues/38).

`usertests/tools/page --open` knows only the classic view's panel names and `shot` cannot click, so
no reader on 2026-11-01 could open Month, Region, Units, or Names, and each reported the settings
broken. Teach `page` to open a `<details>` setting by its name, and say so in `prompt.md`, which
also still tells readers the find box sends `q=` rather than `find=`.

## ebirdTermsUnread

**eBird's terms of use are not vendored, and the eBird link was adopted without reading them**

Status: migrated

Issue: [#40](https://github.com/Sajmani/birdview/issues/40)

Owner: Sameer

Migrated: 2026-11-28 to [#40](https://github.com/Sajmani/birdview/issues/40).

[product.ebirdLink](river/requirements/local/product/presentation.md#ebirdlink) links to eBird species pages and copies nothing, which
needs no license. But iNaturalist's adoption read and transcribed its terms
([inatterms](river/requirements/imported/inaturalist.org/inatterms/inatterms.md)), and eBird's never
were. Vendor eBird's terms of use under `third_party/`, transcribe what binds a site that links to
it, and record the finding as `inatterms` did. Until then, anything more than a link (a logo, an
embedded map or photograph, a lookup against eBird's API) waits.

## cleanupLeftovers

**Two criteria from the classic-view cleanup need a second look**

Status: migrated

Issue: [#47](https://github.com/Sajmani/birdview/issues/47)

Owner: unassigned

Migrated: 2026-11-28 to [#47](https://github.com/Sajmani/birdview/issues/47).

Found by the 2026-10-27 cleanup. The honestRevalidation criterion says every response carries an
ETag, which is untrue for `/?month=now` (bare `/` has carried one since
[decisions.homeShowsEveryMonth](river/requirements/decisions/decisions.md#homeshowseverymonth)); correct the wording. Some Habitat and Diet
criteria are now decided only through [app.nextViewDrawsOneSet](river/requirements/composed/internal/app/acceptance.md#nextviewdrawsoneset); check that each still has a test
that fails when its behavior breaks.

## tightenProse

**Tighten all prose and page text; less is more**

Status: migrated

Issue: [#39](https://github.com/Sajmani/birdview/issues/39)

Owner: Sameer

Migrated: 2026-11-28 to [#39](https://github.com/Sajmani/birdview/issues/39).

Second pass 2026-10-25, on what readers see: the page templates, the text built in Go
(`main.go` notes, verdicts, tooltips, `/added` and `/excluded`), the region grouping notes, and
`docs/using.md`. Design reasoning left the pages for river/; two requirements were amended to
allow it ([product.labeledDetailDiagram](river/requirements/local/product/measurements.md#labeleddetaildiagram)'s cube and folded-neck notes). First pass done 2026-10-20: README, AGENTS.md, CONTRIBUTING, CHANGELOG, the four guides, every
product and tech requirement, `app.md`, and the page templates, about 30% shorter overall. Left:
`decisions.md` and `acceptance.md` (history and verification records; decide whether to tighten
them at all), `imports.md`, `notes.md`, `arch.md`, `bindings.md`, code comments, and page
text built in Go, chiefly `cmd/birdview/main.go` (group notes, the undrawn page's verdicts, region
and category row details, record-ratio tooltips, tile notes, and the `/added` and `/excluded`
intros) and the grouping notes in `internal/region/region.go`. Several of those strings are
asserted by tests; grep before editing.

## oneVersionRecord

**Record each imported source's version in imports.md only**

Status: migrated

Issue: [#47](https://github.com/Sajmani/birdview/issues/47)

Owner: Sameer

Migrated: 2026-11-28 to [#47](https://github.com/Sajmani/birdview/issues/47).

River's decision `requirementsReadme` puts a source's version in `imports.md` and leaves
`PROVENANCE.md` with retrieval details and the hash. `aba` and `naturalearth` still carry their own
`Version` row in `PROVENANCE.md`, a second record of the same fact; drop it there, keeping any
detail `imports.md` lacks (the ABA species count, Natural Earth's `VERSION.txt` evidence). Versions
inside file names and URLs stay, since they are the files' names.

## massLabelPlacement

**labeledDetailDiagram says two different things about where the mass label goes**

Status: migrated

Issue: [#47](https://github.com/Sajmani/birdview/issues/47)

Owner: Sameer

Migrated: 2026-11-28 to [#47](https://github.com/Sajmani/birdview/issues/47).

[product.labeledDetailDiagram](river/requirements/local/product/measurements.md#labeleddetaildiagram)
says total length and mass are labeled below the tail tip, and later that mass is labeled under its
cube, not in the stack under the tail. Found during the prose pass; it predates it. Check what the
page does, and correct the statement that is wrong.

## craniumAtLargeMass

**The cranium model overdraws the largest birds, and one is now in scope**

Status: migrated

Issue: [#42](https://github.com/Sajmani/birdview/issues/42)

Owner: Sameer

Migrated: 2026-11-28 to [#42](https://github.com/Sajmani/birdview/issues/42).

[product.craniumFromMass](river/requirements/local/product/diagram.md#craniumfrommass) said its
overestimate at large mass cost nothing because the heaviest bird in scope was 11 kg. Emu is now in
scope at 34 kg and draws a 243 mm cranium. Check it against a measured emu skull, and if it is far
off, fit or cap the coefficient.

## sexSpecificDrawings

**Separate drawings for males and females are not supported by the data; investigated 2026-10-18 and deferred**

Status: migrated

Issue: [#45](https://github.com/Sajmani/birdview/issues/45)

Owner: Sameer

Migrated: 2026-11-28 to [#45](https://github.com/Sajmani/birdview/issues/45).

Mass is the blocker: it is pooled per species in every vendored source, and head, body, and the mass
cube are modeled from it
([product.craniumFromMass](river/requirements/local/product/diagram.md#craniumfrommass),
[product.trunkFromMass](river/requirements/local/product/diagram.md#trunkfrommass)), so per-sex bill,
wing, and tail on a shared body would draw a bird nobody measured
([product.tileMarksModeled](river/requirements/local/product/measurements.md#tilemarksmodeled)). What
exists: AVONET's unused `AVONET_Raw_Data` sheet sexes each specimen for bill, wing chord, secondary,
tail, and tarsus, but only **213 of 1,082** drawn species have five or more of each sex, and **9 of
61** drawn raptors; Fox's sex-specific wingspan columns are filled for **2** drawn species. Where
samples suffice, raptor females run larger in wing chord (Sharp-shinned Hawk +15%, Peregrine +9%)
and males larger in grackles, cowbirds, Ruff, and pheasant (+11–22%); a 5–9% gap in a passerine from
five specimens per sex is likely noise. **Leads for sex-specific mass, none checked:** Myhrvold et
al. 2015's amniote database (believed public domain, with a figshare copy; license and coverage
unverified). Lislevand et al. 2007 and Ecology's data papers generally sit on **Wiley, which
BirdView may not read**
([decisions.ricklefsProhibited](river/requirements/decisions/decisions.md#ricklefsprohibited)); check where any
candidate is hosted before touching it. Dunning's handbook and Birds of the World are closed. A
cheaper step that needs no new source: per-sex wing chord and tail as numbers, with specimen counts,
on the detail page

## nonTextContrastCheck

**WCAG 1.4.11 has no check**

Status: migrated

Issue: [#36](https://github.com/Sajmani/birdview/issues/36)

Owner: Sameer

Migrated: 2026-11-28 to [#36](https://github.com/Sajmani/birdview/issues/36).

[app.pagesMeetNonTextContrast](river/requirements/composed/internal/app/app.md#pagesmeetnontextcontrast) is uncovered: the
stylesheet checks skip shapes on purpose and the rendered check measures text only. Extending the
rendered check to strokes and fills against adjacent colors is the obvious route; "required to
understand the content" needs a ruling per diagram part

## largeSourceFiles

**Two source files are large enough to make reading by anchor matter**

Status: migrated

Issue: [#47](https://github.com/Sajmani/birdview/issues/47)

Owner: Sameer

Migrated: 2026-11-28 to [#47](https://github.com/Sajmani/birdview/issues/47).

`presentation.md` is about 13,000 tokens for 20 requirements and `measurements.md` about 6,700.
Agents are told to read by anchor (AGENTS.md), so splitting is deferred; split if trajectories show
whole-file reads

## presenceOverSelection

**Judge presence over the whole selection, against a threshold the reader sets**

Status: migrated

Issue: [#46](https://github.com/Sajmani/birdview/issues/46)

Owner: Sameer

Migrated: 2026-11-28 to [#46](https://github.com/Sajmani/birdview/issues/46).

Chosen in principle 2026-10-09 (option B of the regions-scaling design) and parked before
implementation. A species is present when its share of the selection's records — the tile's own *1
in N* — beats a threshold shown as a control: *show birds at least* 1 in 10,000 · 100,000 ·
1,000,000 · 10,000,000 · 100,000,000 · any record. Proposed defaults, **undecided**: 1 in 1,000,000;
the arrival page left unfiltered so scope stays [product.scopeIsRecurringAvifauna](river/requirements/local/product/dataset.md#scopeisrecurringavifauna)'s job; and
[decisions.monthPresence](river/requirements/decisions/decisions.md#monthpresence)'s month rule applied to the summed counts of the selected regions. Measured
at 1 in 1,000,000: New York 491 → 443, the Northeast's nine states 564 → 470, all land regions 1,057
→ 836. Two defects it would fix, both real today:
[product.regionAndMonthFilter](river/requirements/local/product/filtering.md#regionandmonthfilter)'s "in
either source" judges iNaturalist against its own small total, so one observation passes — 45 of New
York's species are present on that alone, Diamond Dove among them; and `birdview-regions` discarded
counts under the bar at write time — **fixed on its own 2026-10-13,
[decisions.belowBarCounted](river/requirements/decisions/decisions.md#belowbarcounted)**: every count is now kept
and the bar decides membership only, which left 47 drawn species reading zero before it. Keeping
every count costs 11% more cells. Works on today's 74 regions; would make counties a data change
rather than a rules change

## gbifTablesNotRederivable

**Every committed table comes from the live GBIF API and cannot be re-derived**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: Sameer

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

Each build command issues thousands of throttled HTTPS queries to `api.gbif.org`, so two runs a week
apart give different numbers and no past run can be reproduced — the figures pinned in `river/` and
in tests are evidence of one afternoon, not of a stated input. That is tolerable while BirdView only
*consumes* the data and becomes a defect the moment it **publishes its own dataset**, where a reader
must be able to check a number against the source it came from. Two routes, both of which also end
the 11-to-40-minute runs: GBIF's SQL download service, which aggregates server-side and returns a
small file with a citable DOI but needs an account; or a GBIF Parquet snapshot queried locally,
which needs no account — the better fit if others are to work with BirdView directly — at the cost
of tens of GB and a query engine. Either way the switch is **once, for the whole pipeline**: two
sources at different freshness is the disagreement
[decisions.honestSeaDenominator](river/requirements/decisions/decisions.md#honestseadenominator) already fixed.
Every pinned figure must be re-derived from the new input rather than adjusted to match

## unusedAvonetColumns

**AVONET's `Family1`–`3` and `Secondary1` are read and never used**

Status: migrated

Issue: [#48](https://github.com/Sajmani/birdview/issues/48)

Owner: unassigned

Migrated: 2026-11-28 to [#48](https://github.com/Sajmani/birdview/issues/48).

Found drawing
[product.pipelineDiagram](river/requirements/local/product/measurements.md#pipelinediagram)'s pipeline
diagram, which marks both ✗. `avonet.FamilyOf` is documented as a cross-check against ABA's family,
and ABA is gone ([decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence));
`Secondary1` is a required column whose value nothing reads. Either use them — `FamilyOf` could
cross-check AviList's family the way it once checked ABA's — or stop reading them, and update the
diagram either way

## moreDomesticForms

**Three more domestic forms behave like the two that are declared**

Status: migrated

Issue: [#41](https://github.com/Sajmani/birdview/issues/41)

Owner: unassigned

Migrated: 2026-11-28 to [#41](https://github.com/Sajmani/birdview/issues/41).

The rank fold of
[dataset.occurrenceReadersAgree](river/requirements/composed/internal/dataset/acceptance.md#occurrencereadersagree) moved
iNaturalist's trinomials into their wild species, and the proportional gainers were `Gallus gallus`
**+11.9%**, `Anser cygnoides` **+20.0%**, and `Anser anser` **+6.9%** — the same signature as the
declared `Columba livia` (+1.3%) and `Cairina moschata` (+10.0%). `taxonomy.DomesticForms` names
only the latter two, so
[product.sourceNamingMeasured](river/requirements/local/product/dataset.md#sourcenamingmeasured)'s ratio
check reads the other three as undeclared disagreements if it ever flags them. Either declare them
or record why the two are special; measuring it needs a `cmd/birdview-names` run

## nameDisagreementCounts

**The record counts behind a name disagreement are not on the page**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: Sameer

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

[product.namesRecordsFiledUnder](river/requirements/local/product/presentation.md#namesrecordsfiledunder)
asks for each source's binomial *and how many records it holds under it*, and
[app.disputedNamesShown](river/requirements/composed/internal/app/acceptance.md#disputednamesshown) ships only the
binomial. [`data/source-names.tsv`](data/source-names.tsv) has per-source counts and no reader,
but it queries the **AviList** name only — for Hairy Woodpecker it records eBird 0, not the
7,310,342 under *Dryobates villosus*, which is the number a reader wants. Closing it needs
`cmd/birdview-names` to query the alias as well, a GBIF run, and the counts plumbed through the
ingest

## gbifBridgeUnread

**Nothing reads `data/gbif-taxa.tsv`**

Status: migrated

Issue: [#48](https://github.com/Sajmani/birdview/issues/48)

Owner: unassigned

Migrated: 2026-11-28 to [#48](https://github.com/Sajmani/birdview/issues/48).

It is generated by `cmd/birdview-gbifmap`, committed, and consumed by no code. It carries a
GBIF-to-AviList name bridge with an `ambiguous` tier that would be the natural home for
[decisions.sharedCountShownOnBoth](river/requirements/decisions/decisions.md#sharedcountshownonboth)'s shared names
— except that it files `Setophaga petechia -> Setophaga petechia` as `exact`, correctly, which is
why the bridge could not find them. Either wire it in or retire it

## throwawayNameSweep

**The name sweep is a throwaway and should not be**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: Sameer

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

Finding [decisions.sharedCountShownOnBoth](river/requirements/decisions/decisions.md#sharedcountshownonboth)'s cases
took 2,166 queries comparing what each database reports under each AviList binomial — the only
method that catches a name whose strings match and whose meanings differ. It ran once from a scratch
binary. As a committed command it would catch the next split the week it lands, rather than when a
reader notices a mangrove warbler in Ontario. Note its blind spot: a `country=US,CA` filter hides
the outlying islands, which is why *Sternula albifrons* looked like a finding and was not

## recurrenceCoordinateBox

**Give the recurrence test a coordinate-box form, and find out whether the pelagics clear the bar on their own**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: Sameer

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

`DatesIn` filters by `gadmGid`; GBIF assigns none to open ocean, so no pelagic's at-sea records have
ever been tested for recurrence. Four
[product.declaredExceptions](river/requirements/local/product/dataset.md#declaredexceptions) exceptions
exist in that blind spot, and
[decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence)'s claim that
recurrence is insensitive to observer effort has never been tested where observers are scarcest. The
`eventDate` facet does accept a lat/lon box — probed 2026-10-05 — so the client method is small; the
cost is a re-run of `birdview-status` against live GBIF. Note the boxes overlap the coast
([decisions.seaShareDiffers](river/requirements/decisions/decisions.md#seasharediffers)), so a naive run would count
shore records as sea

## commonestIsLargest

**Assert that `Commonest` is the largest share**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: unassigned

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

Nothing does. The server fixture hardcodes `commonestOf` and every test renders it back, so
[product.shareOfRecords](river/requirements/local/product/presentation.md#shareofrecords)'s central
claim has never met data — which is why
[decisions.seaShareDiffers](river/requirements/decisions/decisions.md#seasharediffers)(a) shipped. The check belongs
over the real dataset, as
[app.outOfScopeExplained](river/requirements/composed/internal/app/acceptance.md#outofscopeexplained)'s id-collision half
is

## vagrantOutscoresResident

**Region membership counts records, so a one-off vagrant can outscore a resident**

Status: migrated

Issue: [#46](https://github.com/Sajmani/birdview/issues/46)

Owner: Sameer

Migrated: 2026-11-28 to [#46](https://github.com/Sajmani/birdview/issues/46).

[product.regionAndMonthFilter](river/requirements/local/product/filtering.md#regionandmonthfilter)'s
1-ppm rule is anti-correlated with what it measures: the more surprising a bird, the bigger the
crowd, the more records. **Two examples are in the data as shipped** — American Flamingo in
Pennsylvania (931 records, one pond, thirteen days, post-Idalia) and **Lucy's Warbler, a Sonoran
desert bird, in Virginia** (53 records, one location, six days). **Three candidate remedies have
been tried and all three fail; they are recorded so the next attempt does not repeat them.** *(1)
Records in ≥2 of 3 four-year windows* — Lucy's Warbler walks through it, present 2016-12-31 to
2017-01-06, so one continuous event straddles a window boundary and scores 2/3. *(2) A threshold on
distinct places* — cannot work at any value: Akohekohe, a Hawaiian endemic, has 4 places and Wood
Stork in Nova Scotia, a vagrant, has 7. A critically endangered endemic with four records and a
vagrant with four records are the same shape. *(3) Local abundance against continental abundance* —
Flamingo/PA scores 1.61, above several birds that must be kept, because flamingos are rare
everywhere so the baseline is tiny. A composite — drop if ≥20 records **and** (≤2 places **or** ≤1
year) — keeps every endemic and withheld species correctly and catches Lucy's and the flamingo, but
still misses Wood Stork/NS, Spoonbill/ME, Fork-tailed Flycatcher/DE, and Baltimore Oriole/NT.
**Measurement caveat for whoever resumes**: these figures came from one GBIF page of ≤300 records,
which is a *contiguous slice in GBIF's own ordering, not a random sample* — all 300 American Robin
records for Pennsylvania fell in January 2024, and a page-derived year count read 1 where the true
count is 60. Any real rule must take both signals from facets over all records, which raises the
cost. Costs a regenerated `data/region-presence.tsv` and dataset. Documented for readers meanwhile under
[Regions](docs/data.md)

## coOccurrenceGrouping

**Group families by what is seen together**

Status: migrated

Issue: [#46](https://github.com/Sajmani/birdview/issues/46)

Owner: Sameer

Migrated: 2026-11-28 to [#46](https://github.com/Sajmani/birdview/issues/46).

Crawl eBird checklists and cluster families by co-occurrence, as a third grouping
([decisions.familiesTwoWays](river/requirements/decisions/decisions.md#familiestwoways)). This is the honest version
of the habitat idea — co-occurrence is natively a *family*-level property, so nothing is averaged
and nothing is misfiled. Two findings make it tractable, both measured 2026-10-03: GBIF's eBird
export carries **no `eventID`**, but a checklist reconstructs from `recordedBy` + `eventDate` +
rounded coordinates **only from a complete slice** — a 0.1% sample of a state-month gives 96%
singleton checklists, while one county-day (1–3k records) gives real ones, median 19 species. A
602-checklist probe already separated waterbirds, woodland songbirds, open country, feeder birds,
and **town birds** (pigeons, House Sparrows, starlings), leaving hawks and crows unattached because
they occur with everything. Expect the rare pelagic and Hawaiian families to be unplaceable, as
the atolls were

## publishDataset

**Publish the BirdView dataset as a source in its own right**

Status: migrated

Issue: [#44](https://github.com/Sajmani/birdview/issues/44)

Owner: Sameer

Migrated: 2026-11-28 to [#44](https://github.com/Sajmani/birdview/issues/44).

The project consumes four published datasets and credits each by DOI; it now derives work worth the
same treatment — the occurrence status
([decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence)), the region
presence and shares, the supplementary habitat and diet assignments, the neck and trunk models, and
the wingspan regression. None of it is reachable except by scraping the app. **What the shape should
be is the open question, not whether.** `web/data/species.json` is a serving artifact, not a
publication: it nests provenance inside every metric, repeats source strings across 1,083 species,
and carries presentation fields — `familyColor`, `familyTextColor`, `id` — that mean nothing outside
this app. A publication probably wants CSV, one table per thing, keys that join: `species.csv` (the
identity columns), `measurements.csv` (one row per species per metric, with its kind, source, and
model, so provenance is a column rather than a nest), `categories.csv` (habitat and diet with
origin), `regions.csv` (species, region, records), `status.csv` (what `data/status.tsv` already is).
Plus the thing none of our own sources gave us and all of them needed: a `PROVENANCE.md` stating the
version, the license, what is measured against what is modeled, and the known distortions — eBird
withholding sensitive species, crowd-driven over-reporting, the 4 species with no AVONET row.
**Licensing needs deciding first**: the derived values are built from CC BY 4.0 inputs, so
attribution flows through, and BirdView should pick its own license rather than leave it implied

## ricklefsPermission

**Ask Ricklefs or ESA for permission to use the measured-length data**

Status: migrated

Issue: [#45](https://github.com/Sajmani/birdview/issues/45)

Owner: Sameer

Migrated: 2026-11-28 to [#45](https://github.com/Sajmani/birdview/issues/45).

## perchedToggle

**Assess whether a perched/standing toggle is achievable at any honest accuracy**

Status: migrated

Issue: [#35](https://github.com/Sajmani/birdview/issues/35)

Owner: unassigned

Migrated: 2026-11-28 to [#35](https://github.com/Sajmani/birdview/issues/35).

([decisions.foldedNeckAsS](river/requirements/decisions/decisions.md#foldedneckass))

## reviewNeckRatios

**Review `NeckRatios` against the full family list**

Status: migrated

Issue: [#42](https://github.com/Sajmani/birdview/issues/42)

Owner: Sameer

Migrated: 2026-11-28 to [#42](https://github.com/Sajmani/birdview/issues/42).

24 of 90 families carry a ratio and **66 take the default 0.18, covering 548 species**. This is the
half of the old entry that is actually tractable, and the one that catches the next short-necked
Limpkin. ~~Derive the values from [`bohmer-neck`](river/requirements/imports/imports.md#bohmer-neck)
instead~~ — **withdrawn 2026-10-04**: [`imports.md`](river/requirements/imports/imports.md#bohmer-neck)
already records why, and the old entry ignored it. Böhmer measures the **full cervical column
including the part inside the body contour**, where
[product.neckModelPerFamily](river/requirements/local/product/diagram.md#neckmodelperfamily) models the
*exposed* neck of a silhouette. Converting one to the other needs the fraction of the column that
shows in flight, per family, unmeasured — which is exactly what `NeckRatios` already is. It would
move the guess, not remove it, and add a dependency on a 103-species `.docx` that is
consulted-not-ingested

## trunkMeasurementSource

**Find a source that measures a trunk**

Status: migrated

Issue: [#42](https://github.com/Sajmani/birdview/issues/42)

Owner: unassigned

Migrated: 2026-11-28 to [#42](https://github.com/Sajmani/birdview/issues/42).

[decisions.trunkExponentCalibrated](river/requirements/decisions/decisions.md#trunkexponentcalibrated)'s exponent is inferred from neck and leg, and that is its weakest
link

## massAsLine

**Replace the cube with a mass line proportional to mass**

Status: migrated

Issue: [#34](https://github.com/Sajmani/birdview/issues/34)

Owner: Sameer

Migrated: 2026-11-28 to [#34](https://github.com/Sajmani/birdview/issues/34).

Replace the cube with a mass **line** proportional to mass. Measured and written up in [Mass as a
proportional line](river/notes.md#mass-as-a-proportional-line-replacing-the-cube--parked); needs a CR,
because it reverses [decisions.massAsWaterCube](river/requirements/decisions/decisions.md#massaswatercube)

## criteriaNeverFailed

**Seven acceptance criteria have never been watched failing**

Status: migrated

Issue: [#37](https://github.com/Sajmani/birdview/issues/37)

Owner: unassigned

Migrated: 2026-11-28 to [#37](https://github.com/Sajmani/birdview/issues/37).

Without a `Watched failing:` observation in [`conformance.md`](river/conformance/conformance.md):
[dataset.allFiveTraits](river/requirements/composed/internal/dataset/acceptance.md#allfivetraits) (all five AVONET traits on
every record),
[dataset.joinCoversEverySpecies](river/requirements/composed/internal/dataset/acceptance.md#joincoverseveryspecies) (join
coverage monitored),
[dataset.unmatchedFailsBuild](river/requirements/composed/internal/dataset/acceptance.md#unmatchedfailsbuild) (unmatched species
fail the build above a threshold),
[app.proportionsDifferentiate](river/requirements/composed/internal/app/acceptance.md#proportionsdifferentiate)
(proportions differentiate species),
[app.tileMarksNonMeasured](river/requirements/composed/internal/app/acceptance.md#tilemarksnonmeasured) (the tile marks
every non-measured metric),
[repo.nothingRestrictedTracked](river/requirements/composed/internal/repo/acceptance.md#nothingrestrictedtracked) (nothing
restricted is tracked — the document calls it its highest-value check), and
[dataset.outboundRequestsIdentified](river/requirements/composed/internal/dataset/acceptance.md#outboundrequestsidentified)
(outbound requests identify the client). [dataset.joinCoversEverySpecies](river/requirements/composed/internal/dataset/acceptance.md#joincoverseveryspecies) and [app.proportionsDifferentiate](river/requirements/composed/internal/app/acceptance.md#proportionsdifferentiate) are
already cited by tests, so they may only need the mutation run and a recorded observation;
`abaFileHashMatches` was dropped as obsolete during the River 2.0 upgrade since
[decisions.scopeFromRecurrence](river/requirements/decisions/decisions.md#scopefromrecurrence) removed the ABA
input.

## riverReleaseFindings

**What adopting River's Release stage taught, to send upstream**

Status: migrated

Issue: [#50](https://github.com/Sajmani/birdview/issues/50)

Owner: Sameer

Migrated: 2026-11-28 to [#50](https://github.com/Sajmani/birdview/issues/50).

Found 2026-10-22 and 23, taking birdview.site public and adopting Release. Each is a place River's
README was silent or assumed something BirdView did not have:

- **A decision recorded after it was made.** [decisions.publicPersonalDeployment](river/requirements/decisions/decisions.md#publicpersonaldeployment) and
  [decisions.regionFilterReinstated](river/requirements/decisions/decisions.md#regionfilterreinstated) needed a `Recorded:` field River's entry format does not define.
- **Guardrails in a private repository.** River says the bundle cites guardrails from a mutable
  record. BirdView's health probe and uptime check live in `Sajmani/birdview-deploy`, which is
  private, so the citation names something most readers cannot open. River should say whether
  that is acceptable, and what the bundle must then state itself.
- **Code owner and release owner differ.** The code is this organization's; the deployment is
  Sameer's own. River's "Who decides" assumes one owner over every stage.
- **Spec checks need version control.** River's checks read what the VCS tracks, so they cannot run
  in a build context. BirdView runs them in CI and the rest in the image build; River could name
  that split.
- **Adopting a stage that was informal.** River says to declare an unadopted stage informal, but
  not what triggers a revisit or what adopting it requires. BirdView's trigger was going public;
  adoption meant requirements, criteria, and the deployment's own settings.
- **A one-way mirror as the deployed copy.** Deploying from a fork that is synced, never committed
  to, kept one source of truth; River's Release stage might name it as a pattern

## inatPacingFlake

**The GBIF client's pacing test can fail under load, as the iNaturalist one did**

Status: migrated

Issue: [#48](https://github.com/Sajmani/birdview/issues/48)

Owner: unassigned

Migrated: 2026-11-28 to [#48](https://github.com/Sajmani/birdview/issues/48).

Found 2026-10-23. `TestLookupHonorsTheSourceRequirements` measured two requests 114 ms apart against
a 120 ms interval and a 5 ms tolerance, during a full `go test ./...`; alone it passed five runs of
five. The gaps are timed at the fake server, so a first request delayed in arriving shortens the
next gap without the client pacing any faster. The GBIF client's test has the same shape and
flaked the same way on 2026-10-26: `TestTaxonIdentifiesItselfAndPaces` measured 53.8 ms against a
60 ms interval in a full run, and passed three runs alone. Now that
[tech.checksOnEveryChange](river/requirements/local/tech/release.md#checksoneverychange) fails CI on any failure, a flake here would read as a broken
change. Measure the gap at the client's send instead, or widen the tolerance with that reason.
By 2026-10-27 both flaked in most local full runs, though not yet in CI. The iNaturalist test was
deleted 2026-11-01 with the client it tested ([decisions.inaturalistSourcesRetired](river/requirements/decisions/decisions.md#inaturalistsourcesretired)); the GBIF one remains.

## nearMatchSplits

**Four near-matches are splits awaiting a human taxonomic check**

Status: migrated

Issue: [#41](https://github.com/Sajmani/birdview/issues/41)

Owner: Sameer

Migrated: 2026-11-28 to [#41](https://github.com/Sajmani/birdview/issues/41).

[decisions.abaSpeciesWithoutAvonet](river/requirements/decisions/decisions.md#abaspecieswithoutavonet), *Still
unresolved*. *Astur atricapillus*, *Ardea ibis*, *Gygis candida*, and *Tyto furcata* borrow from
AVONET rows for the combined pre-split taxon. Checked 2026-10-13: AviList v2025b lists each parent
and daughter as separate species, and no AVONET sheet has a row for any daughter, so `near-match` is
the right label. Closing it means recording that in a decision, folding the four into the main
`NearMatches` block, and deleting `taxonomy.AwaitingTaxonomicCheck` and the ingest line that prints
it

## avonetMassSplit

**AVONET's mass column was not split where BirdLife splits a pair**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: unassigned

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

[decisions.abaSpeciesWithoutAvonet](river/requirements/decisions/decisions.md#abaspecieswithoutavonet)'s caveat,
carried forward and never closed: *Larus smithsonianus*/*argentatus*, *Calonectris
borealis*/*diomedea*, and *Pterodroma deserta*/*feae* each share one mass, so their linear traits
differ and sorting by mass shows them as identical. The same holds for every white tern (117 g)

## deploymentPlumbing

**Launch birdview.site from a personal mirror of this repository**

Status: migrated

Issue: [#49](https://github.com/Sajmani/birdview/issues/49)

Owner: Sameer

Migrated: 2026-11-28 to [#49](https://github.com/Sajmani/birdview/issues/49).

Decided 2026-10-22: `birdview.site` belongs to Sameer personally and is served at his own expense
from his own clone, so the site is a personal project rather than something this organization
operates. The Apache 2.0 license permits that. While this repository stays the source of truth,
`github.com/Sajmani/birdview` is a **one-way mirror**: changes land here, are pulled into the
mirror and deployed from it, and nothing is ever committed there directly, or the two would drift.
A mirror made now postdates the history rewrite, so [prerewriteClones](#prerewriteclones) does not
apply to it. In order:

1. ~~**Create the mirror** and push this repository's `main` to it.~~ Done 2026-10-22:
   `github.com/Sajmani/birdview`, a GitHub fork. Sync it by pulling, never by pushing to it: after
   `git push origin main`, run `gh repo sync Sajmani/birdview --branch main` (or the fork's "Sync
   fork" button), which only fast-forwards from `google:main`. A ruleset on its `main` blocks
   deletion and force-pushes; issues, pull requests, wiki, and projects are off.
2. ~~**Deploy to Cloud Run**~~, decided 2026-10-22, from a Google Cloud project billed to Sameer.
   **Done 2026-10-22:** project `birdview-site`, region `us-central1`, service `birdview`,
   revision `birdview-00001-hfm` at `f1fa369`, serving <https://birdview-570018079643.us-central1.run.app>.
   Deployed by hand from a clone of the mirror (`~/src/birdview-site`, SSH remote) with:

   ```
   gcloud run deploy birdview --source . --region us-central1 --allow-unauthenticated \
     --args=-addr,0.0.0.0:8080,-data,/data/species.json,-feedback,https://github.com/google/birdview/issues
   ```

   Pass every flag: `--args` replaces the image's `CMD` entirely, so `--args=-feedback,<url>` alone
   would leave the server on `localhost:8080`, unreachable. The server reads `-addr`, never `PORT`,
   so leave Cloud Run's port at 8080. `us-central1` was chosen with step 7 in mind; confirm it
   supports domain mappings before relying on one. Checked on the live service: every page
   answers, an unknown species 404s, the index carries the same 1,041 species links as a local
   build and arrives gzipped (277 KB) with `Vary`, `Cache-Control: no-cache`, and an ETag that
   revalidates to 304, the boundary file is served `immutable`, HTTP redirects to HTTPS, no
   cookie is set, no script, stylesheet, or image on the index loads from another host, and the
   feedback link names `google/birdview` issues.
3. ~~**Build the dataset for deployment.**~~ Done: the `Dockerfile`'s first stage runs the ingest
   and copies `species.json` into the image, so no deploy step supplies it
   ([tech.datasetNeverCommitted](river/requirements/local/tech/delivery.md#datasetnevercommitted)).
4. ~~**Amend the requirements for public serving**~~, requirement first:
   [tech.localNowPublicLater](river/requirements/local/tech/posture.md#localnowpubliclater) (its value is `local`) and
   [tech.servesOnLocalhost](river/requirements/local/tech/delivery.md#servesonlocalhost). The stable surface is done:
   [tech.stableUrls](river/requirements/local/tech/delivery.md#stableurls), 2026-10-23. **Done 2026-10-23:** both amended under
   [decisions.publicPersonalDeployment](river/requirements/decisions/decisions.md#publicpersonaldeployment), which records the 2026-10-22 decision to go public; the
   stage-adoption row of `bindings.md` no longer says BirdView is undeployed.
5. ~~**Write the first release criteria**~~, BirdView's first use of River's Release stage: a health
   check, monitoring and alerts, a rollback path, and what happens when an ingest input changes.
   **Done 2026-10-23** (`7fcea0b`): [tech/release.md](river/requirements/local/tech/release.md) — CI on every change, a Dockerfile test stage
   gating every image, and `birdview-smoke` after every deploy; rollback documented in
   `docs/building.md`; Release adopted in `bindings.md`. The deployment's own settings are in
   place since 2026-10-23, recorded in the private `Sajmani/birdview-deploy`: a startup probe on
   `/robots.txt`, an uptime check on a species page from three regions every 15 minutes, and an
   email alert when it fails.
6. **Operational checks:** TLS, caching behavior
   ([decisions.hereAndNowCaching](river/requirements/decisions/decisions.md#hereandnowcaching)), no tracking, a feedback channel that exposes
   no personal address, basic rate limiting. If step 7 puts Firebase Hosting in front, check
   through it too: its CDN caches by `Cache-Control`, so confirm pages still revalidate
   ([tech.cacheLifetimeStated](river/requirements/local/tech/delivery.md#cachelifetimestated)) and arrive gzipped with `Vary` intact
   ([tech.compressedResponses](river/requirements/local/tech/delivery.md#compressedresponses)).
7. ~~**Point `birdview.site` at the host.**~~ Three ways onto Cloud Run with TLS: a Cloud Run domain
   mapping (simplest, but preview and in some regions only); Firebase Hosting rewriting to the
   service (free, certificate included); or a global external load balancer (about $18 a month).
   **Done 2026-10-23 with Cloud Run domain mappings** in `us-central1`, which supports them:
   `birdview.site` (four A and four AAAA records at Squarespace, replacing the "Squarespace
   Defaults" preset, including its `HTTPS` record) and `www.birdview.site` (CNAME to
   `ghs.googlehosted.com`). Ownership verified in Search Console by the `google-site-verification`
   TXT on `@`, which must stay. Certificates from Google Trust Services; `www` was issued within
   23 minutes, `birdview.site` after 1 h 41 m, reporting "challenge data was not visible" until
   then. The likeliest cause: its mapping was created before the DNS change, while the old
   records (4-hour TTL) were still published. **Next time, change DNS first and map second.**
   Checked on both hosts on 2026-10-23: the same results as the `run.app` checks in step 2, and
   HTTP redirects to HTTPS on each. The service is capped at 2 instances
   (`--max-instances=2`) and the project has a $10 budget alert. ~~`www` serves the site itself~~:
   since 2026-10-23 the server takes `-canonical` ([tech.oneCanonicalHost](river/requirements/local/tech/delivery.md#onecanonicalhost)), so deploying with
   `--args=-addr,0.0.0.0:8080,-data,/data/species.json,-feedback,https://github.com/google/birdview/issues,-canonical,birdview.site`
   redirects `www` and the Cloud Run address to `birdview.site`; deployed 2026-10-23 as revision
   `birdview-00004-z2b`, and checked: both answer 301 with path and query intact, plain HTTP takes
   one more hop through Google's own HTTPS redirect, and `birdview.site` serves as before. ~~And there is no `robots.txt`~~: added 2026-10-23 under
   [tech.crawlersSkipFilteredViews](river/requirements/local/tech/delivery.md#crawlersskipfilteredviews), asking crawlers to skip every URL with a query string.
8. **Deploy automatically** (~~sync and~~ mirror steps closed 2026-11-18 by
   [decisions.personalRepoIsSourceOfTruth](river/requirements/decisions/decisions.md#personalrepoissourceoftruth)
   and [sourceOfTruth](#sourceoftruth): `Sajmani/birdview` is now the source of truth,
   so no mirror sync job is needed). A push to `Sajmani/birdview`'s `main` can optionally fire a
   Cloud Build trigger, connected through the Cloud Build GitHub app installed on the `Sajmani`
   account, that builds the image and deploys it.

## smallOrderWingspanFit

**Hummingbirds and gamebirds take the global wingspan fit**

Status: migrated

Issue: [#42](https://github.com/Sajmani/birdview/issues/42)

Owner: unassigned

Migrated: 2026-11-28 to [#42](https://github.com/Sajmani/birdview/issues/42).

, not an order-level one, because neither order has five empirical species and Galliformes has none.
Their estimates carry roughly 7.3% median error against 4.6% for well-covered orders. Moved from
[arch.md](river/arch.md)

## bridgeConceptMismatch

**A resolved row in the GBIF bridge can be name-correct and concept-wrong**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: unassigned

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

Where GBIF has not followed a split, its name maps to whichever half kept it: GBIF's `Circus
cyaneus` maps to the Eurasian Hen Harrier while 3.8 million of its records are Northern Harriers.
Nine such cases are listed in [imports.md](river/requirements/imports/imports.md#gbif); the table has
one AviList column and cannot express them, and nothing detects them automatically. Moved from
[arch.md](river/arch.md)

## headAspectConstant

**`headAspect` is an unexamined drawing constant**

Status: migrated

Issue: [#42](https://github.com/Sajmani/birdview/issues/42)

Owner: unassigned

Migrated: 2026-11-28 to [#42](https://github.com/Sajmani/birdview/issues/42).

It produces no metric, so it carries no provenance, but it is as invented as the neck ratio. Moved
from [arch.md](river/arch.md)

## detailTileRerender

**The detail view re-renders the tile at 1.9×**

Status: migrated

Issue: [#48](https://github.com/Sajmani/birdview/issues/48)

Owner: unassigned

Migrated: 2026-11-28 to [#48](https://github.com/Sajmani/birdview/issues/48).

rather than sharing a sized component, so a tile layout change has to be made in both places. Moved
from [arch.md](river/arch.md)

## avonetReadThrice

**The ingest reads the 21 MB AVONET workbook three times**

Status: migrated

Issue: [#48](https://github.com/Sajmani/birdview/issues/48)

Owner: unassigned

Migrated: 2026-11-28 to [#48](https://github.com/Sajmani/birdview/issues/48).

, once per taxonomy sheet — about four seconds, which has not been worth optimizing. Moved from
[arch.md](river/arch.md)

## photographsWithdrawn

**Photographs ([product.speciesPhotographs](river/requirements/local/product/diagram.md#speciesphotographs)–[product.photoCaching](river/requirements/local/product/diagram.md#photocaching)) are withdrawn from v1, not abandoned**

Status: withdrawn

Owner: unassigned

Closed: 2026-11-28 (withdrawn from v1 per [decisions.photographsWithdrawn](river/requirements/decisions/decisions.md#photographswithdrawn); not migrated).

[decisions.photographsWithdrawn](river/requirements/decisions/decisions.md#photographswithdrawn). Any revival goes
through the spec first and stays within
[product.inaturalistLink](river/requirements/local/product/presentation.md#inaturalistlink) and
[tech.selfContainedServer](river/requirements/local/tech/delivery.md#selfcontainedserver): BirdView
links to photographs and never embeds, hotlinks, or caches one

## broadEbirdRows

**Other species may be drawn from an eBird row broader than their AviList concept**

Status: migrated

Issue: [#43](https://github.com/Sajmani/birdview/issues/43)

Owner: unassigned

Migrated: 2026-11-28 to [#43](https://github.com/Sajmani/birdview/issues/43).

[decisions.herringGullEuropeanRow](river/requirements/decisions/decisions.md#herringgulleuropeanrow) found European
Herring Gull labeled `measured` from `AVONET2_eBird`'s 2022 *Larus argentatus*, which averages 16
specimens of which 6 are European. The ingest prefers the eBird sheet everywhere, and nothing looks
for other species where AviList's concept is narrower and a BirdLife row matches it better. AVONET's
raw data, which tags each specimen with its BirdLife species and eBird subspecies group, is enough
to find them

## prerewriteClones

**Other clones of `google/birdview` predate the history rewrite of 2026-10-13**

Status: closed

Owner: Sameer

Closed: 2026-11-28 (obsolete after `google/birdview` was archived 2026-11-18; not migrated).

The stray `birdview-regions` binary and a root-level copy of AVONET's `Supplementary dataset 2.xlsx`
were removed from every commit and `main` was force-pushed, so any other clone or fork must re-clone
or reset to `origin/main`, and an old branch pushed back would restore both. GitHub keeps the old
objects until its own garbage collection, or until Support purges them

## doubtfulWildBirds

**Three birds were kept on the index as doubtful, not as wild**

Status: migrated

Issue: [#41](https://github.com/Sajmani/birdview/issues/41)

Owner: Sameer

Migrated: 2026-11-28 to [#41](https://github.com/Sajmani/birdview/issues/41).

[decisions.escapedBirdsOffIndex](river/requirements/decisions/decisions.md#escapedbirdsoffindex) left West Indian
Whistling-Duck (15 records: Alabama, Texas, Florida, Virginia), Cuban Grassquit (22, all Florida),
and Cinnamon-rumped Seedeater (131, mostly California and Arizona) off `status.Exotic` because their
records may be wild vagrants. Each needs a judgment: add it to the list with a reason, or leave it.
The seedeater may also be a naming question, since AviList's *Sporophila torqueola* is the west
Mexican bird and Morelet's Seedeater is the one native to Texas

## countyFloorRevisit

**Revisit the county floor if county lists grow with eBird**

Status: migrated

Issue: [#26](https://github.com/Sajmani/birdview/issues/26)

Owner: Sameer

Migrated: 2026-11-28 to [#26](https://github.com/Sajmani/birdview/issues/26).

[decisions.countyListingRule](river/requirements/decisions/decisions.md#countylistingrule) lists a bird in a county at 5 records over all years. A fixed count gets
easier to reach as eBird grows (New York added 6.6 M records in 2025 alone), though the requirement
that the state also list the bird bounds what can get through. Alternatives the owner considered,
each needing the year in the GBIF download (a `"year"` column in `data/gbif-queries/ny-counties.sql`):

1. **A recent window:** count only the last 10 years, so old records age out and the floor means
   the same thing each year.
2. **Distinct years:** require records in at least N different years, as
   [product.scopeIsRecurringAvifauna](river/requirements/local/product/dataset.md#scopeisrecurringavifauna) does for scope, which separates a resident from a bird that visited once and
   drew a crowd.
3. **A relative floor:** a share of the county's records larger than one per million, so it scales
   with effort as the state bar does; the spike's table in
   [notes: The New York county spike](river/notes.md#the-new-york-county-spike) gives the counts it would trade against.

## traitAudit

**Audit every bird's habitat and diet, so the filters say what a birder expects**

Status: migrated

Issue: [#12](https://github.com/Sajmani/birdview/issues/12)

Owner: Sameer

Migrated: 2026-11-28 to [#12](https://github.com/Sajmani/birdview/issues/12).

Habitat and Diet come from AVONET, one primary value per species, with BirdView's additions for
nine birds ([product.habitatAndDietFilters](river/requirements/local/product/months.md#habitatanddietfilters)). A reader found Least Sandpiper under Marsh and lake and
missing, with the other peeps, from Shore and estuary. The owner's judgment: without intuitively
correct values these filters are not only useless but misleading. Findings so far, for habitat, in
[notes: The habitat audit, pass 1](river/notes.md#the-habitat-audit-pass-1):

1. AVONET's single habitat is in practice the breeding habitat for migrants: Black-bellied Plover,
   Semipalmated and Purple Sandpiper are Grassland (tundra), the scoters and every loon and grebe
   Wetland. AVONET's own `Migration` column is 3 for all of them, a useful hint but not a rule:
   residents can span several habitats and diets too.
2. It is range-wide, not North American (Black Skimmer Riverine), and sometimes contradicts its own
   definitions (Clapper Rail Wetland, though AVONET puts salt marsh under Coastal).
3. The occurrence data cannot settle it: records with no GADM code do not measure time on water.

Left:

- **Habitat:** reviewed species by species in `data/habitat-review.tsv`, which the build holds
  complete ([decisions.habitatReviewedPerSpecies](river/requirements/decisions/decisions.md#habitatreviewedperspecies)): 9 reviewed (the former `trait.Supplementary`
  entries) and 60 more (pass 1's water birds, approved by the owner on 2026-11-07, with Shore and
  estuary added to Killdeer), and on 2026-11-09 nine more shorebirds pass 1 skipped, found missing
from New York's coast in August (Lesser Yellowlegs, Pectoral, Stilt, Spotted, and Baird's
Sandpipers, Long-billed Dowitcher, Hudsonian Godwit, Wilson's Phalarope, American Golden-Plover), so
78 reviewed and 1,004 pending. Next: the other families, landbirds
  mostly; raptors, swallows, and blackbirds first.
- **Diet:** the same audit for `Trophic.Niche`, which has the same one-value limit (a bird that eats
  insects in summer and seeds in winter has one niche); `mixedDiet` covers only AVONET's own
  Omnivore-level disagreements.
- **The label:** whether the filters should say they choose a bird's main habitat or diet.
- **Sources:** no openly licensed per-species, multi-habitat source is known; IUCN's habitats come
  through BirdLife, whose terms BirdView cannot accept. Additions are BirdView's own, reviewed by the
  owner (and perhaps Dennis and Bobbi).
- **Worldwide species:** repeat the audit for every species added.

## anchorBirds

**An anchor bird, chosen by the reader, to measure other birds against**

Status: migrated

Issue: [#33](https://github.com/Sajmani/birdview/issues/33)

Owner: Sameer

Migrated: 2026-11-28 to [#33](https://github.com/Sajmani/birdview/issues/33).

From issue #8 and a conversation with Dennis Hrehowsik, who with Bobbi Manian teaches gull
identification by comparison with an anchor, a first-year American Herring Gull ("The Brooklyn Gull
Guide", *The Clapper Rail*, Spring 2025, pp. 8–11): "anchor bird means suggesting an easily
identifiable species as a bench mark for size comparison. Like how bb plover is the anchor or middle
sized shore bird." Explored 2026-11-07 (the review artifacts `pin-twins-spec.md`,
`cross-family-twins-10.md`):

- **Twins**, birds within 10% in length, wingspan, bill, and tail, are mostly a bird's relatives,
  or across families trivia in which a birder knows one bird of the pair. Dropped.
- **Grouping larger, same, smaller** than an anchor adds little to the tiers.
- **[product.reportingFrequencyFilter](river/requirements/local/product/filtering.md#reportingfrequencyfilter)**, built from this, does most of the work: familiar birds sorted by size line
  up across families.

Left for an anchor: a pin-like control with a ship's-anchor icon marking one bird, and every tile
stating its length and wingspan as a share of the anchor's. Two things stand in the way. Habitat
cannot yet choose the shorebirds ([traitAudit](#traitaudit): Black-bellied Plover is Grassland). And Family offers
shorebirds only family by family, under Charadriiformes ("Shorebirds, Gulls, and Auks").

## placeAsHabitat

**Let the place stand in for habitat: birds recorded near here, this month**

Status: migrated

Issue: [#46](https://github.com/Sajmani/birdview/issues/46)

Owner: Sameer

Migrated: 2026-11-28 to [#46](https://github.com/Sajmani/birdview/issues/46).

Proposed 2026-11-07 as the longer-term answer to "which birds am I likely to see here", which
eBird's hotspots answer by place rather than by habitat (though Plumb Beach is beach, salt marsh,
and bay at once). GBIF records carry coordinates, so a SQL download grouped by small grid cells (a
kilometer or two) and month would give the birds recorded near a point, and a beach cell and a park
cell would differ with no habitat classification at all. Open: cell size; the minimum record count,
as for counties ([decisions.countyListingRule](river/requirements/decisions/decisions.md#countylistingrule)); keeping Here private, since the reader's location stays in
the browser ([product.locationStaysInBrowser](river/requirements/local/product/filtering.md#locationstaysinbrowser)); and the data's size.

## photoProportions

**Check each species' drawn proportions against photographs, as a pipeline of its own**

Status: withdrawn 2026-11-09 ([decisions.photoReviewUnreliable](river/requirements/decisions/decisions.md#photoreviewunreliable))

Owner: Sameer

Closed: 2026-11-28 (archived as withdrawn 2026-11-09; not migrated to a new issue).

**Withdrawn.** A local review tool put each genus's figure beside Commons photographs with an overlay
and sliders (2026-11-09). Trying it, the owner found the evidence cannot be had: the figure is a plan
view, body and spread wings in one plane, and almost no photograph shows a bird that way. Few are
exactly broadside, and only a bird photographed from directly below with wings spread shows the
wingspan undistorted, which is too rare to cover many species. Any other angle foreshortens some part,
so values set by matching photographs, by hand or by a pipeline, would measure the camera's angle.
The cost estimate on issue #7 assumed usable photographs and no longer applies. What follows is the
record as it stood.

[GitHub issue #7](https://github.com/Sajmani/birdview/issues/7): the Lesser Scaup's figure had the
longer neck, and the Horned Grebe's the shorter neck and the larger head (0.18 of its length, from
the mass model), the opposite of photographs of both in flight. The cause was family-wide models:
`NeckRatios` gives Anatidae 0.70, set for swans and geese. **The quick fix is done** (2026-11-08,
[decisions.duckAndGrebeProportions](river/requirements/decisions/decisions.md#duckandgrebeproportions)): genus ratios for the diving ducks and grebes and a head factor
for grebes, set by judgment. Still on the family's 0.70: the dabbling ducks, mergansers, geese, and
swans, whose necks all draw about a quarter of their length, so a Canada Goose's is no longer than
a Mallard's ([reviewNeckRatios](#reviewneckratios)). Cost estimate for the per-species version:
on the issue, 2026-11-08.

The ideal is per-species: measure neck, head, bill, and tail as shares of total length from photos
of each bird in flight, and record them as a BirdView dataset with its method and sources, marked
measured-from-photo. That is a pipeline: finding usable side-on flight photos, measuring them
(by hand, or by a model with a reviewed sample), and recording the results with provenance. The
owner's view (2026-11-08): measuring a photo, which copies nothing of it, seems acceptable, but
fair use of the photos found has to be settled first. BirdView copies nothing from eBird or
iNaturalist, least of all photographs ([product.ebirdLink](river/requirements/local/product/presentation.md#ebirdlink)), and automated access must respect
each site's terms; openly licensed photos (Wikimedia Commons, or GBIF's media under CC0 and CC BY)
are the likelier sources. Cost scales with species: about 1,082 now, about 11,000 worldwide.

## habitatDataset

**Research each species' usual habitats as a BirdView dataset of its own**

Status: migrated

Issue: [#10](https://github.com/Sajmani/birdview/issues/10), [#29](https://github.com/Sajmani/birdview/issues/29)

Owner: Sameer

Migrated: 2026-11-28 to [#29](https://github.com/Sajmani/birdview/issues/29) (North American scope closed in [#10](https://github.com/Sajmani/birdview/issues/10)).

[GitHub issue #10](https://github.com/Sajmani/birdview/issues/10): AVONET's Coastal and Marine do not
separate three groups a birder does: birds of the open ocean seen from boats (shearwaters, petrels),
birds of the sea that are seen from shore (sea ducks, loons), and birds of beaches and flats
(gulls, terns, shorebirds). AVONET codes every pelagic family Marine, splits gulls and terns 24
Coastal to 21 Marine, and files sea ducks, loons, and grebes under Wetland, by breeding habitat.
The 2026-11-07 review ([traitAudit](#traitaudit)) added habitats by hand, and the Shore and sea
shortcut hides the inconsistency rather than fixing it.

The fix is a pipeline that looks up each species' usual habitats, through the year and where North
American birders see it, and records them as a BirdView dataset with sources and reasons, perhaps
in BirdView's own classification (shore, nearshore water, offshore) defined over AVONET's terms.
It is mostly text and data analysis, so cheaper than [photoProportions](#photoproportions), but
still per-species work, and roughly ten times as much worldwide. BirdLife's habitats cannot be used
(DataZone's terms forbid automated access), and text sources' licenses decide whether facts drawn
from them may be recorded.

**The cheap version is done as research** (2026-11-08,
[notes: Distance from shore](river/notes.md#distance-from-shore-as-evidence-for-the-open-sea-question)): the share of a
bird's water records more than 10 km from shore splits AVONET's Marine cleanly into open-ocean
birds (30% or more, about 75 species) and birds of the sea near shore (under 20%, 26), but cannot
separate beach birds from sea ducks. **Built 2026-11-09**
([decisions.openOceanSplit](river/requirements/decisions/decisions.md#openoceansplit)): Open sea is offered as Open ocean and Sea near shore, derived per bird
from `data/sea-distance.tsv` by `cmd/birdview-sea`, with the 80% rule for birds seen from shore.
Left: review rows for the birds near the thresholds (Sabine's Gull, which passes on tundra and
inland records; Masked Booby, which misses at 79.5%); beach birds versus sea ducks; and the text
sources, if ever. Cost estimate for the full pipeline: on the issue.

## chooseManySettings

**Design the controls that are not a single choice: one-or-more choices, All, Here, Now, and Habitat's groups**

Status: migrated

Issue: [#30](https://github.com/Sajmani/birdview/issues/30)

Owner: Sameer

Migrated: 2026-11-28 to [#30](https://github.com/Sajmani/birdview/issues/30).

The choose-one settings were redrawn as joined rows on 2026-11-09
([product.chooseOneSettings](river/requirements/local/product/presentation.md#chooseonesettings)). The settings that take one or more choices still draw separate
buttons the same as before: nothing says a click adds rather than replaces, the chosen ones are
shown by color alone, and All looks like one more choice though it is the alternative to choosing
any. Proposed and not yet chosen: All set apart with a radio mark (○ All, ● All when in effect),
chosen buttons with a check mark (✓ Forest), and `aria-pressed` on each button and `aria-current` on
All. Three more controls behave differently again and need their own look (the owner, 2026-11-09):

- **Here** (Region) is an action, not a choice: it asks the browser for the reader's location and
  then chooses the region found, or says why it could not. It needs JavaScript and permission.
- **Now** (Month) is a shortcut that resolves to one month by the reader's clock, and then shows as
  that month chosen; it is never itself the chosen state.
- **Habitat's group shortcuts** (Shore and sea, Fresh water, Woods, Open country) set or clear
  several choices at once, and are in one of three states: all of their habitats chosen, some, or
  none.

## worldwideExpansion

**Expand BirdView worldwide: birds, regions, admin-2 subdivisions, and seas**

Status: migrated

Issue: [#23](https://github.com/Sajmani/birdview/issues/23)

Owner: Sameer

Migrated: 2026-11-28 to [#23](https://github.com/Sajmani/birdview/issues/23).

Tracks the roadmap in umbrella issue [#23](https://github.com/Sajmani/birdview/issues/23) and its sub-issues ([#24](https://github.com/Sajmani/birdview/issues/24)–[#29](https://github.com/Sajmani/birdview/issues/29)): widening scope from North America (~1,082 species, 74 regions, 3,441 US/Canada counties) to ~11,131 AviList species ([#24](https://github.com/Sajmani/birdview/issues/24)), global GADM countries and admin-1 units ([#25](https://github.com/Sajmani/birdview/issues/25)), worldwide admin-2 subdivisions ([#26](https://github.com/Sajmani/birdview/issues/26)), VLIZ Marine Regions seas ([#27](https://github.com/Sajmani/birdview/issues/27), whose Milestone 1 takes over step 6 of [countyRegions](#countyregions)), scalable UX/performance ([#28](https://github.com/Sajmani/birdview/issues/28), [scalableInterface](#scalableinterface)), and worldwide habitat and diet audits ([#29](https://github.com/Sajmani/birdview/issues/29), expanding [traitAudit](#traitaudit)).
