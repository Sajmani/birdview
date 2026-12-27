# How BirdView's data is built

Every number on a BirdView page comes from a published source through the commands shown below.
Each source and table is a box listing its fields; each arrow says what a step does: a filter, a
join, or a model.

**How to read the fields.** Each box lists one field per line, with one mark: ★ it reaches a page
(and may also be used), · the pipeline uses it without showing it (a join key, a filter, a
denominator), and ✗ nothing downstream uses it. Unused fields are listed so an auditor can see
they were not forgotten. Italic text after a field is a note; italic text under a box's name says where
the box lives.

Square boxes are data: a published source, a table in code, or a file a command writes. Rounded
boxes are things that run: a command, or a numbered step inside `birdview-ingest`. The steps are
not files; the ingest runs all eight in memory and writes `species.json`, and the counties apart in `counties.gob.gz` (`world.json` and `world-admin1.gob.gz` under `-world`). Dotted arrows are
facts copied into code rather than data read by a program. The diagram's corner repeats this
legend.

```mermaid
flowchart LR
  subgraph LEGEND["Legend"]
    direction TB
    LT["`Table or source
    *where it lives, its license*
    ─────────────
    field ★ *a note, where the name is not enough*`"]
    LM["`★ reaches a page
    · used, not shown
    ✗ not used`"]
    LS(["Command, or a step
    inside birdview-ingest"])
    subgraph LDOT[" "]
      direction LR
      LA["a published fact"] -.->|"dotted: copied into code"| LB["a table in code"]
    end
    subgraph LSOLID[" "]
      direction LR
      LC["a table"] -->|"solid: read by a program"| LD(["a command"])
    end
    %% Invisible links stack the legend in order: the table, then its marks.
    LT ~~~ LM ~~~ LS ~~~ LDOT ~~~ LSOLID
  end
  style LDOT fill:none,stroke:none
  style LSOLID fill:none,stroke:none

  subgraph SRC["Published sources"]
    AVL["`AviList v2025b
    *third_party/avilist, CC BY 4.0*
    ─────────────
    Taxon_rank · *keep species rows*
    Sequence · *family order*
    Scientific_name ★ *also the join key*
    English_name_Clements_v2025 ★ *North American name*
    English_name_AviList ★ *world name*
    Species_code_Cornell_Lab ★ *also the page address and the eBird link*
    Family ★
    Family_English_name ★
    Order ★
    AvibaseID · *concept join under -world*
    Extinct_or_possibly_extinct ★ *extinction status under -world*`"]
    AVO["`AVONET v7
    *third_party/avonet, CC BY 4.0*
    *sheets AVONET1_BirdLife, AVONET2_eBird, AVONET3_BirdTree, AVONET_Raw_Data*
    ─────────────
    Species1 · *join key, BirdLife names*
    Species2 · *join key, eBird names*
    Species3 · *join key, BirdTree names*
    Species2_eBird · *raw specimen join key*
    Specimen.number · *audited raw-specimen exclusions*
    Avibase.ID1 · *concept join under -world*
    Avibase.ID2 · *concept join under -world*
    Order1-3 · *wingspan model groups*
    Beak.Length_Culmen ★ *bill*
    Tail.Length ★ *tail*
    Wing.Length ★ *wing chord*
    Mass ★ *also the head and body models*
    Mass.Source · *provenance kind and cross-sheet fallback*
    Inference · *marks inferred traits as near-match*
    Traits.inferred · *which traits were borrowed*
    Reference.species · *donor species for inferred traits*
    Habitat ★
    Trophic.Niche ★ *diet*
    Trophic.Level ★ *a second diet, where it says Omnivore*
    Family1-3 ✗
    Secondary1 ✗`"]
    FOX["`Fox, Brunton, and Shephard wingspans
    *third_party/foxwingspan, CC BY 4.0*
    ─────────────
    Species1 · *join key, BirdLife names*
    needs_prediction · *keep measured rows only*
    wingspan_reported_mid_all ★ *wingspan*
    wingspan_reported_min_all ★ *range*
    wingspan_reported_max_all ★ *range*`"]
    OCC["`GBIF occurrence search
    *live API; eBird CC BY 4.0, iNaturalist CC BY-NC 4.0*
    *eBird EOD and iNaturalist research-grade*
    ─────────────
    taxonKey · *birds only*
    country · *US or CA*
    datasetKey · *which source*
    verbatimScientificName · *the name as published*
    gadmGid · *state or province*
    gadmLevel0Gid · *on land or off*
    decimalLatitude · *each sea's box*
    decimalLongitude · *each sea's box*
    month ·
    eventDate · *episodes and years*`"]
    SENS["`eBird Sensitive Species list
    *web page*
    ─────────────
    species ·
    region ·
    date window ·`"]
    DL["`GBIF SQL download
    *world-regions.sql, world-admin2.sql, and county downloads; recorded in data/gbif-downloads.tsv, kept in fetched/*
    ─────────────
    datasetkey · *which source*
    level0gid · *under -world-download / -world-admin2: the country*
    level1gid · *under -world-download / -world-admin2: admin-1 subdivision*
    level2gid · *under -counties / -world-admin2: admin-2 unit*
    month ·
    v_scientificname · *the name as published*
    n · *records*
    years, first_year, last_year · *under -world-admin2: 10-year multi-year Rule C*`"]
    OFFDL["`GBIF SQL download: offshore cells
    *offshore-cells.sql (NA) and world-offshore.sql (global); kept in fetched/*
    ─────────────
    datasetkey · *eBird + iNaturalist (seas); eBird only (sea-distance)*
    lat10 · *the cell's latitude, in tenths*
    lon10 · *its longitude, in tenths*
    month ·
    v_scientificname · *the name as published*
    specieskey · *GBIF's key for it*
    n · *records*`"]
    MR["`Marine Regions EEZ × IHO v5
    *VLIZ, doi:10.14284/699, CC BY 4.0; generator-only in fetched/*
    ─────────────
    MRGID, MarRegion ★ *572 EEZ/High Seas parts*
    IHO_MRGID, IHO_Sea ★ *101 IHO Sea Areas*
    polygons · *local cell assignment only; never served*`"]
    NE["`Natural Earth 1:10m land and minor islands
    *public domain; pinned by hash, fetched*
    ─────────────
    polygons · *global under -world / -seas; west of 30° W for NA*`"]
    BACK["`GBIF backbone API
    *live*
    ─────────────
    key ·
    canonicalName ·
    rank · *species-rank synonyms only*
    family ·`"]
  end

  subgraph CODE["Tables maintained in code"]
    NAMES["`internal/taxonomy
    *Occurrence applies AviListRenames and CountedAs*
    ─────────────
    AviListRenames ★ *under Recorded as*
    CountedAs ★ *under Recorded as*
    SharedNames ★ *under Recorded as*
    DomesticForms ★ *under Recorded as*
    Renames · *AVONET's names*
    NearMatches ★ *near-match provenance*
    NearMatchSheets · *the sheet a near-match borrows from*
    OwnRowSheets · *the sheet a species' own row comes from*
    RawSpecimenExclusions · *audited AVONET_Raw_Data specimen errata*
    LumpedMassErrata · *cube-law modeled mass for pre-split lumps*
    NotInAviList · *dropped at step 2*
    EBirdCodes ★ *Cornell's eBird codes where they differ from AviList's*
    SpeciesCodes ★ *the simplest code is the id; the rest find it*
    OrderCommonNames ★ *order names*`"]
    TSENS["`taxonomy.EBirdSensitive
    ─────────────
    Species ·
    Region ·
    Where ✗ *eBird's wording, for checking*
    From ·
    To ·
    WithheldByEBird ★ *derived; noted on the species page*`"]
    DECL["`status.Declared
    *declared exceptions*
    ─────────────
    scientific name · *added to scope*
    reason · *printed in the build report*
    status.Exotic ★ *escapes off the index, with a reason each*`"]
    TRAIT["`internal/trait
    ─────────────
    Supplementary ★ *diets BirdView adds*
    plantFoodOf ★ *the plant half of a mixed diet*
    plantFoodOfSpecies ★ *the same, per species*`"]
  end

  PREV["`web/data/species.json, the previous build
  *the file birdview-ingest writes, read back by two generators*
  ─────────────
  id ·
  scientificName · *the species to look up*
  names · *the North American name, for birdview-names*`"]

  STATUSCMD(["birdview-status"])
  REGIONSCMD(["birdview-regions"])
  NAMESCMD(["birdview-names"])
  GBIFCMD(["birdview-gbifmap"])
  SEACMD(["birdview-sea"])

  subgraph DATA["Committed tables in data/"]
    STATUS["`status.tsv
    ─────────────
    name · *join key, as the records spell it*
    status ★ *established, rare, vagrant, historical, absent*
    region ★
    episodes ★
    years ★
    records ★
    commonest region ✗
    its records there ✗
    all bird records there ✗
    last seen ★`"]
    REGIONS["`region-presence.tsv *(world-country-presence.tsv.gz under -world)*
    ─────────────
    region id · *on total rows*
    every bird record there, by month · *the denominator*
    scientific name · *join key*
    region:jan|…|dec ★ *counts by month*
    ~ · *under the bar: counted, not listed*
    !flags ★ *months eBird withholds*`"]
    SN["`source-names.tsv
    *read only by the name-agreement check*
    ─────────────
    id ·
    scientific name ·
    ebird ·
    inaturalist ·`"]
    HREV["`habitat-review.tsv
    *one row per drawn species; the build fails when it falls behind*
    ─────────────
    scientific name · *join key*
    AVONET habitat · *as reviewed; checked against AVONET*
    status · *pending, proposed, or reviewed*
    additions ★ *reviewed rows only: habitat and reason*`"]
    NREV["`proportions-review.tsv
    *genus and family proportions, set by judgment; proposed until reviewed*
    ─────────────
    taxon · *genus, or family ending -idae*
    neck ratio ★ *empty keeps the family table*
    head factor ★ *empty is 1*
    body factor ★ *empty is 1*
    wingspan factor ★ *modeled wingspans only*
    status · *proposed or reviewed, with reviewer and date*`"]
    SEADIST["`sea-distance.tsv *(world-sea-distance.tsv under -world)*
    *eBird records on water, by distance from shore*
    ─────────────
    scientific name · *join key*
    under 10 km ★ *records*
    10 to 30 km ★ *records*
    30 km or more ★ *records*`"]
    WSEAS["`world-seas.tsv + world-sea-presence.tsv.gz + world-seasub-presence.tsv.gz
    *-seas: 101 IHO Sea Areas + 572 EEZ/High Seas parts*
    ─────────────
    MRGID id, name ★ *IHO Sea Area or EEZ/High Seas part*
    parent IHO id · *two-level hierarchy*
    sea:jan|…|dec ★ *counts by month*`"]
    COUNTIES["`county-presence/USA.33_1.tsv.gz *(world-admin1-presence/BRA.tsv.gz)*
    *one table per state or country, as region-presence.tsv*
    ─────────────
    #region · *county or admin-1 id and name*
    subdivision id · *on total rows*
    every bird record there, by month · *the denominator*
    scientific name · *join key*
    subdivision:jan|…|dec ★ *counts by month*
    ~ · *under the bar*`"]
    WREG["`world-regions.tsv
    *-world-catalog: from GBIF GADM 4.1 + Natural Earth Admin 0*
    ─────────────
    zone · *10 geographic zones*
    country id, name ★
    admin-1 parent, id, name ★
    variant names · *for Place search*`"]
    GT["`gbif-taxa.tsv
    *read by nothing yet*
    ─────────────
    gbif scientific name ✗
    gbif species key ✗
    avilist scientific name ✗
    tier ✗`"]
  end

  subgraph INGEST["birdview-ingest: eight steps, in memory; writes species.json, and counties apart"]
    direction TB
    S1(["Step 1: scope
    keep established or rare;
    add Declared and both halves
    of a shared name; flag Exotic"])
    S2(["Step 2: names and families
    join AviList on scientific name;
    drop NotInAviList;
    family order and colors"])
    S3(["Step 3: measurements
    own row from the eBird sheet,
    or the sheet OwnRowSheets names;
    else via Renames; else NearMatches,
    from the sheet NearMatchSheets names"])
    S4(["Step 4: segments
    head and body modeled from Mass,
    × any reviewed factor;
    neck from body × genus or family ratio;
    total length = sum of segments"])
    S5(["Step 5: habitat and diet
    AVONET's classes
    plus supplements"])
    S6(["Step 6: wingspan
    Fox's measured row if any;
    else a log-log fit on Wing.Length
    within the order, × any reviewed factor"])
    S7(["Step 7: not drawn
    species out of scope keep
    their status and evidence,
    named from AviList"])
    S8(["Step 8: regions
    attach counts, months, withheld flags;
    regions under the bar counted apart;
    peak share gives the top region;
    refine Marine as open ocean
    or sea near shore"])
  end

  CJSON["`web/data/counties.gob.gz *(world-admin1.gob.gz under -world)*
  *build artifact, not committed; admin-1 subdivisions or counties apart*
  ─────────────
  subdivision id, name, parent ★
  every bird record there, by month ★ *the denominator*
  each species' months there ★ *the filter and the 1 in N*
  under the bar · *the 1 in N, never a filter*
  withheld months ★`"]

  JSON["`web/data/species.json *(world.json under -world)*
  *build artifact, not committed*
  ─────────────
  id ★ *the page address*
  names ★
  scientificName ★
  speciesCode ★
  codeAliases · *find the species; their pages redirect*
  family ★
  familyCommon ★
  familyColor ★
  familyTextColor ★
  order ★
  segments ★ *each with its provenance, which also finds shared rows*
  totalLength ★ *with its provenance*
  wingspan ★ *with its provenance*
  wingChord ★ *with its provenance*
  mass ★ *with its provenance*
  habitats ★ *each with its origin*
  niches ★ *each with its origin*
  regions · *the region filter*
  regionCounts ★ *the 1 in N*
  regionMonths · *the month filter*
  regionWithheld ★
  belowRegions · *the 1 in N, never a filter*
  belowCounts · *the same*
  belowMonths · *the same*
  commonest ★
  families ★ *names, orders, colors*
  regionTotals · *the denominator*
  regionMonthlyTotals · *the denominator, by month*
  sourceVersions · *what the build was made from*
  exotic ★ *why it is off the index; /excluded*
  extinct ★ *extinction status under -world*
  undrawn ★ *status, region, episodes, years, records, last seen*`"]
  SERVER(["birdview server
  1 in N and the month filter,
  computed per request;
  species sharing a measured row,
  found from the provenance;
  exotics left off the index"])
  PAGES["pages
  the index
  a species
  compare
  not drawn"]

  OCC -->|"facet names by region, both sources;
  dates for each species in its top 3 regions"| STATUSCMD
  NAMES -->|"normalize every name"| STATUSCMD
  TSENS -->|"confirm withheld months"| STATUSCMD
  STATUSCMD -->|"recurrence on eBird's dates,
  iNaturalist's only where eBird withholds"| STATUS

  OCC -->|"facet names by region × 13 months;
  off-land counts for each sea"| REGIONSCMD
  NAMES -->|"normalize every name"| REGIONSCMD
  TSENS -->|"confirm withheld months"| REGIONSCMD
  REGIONSCMD -->|"count eBird, iNaturalist only in confirmed gaps;
  present at 1 per million; every count kept"| REGIONS
  DL -->|"-counties or -world-download: subdivisions"| REGIONSCMD
  WREG -->|"-world: catalog and zones"| REGIONSCMD
  REGIONS -->|"the parent's list"| REGIONSCMD
  REGIONSCMD -->|"listed if the parent lists it,
  at 1 per million and 5 records"| COUNTIES

  SENS -.->|"restated as facts"| TSENS
  OCC --> NAMESCMD -->|"records per source under each AviList name"| SN
  OCC -->|"species in eBird's US and Canada records"| GBIFCMD
  BACK --> GBIFCMD
  AVL --> GBIFCMD
  GBIFCMD --> GT

  PREV -->|"the species to look up"| REGIONSCMD
  PREV -->|"the species to look up"| NAMESCMD

  STATUS --> S1
  DECL --> S1
  S1 --> S2 --> S3 --> S4 --> S5 --> S6 --> S7 --> S8 --> JSON
  STATUS -->|"species left out of scope"| S7
  AVL --> S2
  AVL --> S7
  NAMES -->|"each species' simplest eBird code, and its aliases"| S2
  NAMES --> S3
  AVO --> S3
  AVO --> S4
  AVO --> S5
  TRAIT --> S5
  FOX --> S6
  AVO --> S6
  REGIONS --> S8
  WREG -->|"-world: catalog"| S8
  HREV -->|"reviewed additions"| S5
  NREV -->|"neck ratios; head and body factors"| S4
  OFFDL -->|"cells off land (world-offshore.sql)"| SEACMD
  OFFDL -->|"offshore cells (-seas)"| REGIONSCMD
  MR -->|"IHO Sea Areas & EEZ/High Seas polygons (-seas)"| REGIONSCMD
  NE -->|"on land? distance to shore"| SEACMD
  NE -->|"drop inland/shoreline cells (-seas)"| REGIONSCMD
  REGIONSCMD --> WSEAS
  WSEAS -->|"101 IHO seas into world.json; 572 EEZ/High Seas parts apart"| S8
  GT -->|"species key to AviList name"| SEACMD
  SEACMD --> SEADIST
  SEADIST -->|"with land counts: 25% beyond 10 km,
  80% on land or within 10 km"| S8
  NREV -->|"wingspan factors"| S6
  COUNTIES -->|"compiled apart from the species"| CJSON

  JSON --> SERVER
  CJSON -->|"-counties or -world; read for a chosen subdivision"| SERVER
  NAMES -->|"Recorded as, read directly"| SERVER
  TSENS -->|"withheld notes, read directly"| SERVER
  SERVER --> PAGES
```

GitHub draws the diagram from this source; BirdView serves a pre-rendered picture of it, so the
page needs no network.

## The steps

**Scope comes from recurrence.** `birdview-status` asks GBIF which names each land region records,
then fetches the dates behind each species in its three regions with the most records. From how
those dates fall into episodes and years it assigns a status: *established*, *rare*, *vagrant*,
*historical*, or *absent*. Established and rare species are in scope. eBird's dates count
everywhere; iNaturalist's count only in a region and month where eBird is confirmed to withhold
the species. `status.Declared`, a short list in code, adds species the open records cannot speak
for, each with its reason. See [where the data comes from](data.md#scope) and the
[decision to count eBird first](../river/requirements/decisions/decisions.md#countebirdfirst).

**Open ocean or near shore comes from distance to shore.** `birdview-sea` reads the offshore-cells
download's eBird records, drops each 0.1° cell whose center lies on Natural Earth's land, and bands
the rest by distance to shore, per species, into `data/sea-distance.tsv`. The ingest, after the
regions, gives every bird with Marine the refinement that follows: open ocean when a quarter of its
records on water lie more than 10 km out, sea near shore when fewer do or when 80% of all its
records lie on land or within 10 km; see [where the data comes from](data.md#open-ocean-or-near-shore).

**Proportions are reviewed by genus.** The neck ratio of step 4 comes from the family table in the
code, and the head and body from mass, unless `data/proportions-review.tsv` has a row for the bird's
genus or family; a row may also scale a modeled wingspan in step 6, never a measured one. Rows are
*proposed*, set by judgment, until a source other than photographs supports them; photographs
foreshorten the parts the figure draws
([decision](../river/requirements/decisions/decisions.md#photoreviewunreliable)).

**Region counts come from the same source.** `birdview-regions` asks GBIF for every name recorded
in every region, for the whole year and for each month. For species mostly seen at sea, it also
counts off-land records inside each of BirdView's sea boxes. A species is *present* in a region
when it reaches 1 record per million of all bird records there. eBird's records count everywhere;
iNaturalist's are added only where eBird's
[Sensitive Species list](data.md#when-the-sources-disagree-about-a-name) names the species and the
records confirm that eBird is withholding it. Records where a species stays under the bar are kept,
marked `~`: the ingest counts them in the *1 in N* and leaves the species off that region's list.

**Names are normalized before anything is matched.** Both commands map every published name onto
the AviList name by the same rules: a subspecies is reduced to its species, genus moves and names a
source files under another species are mapped through the tables in `internal/taxonomy`, and a
hybrid matches no species. `birdview-regions` applies these rules through `taxonomy.Occurrence`;
`birdview-status` applies the same tables in its own code and drops hybrids, which have no status.
Where a name table applies to a species, its page says so under *Recorded as*.

**The ingest joins everything into one file, in eight steps.** It keeps the in-scope species
(step 1), names them and their families from AviList (2), measures them from AVONET (3), models
the segments no source measures (4), assigns habitat and diet (5), takes wingspan from Fox where it
was measured and estimates it where it was not (6), records the species it does not draw and why
(7), and attaches the region counts (8). Counties are compiled apart, into `counties.gob.gz`, which
the server reads only with `-counties` and only for the counties chosen. Every metric carries its
provenance (*measured*, *near-match*, or *modeled*), and the page shows which. See
[what is measured and what is modeled](data.md).

**AVONET has three taxonomy sheets, and step 3 chooses between them.** A species' own row comes
from the eBird sheet unless `OwnRowSheets` names a narrower one: the eBird sheet's *Larus
argentatus* contains every herring gull, so European Herring Gull is read from the BirdLife sheet.
A species missing from the eBird sheet is looked up under its own name in the other two sheets,
then under the older names in `Renames`; either way the row is its own, so it counts as measured.
A species with no row of its own borrows a relative's, labeled *near-match*, from the sheet
`NearMatchSheets` names where one holds a narrower concept of that relative. If a named sheet lacks
the row, the build stops rather than fall back to a broader one.

**Escapes are flagged, not dropped.** `status.Exotic` lists in code the birds whose records here
are escapes or birds kept by people. The ingest marks each with its reason; the server leaves them
off the index and its controls, lists them at `/excluded`, and keeps their pages.

**The server does the last arithmetic.** The *1 in N* on a tile and the month filter depend on the
regions and months a reader selects, so they are computed per request from the counts and totals
in `species.json`. The server also finds species drawn from the same AVONET row, from their
provenance, and notes the shared measurements on both.

`birdview-boundaries` sits outside this pipeline. It writes `data/region-boundaries.json`, the
state, province, island, and sea outlines the Here button tests a reader's position against (from
Natural Earth and BirdView's own sea boxes); with `-counties` writes
`data/county-boundaries/<state>.json.gz`, the per-state county and census-division outlines (from
the U.S. Census Bureau and Statistics Canada) used for Here's second-stage lookup under `-counties`;
and with `-world` writes `data/world-region-boundaries.json` (country and territory outlines from
Natural Earth 1:10m Admin 0 countries and Admin 1 states/provinces) and
`data/world-admin1-boundaries/<country>.json.gz` (per-country admin-1 outlines from Natural Earth
1:10m Admin 1 states/provinces) used for Here's Stage-1/Stage-2 worldwide lookup under `-world`;
and with `-world-admin2` writes `data/world-admin2-boundaries/<admin1>.json.gz` (per-admin-1
subdivision outlines outside US/Canada from geoBoundaries CGAZ ADM2 release 6.0.0, CC BY 4.0) used
for Here's Stage-3 worldwide lookup under `-world`.
The server embeds or serves them directly; nothing in the dataset depends on them.

## Where to go next

- For what each figure means and how far to trust it: [where the data comes from](data.md).
- For running the pipeline yourself: [building BirdView](building.md).
- For every source's license, version, and hash: [the source register](../river/requirements/imports/imports.md).
