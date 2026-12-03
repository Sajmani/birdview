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
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"birdview/internal/boundary"
	"birdview/internal/region"
)

// Natural Earth 1:10m Admin 0 Countries source pinned by SHA-256
// (decisions.worldwideRegionsAndBoundaries, imports.natural-earth).
const (
	admin0URL    = "https://naciscdn.org/naturalearth/10m/cultural/ne_10m_admin_0_countries.zip"
	admin0SHA256 = "ce1ac7036499a0edd641fbc093cd209a98f96a49d2eca8480aaacad35138a7f6"
	admin0Stem   = "ne_10m_admin_0_countries"

	worldBoundaryBudget = 200 << 10
)

// worldAdmin0Overrides maps Natural Earth admin_0 codes whose ADM0_A3 / ISO_A3_EH
// differs from GBIF's GADM level-0 code.
var worldAdmin0Overrides = map[string]string{
	"KOS": "XKO", // Kosovo
	"CYN": "ZNC", // Northern Cyprus
	"WSB": "XAD", // Akrotiri
	"ESB": "XAD", // Dhekelia
	"PGA": "XSP", // Spratly Islands
	"SOL": "SOM", // Somaliland (inside GADM Somalia)
	"CLP": "XCL", // Clipperton Island
	"KAS": "Z01", // Siachen Glacier
	"CNM": "CYP", // Cyprus UN Buffer Zone
	"HKG": "CHN", // Fallback if GADM treats Hong Kong inside CHN
	"MAC": "CHN", // Fallback if GADM treats Macao inside CHN
}

// worldAtolls maps Natural Earth UMI ISO 3166-2 codes to all GADM UMI level-1 IDs.
var worldAtolls = map[string]string{
	"UM-67": "UMI.4_1", // Johnston
	"UM-71": "UMI.6_1", // Midway
	"UM-76": "UMI.7_1", // Navassa
	"UM-79": "UMI.9_1", // Wake
	"UM-81": "UMI.1_1", // Baker
	"UM-84": "UMI.2_1", // Howland
	"UM-86": "UMI.3_1", // Jarvis
	"UM-95": "UMI.8_1", // Palmyra
}

// neTerritoryExtract maps Natural Earth admin_1 rows (by iso_3166_2 or gu_a3)
// into distinct GADM level-0 Stage-1 territories that admin_0 lumps under a sovereign.
func extractedTerritoryID(rec map[string]string, cat *region.Catalog) (string, bool) {
	switch iso := rec["iso_3166_2"]; iso {
	case "NL-BQ1", "NL-BQ2", "NL-BQ3":
		return "BES", true
	case "NO-21":
		return "SJM", true
	case "CN-X01~":
		return "XPI", true
	case "IN-JK":
		if _, ok := cat.Get("Z01"); ok {
			return "Z01", true
		}
	case "IN-AR":
		if _, ok := cat.Get("Z07"); ok {
			return "Z07", true
		}
	}
	if rec["adm0_a3"] == "NOR" && strings.EqualFold(rec["name"], "Jan Mayen") {
		return "SJM", true
	}
	switch gu := rec["gu_a3"]; gu {
	case "GLP", "GUF", "MTQ", "MYT", "REU", "CCK", "CXR", "BVT", "TKL", "CLP", "PFA":
		if gu == "CLP" {
			return "XCL", true
		}
		if gu == "PFA" {
			return "XPI", true
		}
		if _, ok := cat.Get(gu); ok {
			return gu, true
		}
	}
	return "", false
}

// skipWorldStage2 lists GADM countries where Natural Earth's admin_1 scheme
// represents incompatible administrative boundaries (e.g. Singapore's CDCs vs
// GADM's Planning Regions) so Stage 1 serves the country cleanly.
var skipWorldStage2 = map[string]bool{
	"SGP": true,
}

