# ebird-terms — provenance

Vendored copy of the Cornell Lab of Ornithology Terms of Use, which governs `birds.cornell.edu`
and affiliate sites including `ebird.org`. See [imports.md](../../../imports/imports.md) for the
adoption record and [ebirdterms.md](ebirdterms.md) for the transcription.

## What was retrieved

| File | Origin | SHA-256 |
| --- | --- | --- |
| `//third_party/ebirdterms/terms.html` | <https://www.birds.cornell.edu/home/terms-of-use/> | `ca27985221f0df5354ad061afd29b3d4be1cb8c6fa7725c1071fb552a5f07d9c` |

- **Retrieved:** 2026-12-22.
- **Page version:** "Last edited: Nov 18, 2021"

## Why BirdView vendors terms it is barely subject to

BirdView contributes nothing to eBird: no observations, no checklists, no media, no account. It
calls no eBird API directly at runtime. It links to eBird species pages
(`https://ebird.org/species/<code>`) and range/heat maps (`https://ebird.org/map/<code>`).

The terms are vendored for the affirmative finding in Section II item 4: **nothing in the terms
restricts outbound hyperlinks to eBird pages, provided there is no framing or mirroring, and no
content is reproduced or reposted without authorization.**

That finding is a negative regarding linking restrictions alongside an affirmative obligation
regarding framing/mirroring and copying. Hashed copies make both checkable: anyone can search this
file and verify the exact terms.

## Related agreements and gates

The Terms of Use cite three downstream agreements:
- eBird API Terms of Use: <https://www.birds.cornell.edu/home/ebird-api-terms-of-use/>
- Raw eBird Data Access Terms of Use: <https://www.birds.cornell.edu/home/ebird-data-access-terms-of-use/>
- eBird Status and Trends Products Access Terms of Use: <https://ebird.org/science/status-and-trends/products-access-terms-of-use>

Any future work going beyond plain links (embedded media/photos/maps, API queries, or raw dataset
ingestion) is gated by these agreements.

## Refreshing

Re-retrieve `https://www.birds.cornell.edu/home/terms-of-use/`, strip `<script>`, `<style>` and
`<link>` elements, verify hash and inspect diff against `terms.html`.

## Active content removed

This file is the document **with `<script>`, `<style>` and `<link>` elements removed**, so the
copy is inert and to prevent credential leaks. Nothing else was altered.

Verified on copy into BirdView: zero `<script>`, `<style>` or `<link>` elements and no
`AIza`-prefixed string in the file.

| File | SHA-256 as served | SHA-256 as stored |
| --- | --- | --- |
| `terms.html` | `ecfef5cc89a0e89704deb1b88f0357bda45ee0c264f947e563c7125ad63a3389` | `ca27985221f0df5354ad061afd29b3d4be1cb8c6fa7725c1071fb552a5f07d9c` |

The paths above are anchored at the repository root with `//` so the vendored-hash check in
`river/check/pins_test.go` can verify them (`repo.vendoredHashesMatch`).
