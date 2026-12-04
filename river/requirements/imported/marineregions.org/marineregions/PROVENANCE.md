# marine-regions — provenance

**Nothing is vendored here.** `Intersect_EEZ_IHO_v5_20241010.zip` is 124 MB of worldwide maritime
polygons and VLIZ kindly requests that users not make Marine Regions products available for
download elsewhere. The archive is kept locally in gitignored `fetched/marine-regions/`, verified
against its SHA-256 hash when BirdView's sea presence tables are regenerated, and never committed
or served to browsers. See [imports.md](../../../imports/imports.md#marine-regions) for the
adoption record.

## What is read

| Item | Value |
| --- | --- |
| **Landing page** | https://www.marineregions.org/downloads.php (*Marineregions: intersect of EEZs and IHO areas*) |
| **DOI** | https://doi.org/10.14284/699 |
| **Version** | Version 5 (2024-10-10), created from World EEZ v12 and IHO Sea Areas v3 |
| **Archive** | `Intersect_EEZ_IHO_v5_20241010.zip` · 124,170,555 bytes · SHA-256 `ba6fe7fc41e76bfe444a34c73aa7b0db613072bcf4fbe8825857f8e18c778fbe` |
| **License** | CC BY 4.0 (confirmed in `LICENSE_EEZ_IHO_v5.txt` inside the archive) |
| **Read** | `Intersect_EEZ_IHO_v5_20241010.shp` and `.dbf`: 572 polygons (546 EEZ-by-IHO intersections + 26 High Seas of IHO parts), partitioning all 101 IHO Sea Areas (`IHO_MRGID` / `IHO_Sea`) |
| **Consumer** | `cmd/birdview-regions -seas`, which refuses an archive with any other SHA-256 |
| **Output** | Committed derived sea catalog and presence tables (`data/world-seas.tsv`, `data/world-sea-presence.tsv.gz`, `data/world-seasub-presence/*.tsv.gz`, and North American sea rows in `data/region-presence.tsv`); zero VLIZ polygon geometry is committed or served |

**Verified 2026-12-02** by downloading `Intersect_EEZ_IHO_v5_20241010.zip` from
`marineregions.org`, inspecting `LICENSE_EEZ_IHO_v5.txt` (CC BY 4.0), hashing the archive, and
verifying that its 572 records have 572 unique `MRGID`s and cover all 101 IHO Sea Areas with zero
gaps against `World_Seas_IHO_v3.zip` (which carries CC BY-NC-SA 4.0 and is therefore not ingested).