func runWorld(admin0Path, admin1Path, catalogPath, worldOut, admin1Dir string) error {
	f, err := os.Open(catalogPath)
	if err != nil {
		return fmt.Errorf("opening world catalog %s: %w", catalogPath, err)
	}
	cat, err := region.LoadWorld(f)
	f.Close()
	if err != nil {
		return fmt.Errorf("loading world catalog: %w", err)
	}

	admin0Zip, err := loadChecked(admin0Path, admin0URL, admin0SHA256)
	if err != nil {
		return fmt.Errorf("Natural Earth admin-0 archive: %w", err)
	}
	admin1Zip, err := load(admin1Path)
	if err != nil {
		return fmt.Errorf("Natural Earth admin-1 archive: %w", err)
	}

	shp0, rec0, err := readShapefileZip(admin0Zip, admin0Stem)
	if err != nil {
		return fmt.Errorf("reading admin-0 shapefile: %w", err)
	}
	shp1, rec1, err := readShapefileZip(admin1Zip, stem)
	if err != nil {
		return fmt.Errorf("reading admin-1 shapefile: %w", err)
	}

	stage2Files, err := buildWorldStage2(cat, shp0, rec0, shp1, rec1)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(admin1Dir, 0o755); err != nil {
		return err
	}
	// Remove stale files so Stage-2 directory stays exact across refreshes.
	if old, err := filepath.Glob(filepath.Join(admin1Dir, "*.json.gz")); err == nil {
		for _, p := range old {
			os.Remove(p)
		}
	}
	subCountries := make([]string, 0, len(stage2Files))
	for cid := range stage2Files {
		subCountries = append(subCountries, cid)
	}
	sort.Strings(subCountries)
	hasSub := make(map[string]bool, len(subCountries))
	var maxSubGZ, totalSubGZ int
	var maxSubCID string
	for _, cid := range subCountries {
		bf := stage2Files[cid]
		gz, err := encodeFittedGzip(bf, worldBoundaryBudget, cid)
		if err != nil {
			return fmt.Errorf("Stage-2 %s: %w", cid, err)
		}
		if err := os.WriteFile(filepath.Join(admin1Dir, cid+".json.gz"), gz, 0o644); err != nil {
			return err
		}
		hasSub[cid] = true
		totalSubGZ += len(gz)
		if len(gz) > maxSubGZ {
			maxSubGZ = len(gz)
			maxSubCID = cid
		}
	}
	log.Printf("wrote %d Stage-2 admin-1 boundary files to %s (total %d B gzipped, max %s = %d B)",
		len(subCountries), admin1Dir, totalSubGZ, maxSubCID, maxSubGZ)

	stage1Raw, err := buildWorldStage1Raw(cat, shp0, rec0, shp1, rec1, hasSub)
	if err != nil {
		return err
	}
	stage1Bytes, stage1GZ, tol, err := encodeStage1Fitted(stage1Raw)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(worldOut), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(worldOut, stage1Bytes, 0o644); err != nil {
		return err
	}
	log.Printf("wrote %s (%d countries/territories, tol=%d, %d B raw, %d B gzipped)",
		worldOut, len(stage1Raw.Land), tol, len(stage1Bytes), stage1GZ)
	return nil
}

// rawLand collects raw shapefile rings and metadata before simplification so
// tolerances can be retried cleanly without losing polygon precision.
type rawLand struct {
	id, region string
	sub        bool
	territory  bool
	bboxArea   float64
	rings      [][][2]float64
}

type rawBoundaryFile struct {
	Source string
	Land   []rawLand
}

