# natural-earth — provenance

**Nothing is vendored here.** The archive is public domain and could be committed, but it is
14 MB of worldwide boundaries of which BirdView uses 69 polygons, so it is pinned by hash and
fetched when the boundary file is regenerated. See [imports.md](../../../imports/imports.md#natural-earth)
for the adoption record.

## What is fetched

| Item | Value |
| --- | --- |
| **Landing page** | https://www.naturalearthdata.com/downloads/10m-cultural-vectors/10m-admin-1-states-provinces/ |
| **Download** | `https://naciscdn.org/naturalearth/10m/cultural/ne_10m_admin_1_states_provinces.zip` |
| **Version** | 5.1.1, per the archive's own `ne_10m_admin_1_states_provinces.VERSION.txt` |
| **Archive** | 14,909,524 bytes · SHA-256 `efc59726337323058f9446210adc96673179cd344e053666ee3d28cb58ba2b05` |
| **Read** | `ne_10m_admin_1_states_provinces.shp` and `.dbf`, 4,596 records worldwide |
| **Consumer** | `cmd/birdview-boundaries`, which refuses an archive with any other hash |
| **Output** | `data/region-boundaries.json`, committed |

**Verified 2026-10-18** by fetching the archive with `curl` and hashing it. The same day its
attribute table was read to confirm the five atolls BirdView covers are present, under ISO
3166-2 codes UM-67 (Johnston Atoll), UM-71 (Midway Islands), UM-76 (Navassa Island), UM-95
(Palmyra Atoll) and UM-79 (Wake Atoll). The US and Canadian units carry ISO 3166-2 codes whose
suffix is the postal abbreviation BirdView's region slugs use.

## Refreshing

Natural Earth versions the whole release. Fetch the new archive, update the hash here and in the
generator, regenerate, and read the diff of `data/region-boundaries.json`: a boundary that moved
by more than simplification would explain is worth a look before it ships.

## Also fetched: land and minor islands

| Item | Value |
| --- | --- |
| **Downloads** | `https://naciscdn.org/naturalearth/10m/physical/ne_10m_land.zip` and `https://naciscdn.org/naturalearth/10m/physical/ne_10m_minor_islands.zip` |
| **Version** | 5.1.1, per each archive's `.VERSION.txt` |
| **Archives** | land 3,269,070 bytes · SHA-256 `e547d749445eaa0964aba76738090ec88f5e63c4585122170f98c67a7ea922dc`; minor islands 314,932 bytes · SHA-256 `47c0b3ce26df7b4dbabdbb251023918cb2f5c83462a426288f1f253da7284db2` |
| **Read** | each `.shp`, every polygon reaching west of 30° W |
| **Consumer** | `cmd/birdview-sea`, which refuses an archive with any other hash and caches it in the temporary directory |
| **Output** | `data/sea-distance.tsv`, committed |

**Verified 2026-11-08** by fetching both with `curl` and hashing them; adopted 2026-11-09
([tech.seaDistanceTable](../../../local/tech/delivery.md#seadistancetable)).

## Also fetched under `-world`: admin-0 countries

| Item | Value |
| --- | --- |
| **Landing page** | https://www.naturalearthdata.com/downloads/10m-cultural-vectors/10m-admin-0-countries/ |
| **Download** | `https://naciscdn.org/naturalearth/10m/cultural/ne_10m_admin_0_countries.zip` |
| **Version** | 5.1.1, per `ne_10m_admin_0_countries.VERSION.txt` |
| **Archive** | 4,930,492 bytes · SHA-256 `ce1ac7036499a0edd641fbc093cd209a98f96a49d2eca8480aaacad35138a7f6` |
| **Read** | `ne_10m_admin_0_countries.shp` and `.dbf`, 258 sovereign/country records worldwide (plus overseas/territory polygons from `ne_10m_admin_1_states_provinces.zip` for Stage-1 territories and Stage-2 per-country admin-1 files) |
| **Consumer** | `cmd/birdview-boundaries -world`, which refuses either archive with any other hash |
| **Output** | `data/world-region-boundaries.json` and `data/world-admin1-boundaries/*.json.gz`, committed |

**Verified 2026-12-01** by fetching `ne_10m_admin_0_countries.zip` with `curl`, confirming `VERSION.txt` (`5.1.1`), and recording its SHA-256.

