# geoboundaries — provenance

**Nothing is vendored here.** The archive is 149 MB (global WGS84 shapefile of 49,349 ADM2
polygons across 218 countries/territories) from which BirdView derives compact per-admin-1
level-2 boundary files (`<= 200 KB` compressed each), so it is pinned by hash and never committed.
See [imports.md](../../../imports/imports.md#geoboundaries) for the license record and attribution
requirement.

## What is fetched

| Item | Value |
| --- | --- |
| **Landing page** | https://www.geoboundaries.org/ |
| **Download** | `https://github.com/wmgeolab/geoBoundaries/raw/main/releaseData/CGAZ/geoBoundariesCGAZ_ADM2.zip` |
| **License** | https://creativecommons.org/licenses/by/4.0/ (CC BY 4.0) |
| **Version** | geoBoundaries CGAZ ADM2 release 6.0.0 |
| **Archive** | 155,911,064 bytes · SHA-256 `598f6c70893d60a35b96eb0dc31fd1c045e69177e4b8203407710306f6585de1` |
| **Read** | `geoBoundariesCGAZ_ADM2.shp` and `.dbf` (49,349 ADM2 polygons in `GCS_WGS_1984`, fields `shapeName`, `shapeID`, `shapeGroup`, `shapeType`) |
| **Consumer** | `cmd/birdview-boundaries`, which verifies the SHA-256 before reading |
| **Output** | Sharded compressed admin-2 boundary packs outside `USA` and `CAN` |

**Verified 2026-12-12** by downloading `geoBoundariesCGAZ_ADM2.zip` into `fetched/geoboundaries/`
and confirming its SHA-256 matches the Git LFS pointer on `wmgeolab/geoBoundaries`.