func ringsBboxArea(rings [][][2]float64) float64 {
	minX, maxX := math.Inf(1), math.Inf(-1)
	minY, maxY := math.Inf(1), math.Inf(-1)
	for _, ring := range rings {
		for _, p := range ring {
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
	if math.IsInf(minX, 1) {
		return 0
	}
	return (maxX - minX) * (maxY - minY)
}

func resolveAdmin0GADM(rec map[string]string, cat *region.Catalog) (string, bool) {
	adm := rec["ADM0_A3"]
	iso := rec["ISO_A3_EH"]
	if ov, ok := worldAdmin0Overrides[adm]; ok {
		if _, exists := cat.Get(ov); exists {
			return ov, true
		}
	}
	if _, exists := cat.Get(adm); exists {
		return adm, true
	}
	if iso != "" && iso != "-99" {
		if _, exists := cat.Get(iso); exists {
			return iso, true
		}
	}
	return "", false
}

func buildWorldStage1Raw(cat *region.Catalog, shp0 [][][][2]float64, rec0 []map[string]string, shp1 [][][][2]float64, rec1 []map[string]string, hasSub map[string]bool) (*rawBoundaryFile, error) {
	byID := map[string]*rawLand{}
	addRings := func(id string, territory bool, rings [][][2]float64) {
		rg, ok := cat.Get(id)
		if !ok {
			return
		}
		l := byID[id]
		if l == nil {
			l = &rawLand{id: id, region: rg.Slug(), sub: hasSub[id], territory: territory}
			byID[id] = l
		} else if territory {
			l.territory = true
		}
		l.rings = append(l.rings, rings...)
	}

	// 1. Overseas/disputed territories extracted from NE admin-1 first so their
	// polygons are preserved cleanly and resolve ahead of enclosing sovereigns.
	extracted := map[string]bool{}
	for i, rec := range rec1 {
		id, ok := extractedTerritoryID(rec, cat)
		if !ok {
			continue
		}
		extracted[id] = true
		addRings(id, true, shp1[i])
	}

	// 2. Global countries from NE admin-0 (except where replaced completely by
	// extracted admin-1 polygons, though unioning avoids holes if admin-0 is partial).
	for i, rec := range rec0 {
		id, ok := resolveAdmin0GADM(rec, cat)
		if !ok || extracted[id] {
			continue
		}
		addRings(id, false, shp0[i])
	}

	lands := make([]rawLand, 0, len(byID))
	for _, l := range byID {
		l.bboxArea = ringsBboxArea(l.rings)
		lands = append(lands, *l)
	}
	// Place smaller-bbox polygons (enclaves like VAT/SMR/LSO and island/overseas
	// territories like GUF/REU/SJM/BES) ahead of larger sovereign multipolygons so
	// Point-in-Polygon resolves enclaves and territories first.
	sort.Slice(lands, func(i, j int) bool {
		if lands[i].territory != lands[j].territory {
			return lands[i].territory
		}
		if lands[i].bboxArea != lands[j].bboxArea {
			return lands[i].bboxArea < lands[j].bboxArea
		}
		return lands[i].id < lands[j].id
	})
	return &rawBoundaryFile{
		Source: "Natural Earth 1:10m admin-0 countries and admin-1 states/provinces, version 5.1.1, public domain",
		Land:   lands,
	}, nil
}

func encodeStage1Fitted(raw *rawBoundaryFile) ([]byte, int, int32, error) {
	for _, tol := range []int32{8, 12, 16, 22, 28, 35, 45, 55, 70} {
		bf := &boundary.File{Source: raw.Source, Land: make([]boundary.Land, 0, len(raw.Land))}
		for _, rl := range raw.Land {
			var encRings [][]int32
			// Preserve coastal accuracy for small territories and island nations; only
			// huge continental landmasses and multi-island giants use coarser tol.
			ringTol := tol
			if (rl.bboxArea < 5.0 || rl.territory) && ringTol > 6 {
				ringTol = 6
			} else if rl.bboxArea < 50.0 && ringTol > 20 {
				ringTol = 20
			}
			// Drop sub-tolerance coastal islet slivers only on large landmasses with
			// many rings; small nations and single-island territories keep every ring.
			allowDrop := rl.bboxArea > 1.0 && len(rl.rings) > 20
			for _, ring := range rl.rings {
				if enc := encodeStage1Ring(ring, ringTol, allowDrop); enc != nil {
					encRings = append(encRings, enc)
				}
			}
			if len(encRings) == 0 && allowDrop {
				for _, ring := range rl.rings {
					if enc := encodeStage1Ring(ring, tol, false); enc != nil {
						encRings = append(encRings, enc)
					}
				}
			}
			if len(encRings) == 0 {
				continue
			}
			bf.Land = append(bf.Land, boundary.Land{Region: rl.region, ID: rl.id, Sub: rl.sub, Rings: encRings})
		}
		rawBytes, err := encode(bf)
		if err != nil {
			return nil, 0, 0, err
		}
		gz, err := gzipReproducible(rawBytes)
		if err != nil {
			return nil, 0, 0, err
		}
		if len(gz) <= worldBoundaryBudget {
			return rawBytes, len(gz), tol, nil
		}
		log.Printf("Stage-1 tolerance=%d is %d B gzipped (> %d B budget); trying coarser tolerance", tol, len(gz), worldBoundaryBudget)
	}
	return nil, 0, 0, fmt.Errorf("Stage-1 world boundaries exceed %d-byte gzip budget even at tol=26", worldBoundaryBudget)
}

// encodeStage1Ring quantizes and simplifies a Stage-1 polygon ring without
// reverting collapsed small rings back to all unsimplified shapefile points.
func encodeStage1Ring(ring [][2]float64, tolerance int32, allowDrop bool) []int32 {
	var pts [][2]int32
	for _, p := range ring {
		q := [2]int32{int32(math.Round(p[0] * boundary.Scale)), int32(math.Round(p[1] * boundary.Scale))}
		if len(pts) == 0 || pts[len(pts)-1] != q {
			pts = append(pts, q)
		}
	}
	if len(pts) > 1 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	if len(pts) < 3 {
		return nil
	}
	var lat float64
	for _, p := range pts {
		lat += float64(p[1])
	}
	squash := math.Cos(lat / float64(len(pts)) / boundary.Scale * math.Pi / 180)
	simple := simplify(pts, tolerance, squash)
	if len(simple) < 3 {
		far := 0
		var bestD float64
		for i, p := range pts {
			if d := dist2(p, pts[0], squash); d > bestD {
				bestD, far = d, i
			}
		}
		bestIdx, maxPerp := -1, 0.0
		for i, p := range pts {
			if i == 0 || i == far {
				continue
			}
			if d := segDist(p, pts[0], pts[far], squash); d > maxPerp {
				maxPerp, bestIdx = d, i
			}
		}
		if bestIdx < 0 || maxPerp == 0 || (allowDrop && maxPerp < float64(tolerance)*0.6) {
			return nil
		}
		tri := []int{0, bestIdx, far}
		sort.Ints(tri)
		simple = [][2]int32{pts[tri[0]], pts[tri[1]], pts[tri[2]]}
	}
	out := make([]int32, 0, 2*len(simple))
	var px, py int32
	for _, p := range simple {
		out = append(out, p[0]-px, p[1]-py)
		px, py = p[0], p[1]
	}
	return out
}

func encodeFittedGzip(raw *rawBoundaryFile, budget int, label string) ([]byte, error) {
	for _, tol := range []int32{4, 6, 8, 10, 12, 16, 20, 28, 36} {
		bf := &boundary.File{Source: raw.Source, Land: make([]boundary.Land, 0, len(raw.Land))}
		for _, rl := range raw.Land {
			var encRings [][]int32
			for _, ring := range rl.rings {
				if enc := encodeRing(ring, tol); enc != nil {
					encRings = append(encRings, enc)
				}
			}
			if len(encRings) == 0 {
				continue
			}
			bf.Land = append(bf.Land, boundary.Land{Region: rl.region, ID: rl.id, Rings: encRings})
		}
		b, err := encode(bf)
		if err != nil {
			return nil, err
		}
		gz, err := gzipReproducible(b)
		if err != nil {
			return nil, err
		}
		if len(gz) <= budget {
			return gz, nil
		}
	}
	return nil, fmt.Errorf("%s exceeds %d-byte gzip budget at maximum tolerance", label, budget)
}

type subIndex struct {
	byCode  map[string]region.Region
	byExact map[string][]region.Region
	byStrip map[string][]region.Region
}

// worldSubNameOverrides maps normalized Natural Earth names/regions to GADM
// level-1 names where official reorganizations or naming conventions differ.
var worldSubNameOverrides = map[string]string{
	"IND|delhi":         "NCT of Delhi",
	"RUS|moskva":        "Moscow City",
	"RUS|sakha yakutia": "Sakha",
	"ESP|canary is":     "Islas Canarias",
}

func buildWorldStage2(cat *region.Catalog, shp0 [][][][2]float64, rec0 []map[string]string, shp1 [][][][2]float64, rec1 []map[string]string) (map[string]*rawBoundaryFile, error) {
	// Index GADM level-1 children per country for lookup.
	indices := map[string]*subIndex{}
	for _, cid := range cat.LandIDs() {
		if skipWorldStage2[cid] {
			continue
		}
		children := cat.ChildrenOf(cid)
		if len(children) == 0 {
			continue
		}
		idx := &subIndex{
			byCode:  map[string]region.Region{},
			byExact: map[string][]region.Region{},
			byStrip: map[string][]region.Region{},
		}
		for _, ch := range children {
			if ch.Code != "" {
				idx.byCode[ch.Code] = ch
			}
			names := append([]string{ch.Name}, ch.Variants...)
			seenE := map[string]bool{}
			seenS := map[string]bool{}
			for _, n := range names {
				e := normAdmin1(n, false)
				if e != "" && !seenE[e] {
					seenE[e] = true
					idx.byExact[e] = append(idx.byExact[e], ch)
				}
				s := normAdmin1(n, true)
				if s != "" && !seenS[s] {
					seenS[s] = true
					idx.byStrip[s] = append(idx.byStrip[s], ch)
				}
			}
		}
		indices[cid] = idx
	}

	// Resolve each NE admin-1 row's GADM level-0 country + level-1 subdivision.
	perCountry := map[string]map[string]*rawLand{}
	addSub := func(cid string, sub region.Region, rings [][][2]float64) {
		if perCountry[cid] == nil {
			perCountry[cid] = map[string]*rawLand{}
		}
		rl := perCountry[cid][sub.ID]
		if rl == nil {
			rl = &rawLand{id: sub.ID, region: sub.Slug()}
			perCountry[cid][sub.ID] = rl
		}
		rl.rings = append(rl.rings, rings...)
	}
	for i, rec := range rec1 {
		if len(shp1[i]) == 0 {
			continue
		}
		cid := ""
		if ex, ok := extractedTerritoryID(rec, cat); ok {
			cid = ex
		} else {
			c0, ok := resolveAdmin0ForAdmin1(rec, cat)
			if !ok {
				continue
			}
			cid = c0
		}
		idx := indices[cid]
		if idx == nil {
			continue
		}
		sub, ok := matchNEAdmin1(cid, rec, idx, cat)
		if !ok {
			continue
		}
		addSub(cid, sub, shp1[i])
	}
	// Hong Kong and Macau live in Natural Earth admin-0 and GADM China level-1.
	for i, rec := range rec0 {
		switch rec["ADM0_A3"] {
		case "HKG":
			if sub, ok := cat.Get("CHN.HKG"); ok {
				addSub("CHN", sub, shp0[i])
			}
		case "MAC":
			if sub, ok := cat.Get("CHN.MAC"); ok {
				addSub("CHN", sub, shp0[i])
			}
		}
	}

	out := map[string]*rawBoundaryFile{}
	for cid, subsMap := range perCountry {
		if len(subsMap) == 0 {
			continue
		}
		lands := make([]rawLand, 0, len(subsMap))
		for _, rl := range subsMap {
			rl.bboxArea = ringsBboxArea(rl.rings)
			lands = append(lands, *rl)
		}
		sort.Slice(lands, func(i, j int) bool {
			if lands[i].bboxArea != lands[j].bboxArea {
				return lands[i].bboxArea < lands[j].bboxArea
			}
			return lands[i].id < lands[j].id
		})
		out[cid] = &rawBoundaryFile{
			Source: "Natural Earth 1:10m admin-1 states and provinces, version 5.1.1, public domain",
			Land:   lands,
		}
	}
	return out, nil
}

func resolveAdmin0ForAdmin1(rec map[string]string, cat *region.Catalog) (string, bool) {
	adm := rec["adm0_a3"]
	if ov, ok := worldAdmin0Overrides[adm]; ok {
		if _, exists := cat.Get(ov); exists {
			return ov, true
		}
	}
	if _, exists := cat.Get(adm); exists {
		return adm, true
	}
	return "", false
}

func matchNEAdmin1(cid string, rec map[string]string, idx *subIndex, cat *region.Catalog) (region.Region, bool) {
	// 1. Exact USPS / Canada Post codes (parity with North America).
	if (cid == "USA" || cid == "CAN") && rec["postal"] != "" {
		if r, ok := idx.byCode[rec["postal"]]; ok {
			return r, true
		}
	}
	// 2. U.S. Minor Outlying Islands by ISO 3166-2.
	if cid == "UMI" {
		if id, ok := worldAtolls[rec["iso_3166_2"]]; ok {
			return cat.Get(id)
		}
		return region.Region{}, false
	}
	// 3. Collect candidate NE names cleanly; GBR uses geonunit (England, Scotland,
	// Wales, Northern Ireland) and metropolitan France uses region (13 post-2016 régions).
	var cands []string
	if cid == "GBR" && rec["geonunit"] != "" {
		cands = append(cands, rec["geonunit"])
	}
	if cid == "FRA" && rec["gu_a3"] == "FXX" && rec["region"] != "" {
		cands = append(cands, rec["region"])
	}
	if cid == "ESP" && rec["region"] != "" {
		cands = append(cands, rec["region"])
	}
	for _, field := range []string{rec["name"], rec["name_en"], rec["name_local"], rec["gn_name"], rec["woe_name"]} {
		if field != "" {
			cands = append(cands, field)
		}
	}
	if alt := rec["name_alt"]; alt != "" {
		for _, part := range strings.Split(alt, "|") {
			if part != "" {
				cands = append(cands, part)
			}
		}
	}
	for _, c := range cands {
		if want, ok := worldSubNameOverrides[cid+"|"+normAdmin1(c, false)]; ok {
			if hits := idx.byExact[normAdmin1(want, false)]; len(hits) == 1 {
				return hits[0], true
			}
		}
	}
	// Try exact normalized match first across all candidates.
	for _, c := range cands {
		if hits := idx.byExact[normAdmin1(c, false)]; len(hits) == 1 {
			return hits[0], true
		}
	}
	// Then stripped-admin-type fallback where unique in this country.
	for _, c := range cands {
		if hits := idx.byStrip[normAdmin1(c, true)]; len(hits) == 1 {
			return hits[0], true
		}
	}
	return region.Region{}, false
}

var admin1StripWords = map[string]bool{
	"province": true, "provinces": true, "state": true, "states": true,
	"region": true, "regions": true, "oblast": true, "krai": true, "kray": true,
	"prefecture": true, "governorate": true, "department": true, "departement": true,
	"district": true, "municipality": true, "territory": true, "autonomous": true,
	"republic": true, "county": true, "canton": true, "city": true, "metropolitan": true,
	"okrug": true, "special": true, "capital": true, "federal": true, "central": true,
	"de": true, "du": true, "del": true, "la": true, "of": true,
}

func normAdmin1(s string, strip bool) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		switch r {
		case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą':
			r = 'a'
		case 'ç', 'ć', 'č', 'ĉ', 'ċ':
			r = 'c'
		case 'ď', 'đ', 'ð':
			r = 'd'
		case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
			r = 'e'
		case 'ĝ', 'ğ', 'ġ', 'ģ':
			r = 'g'
		case 'ĥ', 'ħ':
			r = 'h'
		case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı':
			r = 'i'
		case 'ĵ':
			r = 'j'
		case 'ķ':
			r = 'k'
		case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
			r = 'l'
		case 'ñ', 'ń', 'ņ', 'ň':
			r = 'n'
		case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő':
			r = 'o'
		case 'ŕ', 'ŗ', 'ř':
			r = 'r'
		case 'ś', 'ŝ', 'ş', 'š':
			r = 's'
		case 'ţ', 'ť', 'ŧ':
			r = 't'
		case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų':
			r = 'u'
		case 'ŵ':
			r = 'w'
		case 'ý', 'ÿ', 'ŷ':
			r = 'y'
		case 'ź', 'ż', 'ž':
			r = 'z'
		case 'ß':
			b.WriteString("ss")
			space = false
			continue
		case 'æ':
			b.WriteString("ae")
			space = false
			continue
		case 'œ':
			b.WriteString("oe")
			space = false
			continue
		case 'þ':
			b.WriteString("th")
			space = false
			continue
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			space = false
		} else if !unicode.Is(unicode.Mn, r) && !space {
			b.WriteByte(' ')
			space = true
		}
	}
	norm := strings.TrimSpace(b.String())
	if !strip || norm == "" {
		return norm
	}
	var kept []string
	for _, tok := range strings.Fields(norm) {
		if !admin1StripWords[tok] {
			kept = append(kept, tok)
		}
	}
	if len(kept) == 0 {
		return norm
	}
	return strings.Join(kept, " ")
}
