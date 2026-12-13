# AGENTS.md

**BirdView** draws each bird species as a scaled stick figure so birders can compare real sizes. One
Go module: `birdview-ingest` builds the dataset, `birdview` serves it.

**The requirements in [river/](river/) are normative; where this file disagrees, `river/` wins.**
Names like `product.scaleToggle` are citations, linked to their definitions; follow the link, or search `river/` for `## scaleToggle`.

## Where to look

| Need | Read |
| --- | --- |
| The method and the change loop | [.agents/skills/river/SKILL.md](.agents/skills/river/SKILL.md) and [river/README.md](river/README.md) |
| Composed requirements (`app`, `dataset`, `repo`) | [app.md](river/requirements/composed/internal/app/app.md), [dataset.md](river/requirements/composed/internal/dataset/dataset.md), [repo.md](river/requirements/composed/internal/repo/repo.md) |
| Guardrails and verification observations | [river/conformance/](river/conformance/conformance.md) |
| Open work | [GitHub Issues](https://github.com/Sajmani/birdview/issues) (`gh issue list --state open`); historical archive in [todo-closed.md](todo-closed.md) |
| Code shape, gotchas, local server | [river/arch.md](river/arch.md) |
| Settled conflicts | [river/requirements/decisions/](river/requirements/decisions/decisions.md) |

Read a requirement by its heading, not its file; its first paragraph is the rule.

## Commands

```
go build ./... && go vet ./... && gofmt -l . && go test ./...   # gofmt must print nothing
river sum -w river && river check river
```

Project-specific spec checks are Go tests in `river/check/` (including `TestNoUnreachableCode`, with
its test-oracle allowlist in `river/check/deadcode_test.go`). `TestRenderedTextContrast` and
`TestPagesFitAPhone` skip without Chrome (`BIRDVIEW_CHROME`); a skip is not a pass.

**In local interactive sessions, end every turn with a freshly built server on
<http://localhost:8080>** (skip this in headless or remote PR runs where nobody is viewing
`localhost:8080`), started from the repo root: `go build -o /tmp/birdview-serve ./cmd/birdview`,
stop the old one, then start it **detached** so the command returns:
`nohup /tmp/birdview-serve > /tmp/birdview-serve.log 2>&1 &`. Never leave it running as a
foreground or tracked background task; that holds the turn open.

## Making a change

- Requirement first (statement first), then recompose (`composed/internal/{app,dataset,repo}`) and
  criteria, then code and `river/conformance/`, in one commit.
- After recomposing, run `river sum -w river`, then `river compose river <pkg>` for each package
  recomposed; it writes the package's `composed.sum`. Never hand-edit a `composed.sum`.
- Source control approves: every pull request that changes `river/` carries a "Requirements impact"
  section, your triage above `river diff --base main --format pr river`
  ([pull-requests.md](.agents/skills/river/references/pull-requests.md)). Sameer reviews it.
- **Watch every new check fail**, make the mutation fail loudly if its anchor is missing, and read
  the failure message.
- A data-pipeline change updates [docs/pipeline.md](docs/pipeline.md) and re-renders it
  (product.pipelineDiagram).
- Found or left work is filed as a GitHub issue (`tech.activeWorkHasIssue`), never as `todo.md` or
  a `TODO` in code; label open issues appropriately (`ux`, `data`, `spec`, `worldwide`, `parked`,
  `cleanup`, plus standard GitHub labels). `todo-closed.md` is a frozen historical archive.
- **Never resolve a conflict in code**; take it to `river/requirements/decisions/`.
- A test names the criteria it checks, as `// Verifies: app.foo, app.bar.` (River 3.1 refuses a
  requirement there). Production code may cite the requirements it implements the same way.

## Hard rules: licensing

- **Never reintroduce the ABA checklist** (all rights reserved; decisions.scopeFromRecurrence).
  `fetched/` stays gitignored.
- **Never read or process Wiley Online Library material**, including Ricklefs 2017
  (decisions.ricklefsProhibited).
- **Never fetch or process anything from BirdLife's DataZone**; its terms forbid automated access.
- **Never commit the built dataset** (tech.datasetNeverCommitted).
- **Only AVONET, the Fox wingspan data, and AviList may be committed as source data.** Check
  `river/requirements/imports/` before adding any other. The generated tables in `data/`
  are committed on purpose.
- **Third-party files live under `third_party/<name>/`** with their own license, no Apache header;
  provenance in `river/requirements/imported/<origin>/<name>/PROVENANCE.md`.
- **Link to eBird; copy nothing from it or from iNaturalist**, least of all photographs
  (product.ebirdLink).
- **Never present a modeled value as a measurement** (product.tileMarksModeled).

## Conventions

**Never write machine state into the repository**: no absolute paths, home directories, or local
checkout layout; use repository-relative paths and canonical URLs.

**Deploy only when Sameer asks**, as `docs/building.md` (*Deploying*) describes, and run
`birdview-smoke` after.

**Close GitHub issues only after the fix is verified live on the site**: reference issues with
`Refs #<N>` (not `Closes #<N>` or `Fixes #<N>`) in commit messages and pull requests, and close
them with `gh issue close` only after the deployment is live and `birdview-smoke` passes.

In prose, use American English and the Oxford comma. But **never edit a quotation or a vendored
document**, and keep formatters away from `third_party/`, `river/requirements/imported/`,
and `.agents/skills/river/`.
