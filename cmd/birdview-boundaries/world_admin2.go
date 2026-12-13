// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"birdview/internal/boundary"
)

// Pinned geoBoundaries CGAZ ADM2 release 6.0.0 archive (CC BY 4.0).
// See river/requirements/imported/geoboundaries.org/cgaz-adm2/PROVENANCE.md.
const (
	geoBoundariesADM2SHA256 = "598f6c70893d60a35b96eb0dc31fd1c045e69177e4b8203407710306f6585de1"
	geoBoundariesADM2Stem   = "geoBoundariesCGAZ_ADM2"
	geoBoundariesADM2Source = "Administrative boundary data provided by geoBoundaries (William & Mary geoLab, CGAZ ADM2 release 6.0.0), https://www.geoboundaries.org/, CC BY 4.0"
)

// readAdmin2Index reads data/world-admin2-index.tsv and returns non-US/CA
// admin-2 units grouped by their parent admin-1 GID.
func readAdmin2Index(path string) (map[string][]gadmCounty, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string][]gadmCounty{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.Split(line, "\t")
		if len(fs) < 3 {
			continue
		}
		gid2, gid1, name := fs[0], fs[1], fs[2]
		if strings.HasPrefix(gid1, "USA.") || strings.HasPrefix(gid1, "CAN.") {
			continue // US/CA keep U.S. Census + Statistics Canada boundaries
		}
		out[gid1] = append(out[gid1], gadmCounty{id: gid2, name: name})
	}
	return out, sc.Err()
}

func loadAdmin1BoundaryFile(dir, iso string) (*boundary.File, error) {
	p := filepath.Join(dir, iso+".json.gz")
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gr.Close()
	raw, err := io.ReadAll(gr)
	if err != nil {
		return nil, err
	}
	return boundary.Parse(raw)
}

func polySamplePoints(rings [][][2]float64) (cx, cy, vx, vy, fx, fy float64, ok bool) {
	minX, minY := math.Inf(1), math.Inf(1)
	maxX, maxY := math.Inf(-1), math.Inf(-1)
	var sumX, sumY float64
	var cnt int
	for _, r := range rings {
		for _, p := range r {
			if !ok {
				fx, fy = p[0], p[1]
				ok = true
			}
			if p[0] < minX {
				minX = p[0]
			}
			if p[0] > maxX {
				maxX = p[0]
			}
			if p[1] < minY {
				minY = p[1]
			}
			if p[1] > maxY {
				maxY = p[1]
			}
		}
	}
	if !ok {
		return 0, 0, 0, 0, 0, 0, false
	}
	for _, p := range rings[0] {
		sumX += p[0]
		sumY += p[1]
		cnt++
	}
	if cnt > 0 {
		vx, vy = sumX/float64(cnt), sumY/float64(cnt)
	}
	return (minX + maxX) / 2, (minY + maxY) / 2, vx, vy, fx, fy, true
}

// admin2NameCandidates generates progressively normalized candidate names for
// matching geoBoundaries ADM2 shapeName strings against GADM 4.1 level-2 names.
func admin2NameCandidates(raw string) []string {
	raw = decodeLatin1(strings.TrimSpace(raw))
	if raw == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	add(raw)
	// Strip parenthetical qualifiers like "London (City)".
	if i := strings.IndexByte(raw, '('); i > 0 {
		add(raw[:i])
	}
	// Strip common administrative suffixes/prefixes used inconsistently between
	// geoBoundaries and GADM.
	norm := normPlaceName(raw)
	words := strings.Fields(norm)
	if len(words) > 1 {
		stripSuffix := map[string]bool{
			"district": true, "county": true, "municipality": true, "municipio": true,
			"province": true, "provincia": true, "prefecture": true, "department": true,
			"departamento": true, "canton": true, "region": true, "borough": true,
			"city": true, "shire": true, "parish": true, "commune": true, "raion": true,
			"rayon": true, "oblast": true, "okr": true, "okres": true, "powiat": true,
			"kreis": true, "landkreis": true, "arrondissement": true, "comarca": true,
			"partido": true, "concelho": true, "distrito": true, "regency": true,
			"kabupaten": true, "kota": true, "shi": true, "gun": true, "xian": true,
		}
		if stripSuffix[words[len(words)-1]] {
			add(strings.Join(words[:len(words)-1], " "))
		}
		if stripSuffix[words[0]] {
			add(strings.Join(words[1:], " "))
		}
	}
	return out
}

// runWorldAdmin2 builds per-admin-1 Stage-3 boundary packs outside USA and CAN
// from the hash-pinned geoBoundaries CGAZ ADM2 release 6.0.0 archive
// (decisions.worldwideAdmin2Rollout, tech.regionBoundaries).
func runWorldAdmin2(gbZipPath, indexPath, admin1Dir, outDir string, tolerance int32) error {
	zipBytes, err := os.ReadFile(gbZipPath)
	if err != nil {
		return fmt.Errorf("reading geoBoundaries archive %s: %w", gbZipPath, err)
	}
	sum := sha256.Sum256(zipBytes)
	if got := hex.EncodeToString(sum[:]); got != geoBoundariesADM2SHA256 {
		return fmt.Errorf("%s SHA-256 is %s, want pinned %s", gbZipPath, got, geoBoundariesADM2SHA256)
	}
	byAdm1, err := readAdmin2Index(indexPath)
	if err != nil {
		return fmt.Errorf("reading admin-2 index %s: %w", indexPath, err)
	}

	// Build matchers per admin-1 and fallback per country.
	adm1Matchers := make(map[string]*stateMatcher, len(byAdm1))
	byCountry := map[string][]gadmCounty{}
	parentOf := map[string]string{}
	for gid1, units := range byAdm1 {
		adm1Matchers[gid1] = newStateMatcher(units)
		iso, _, _ := strings.Cut(gid1, ".")
		byCountry[iso] = append(byCountry[iso], units...)
		for _, u := range units {
			parentOf[u.id] = gid1
		}
	}
	countryMatchers := make(map[string]*stateMatcher, len(byCountry))
	for iso, units := range byCountry {
		countryMatchers[iso] = newStateMatcher(units)
	}

	log.Printf("reading %s...", gbZipPath)
	shapes, records, err := readShapefileZip(zipBytes, geoBoundariesADM2Stem)
	if err != nil {
		return err
	}

	// Cache admin-1 boundary files per country for spatial parent lookup.
	adm1Files := map[string]*boundary.File{}
	getAdm1File := func(iso string) *boundary.File {
		if f, ok := adm1Files[iso]; ok {
			return f
		}
		f, err := loadAdmin1BoundaryFile(admin1Dir, iso)
		if err != nil {
			adm1Files[iso] = nil
			return nil
		}
		adm1Files[iso] = f
		return f
	}

	// Accumulate matched polygons by gid1 -> gid2 -> raw rings.
	matchedPolys := map[string]map[string][][][2]float64{}
	var seenPolys, matchedCount int
	for i, rec := range records {
		iso := strings.TrimSpace(rec["shapeGroup"])
		if iso == "" || iso == "USA" || iso == "CAN" {
			continue
		}
		if len(byCountry[iso]) == 0 {
			continue
		}
		seenPolys++
		rings := shapes[i]
		if len(rings) == 0 {
			continue
		}
		cands := admin2NameCandidates(rec["shapeName"])
		if len(cands) == 0 {
			continue
		}

		// Step 1: spatial lookup of parent admin-1 GID.
		var gid1, gid2 string
		if af := getAdm1File(iso); af != nil {
			if cx, cy, vx, vy, fx, fy, ok := polySamplePoints(rings); ok {
				if id := af.Lookup(cy, cx); id != "" {
					gid1 = id
				} else if id := af.Lookup(vy, vx); id != "" {
					gid1 = id
				} else if id := af.Lookup(fy, fx); id != "" {
					gid1 = id
				}
			}
		}
		if gid1 != "" {
			if m := adm1Matchers[gid1]; m != nil {
				if id, err := m.match(cands...); err == nil && id != "" {
					gid2 = id
				}
			}
		}
		// Step 2: if spatial lookup missed (e.g. border shift or coastal centroid),
		// accept a unique country-wide normalized name match.
		if gid2 == "" {
			if cm := countryMatchers[iso]; cm != nil {
				if id, err := cm.match(cands...); err == nil && id != "" {
					gid2 = id
					gid1 = parentOf[id]
				}
			}
		}
		if gid2 == "" || gid1 == "" {
			continue
		}
		matchedCount++
		if matchedPolys[gid1] == nil {
			matchedPolys[gid1] = map[string][][][2]float64{}
		}
		matchedPolys[gid1][gid2] = append(matchedPolys[gid1][gid2], rings...)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	gid1s := make([]string, 0, len(matchedPolys))
	for g := range matchedPolys {
		gid1s = append(gid1s, g)
	}
	sort.Strings(gid1s)

	var totalUnits, totalBytes, maxBytes int
	for _, gid1 := range gid1s {
		byID := matchedPolys[gid1]
		gid2s := make([]string, 0, len(byID))
		for g2 := range byID {
			gid2s = append(gid2s, g2)
		}
		sort.Strings(gid2s)

		// Encode with tolerance, widening if needed to stay within the 200 KB
		// compressed budget (tech.regionBoundaries).
		var gz []byte
		tol := tolerance
		for attempt := 0; attempt < 5; attempt++ {
			bf := &boundary.File{Source: geoBoundariesADM2Source}
			for _, g2 := range gid2s {
				var qrings [][]int32
				for _, ring := range byID[g2] {
					if q := encodeCountyRing(ring, tol); len(q) >= 6 {
						qrings = append(qrings, q)
					}
				}
				if len(qrings) > 0 {
					bf.Land = append(bf.Land, boundary.Land{
						Region: g2,
						ID:     g2,
						Rings:  qrings,
					})
				}
			}
			if len(bf.Land) == 0 {
				gz = nil
				break
			}
			raw, err := encode(bf)
			if err != nil {
				return err
			}
			gz, err = gzipReproducible(raw)
			if err != nil {
				return err
			}
			if len(gz) <= worldBoundaryBudget {
				totalUnits += len(bf.Land)
				break
			}
			tol *= 2
		}
		if len(gz) == 0 {
			continue
		}
		if len(gz) > worldBoundaryBudget {
			return fmt.Errorf("%s exceeds 200 KB budget even at tolerance %d (%d bytes)", gid1, tol, len(gz))
		}
		if err := os.WriteFile(filepath.Join(outDir, gid1+".json.gz"), gz, 0o644); err != nil {
			return err
		}
		totalBytes += len(gz)
		if len(gz) > maxBytes {
			maxBytes = len(gz)
		}
	}

	var indexTotal int
	for _, u := range byAdm1 {
		indexTotal += len(u)
	}
	log.Printf("birdview-boundaries: world-admin2 wrote %d admin-1 files (%d/%d GADM units matched, %d polygons matched of %d), total %.2f MB, max %d bytes",
		len(gid1s), totalUnits, indexTotal, matchedCount, seenPolys, float64(totalBytes)/(1<<20), maxBytes)
	return nil
}
