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
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"birdview/internal/geo"
	"birdview/internal/region"
	"birdview/internal/shapefile"
	"birdview/internal/taxonomy"
)

// Pinned Marine Regions v5 intersect archive and Natural Earth 5.1.1 land/island
// archives used strictly at generation time (imports.marine-regions,
// decisions.worldwideSeasAndMarineRegions).
const (
	mrIntersectSHA256 = "ba6fe7fc41e76bfe444a34c73aa7b0db613072bcf4fbe8825857f8e18c778fbe"
	mrIntersectStem   = "Intersect_EEZ_IHO_v5_20241010/Intersect_EEZ_IHO_v5_20241010"
	neLandSHA256      = "e547d749445eaa0964aba76738090ec88f5e63c4585122170f98c67a7ea922dc"
	neMinorSHA256     = "47c0b3ce26df7b4dbabdbb251023918cb2f5c83462a426288f1f253da7284db2"
)

type seaPoly struct {
	id       string // "MRGID:<MRGID>"
	name     string // MarRegion
	parentID string // "MRGID:<IHO_MRGID>"
	parent   string // IHO_Sea
	minX     float64
	maxX     float64
	minY     float64
	maxY     float64
	rings    [][][2]float64
}

type seaIndex struct {
	polys []seaPoly
	grid  map[[2]int][]int // 1-degree (lonCell, latCell) -> polygon indices
}

func newSeaIndex(polys []seaPoly) *seaIndex {
	idx := &seaIndex{polys: polys, grid: map[[2]int][]int{}}
	for pi, p := range polys {
		x0, x1 := int(math.Floor(p.minX)), int(math.Floor(p.maxX))
		y0, y1 := int(math.Floor(p.minY)), int(math.Floor(p.maxY))
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				k := [2]int{x, y}
				idx.grid[k] = append(idx.grid[k], pi)
			}
		}
	}
	return idx
}

func (idx *seaIndex) match(lat, lon float64) []int {
	cands := idx.grid[[2]int{int(math.Floor(lon)), int(math.Floor(lat))}]
	var out []int
	for _, pi := range cands {
		p := &idx.polys[pi]
		if lon < p.minX || lon > p.maxX || lat < p.minY || lat > p.maxY {
			continue
		}
		if pointInRings(lon, lat, p.rings) {
			out = append(out, pi)
		}
	}
	return out
}

// pointInRings applies the even-odd ray-casting rule over all rings of a
// multipolygon (outer rings and holes).
func pointInRings(x, y float64, rings [][][2]float64) bool {
	inside := false
	for _, r := range rings {
		for i, j := 0, len(r)-1; i < len(r); j, i = i, i+1 {
			xi, yi := r[i][0], r[i][1]
			xj, yj := r[j][0], r[j][1]
			if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
				inside = !inside
			}
		}
	}
	return inside
}

func loadMarineRegions(zipPath string) ([]seaPoly, error) {
	b, err := os.ReadFile(zipPath)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != mrIntersectSHA256 {
		return nil, fmt.Errorf("%s has SHA-256 %s, want pinned %s", zipPath, got, mrIntersectSHA256)
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return nil, err
	}
	readZipEntry := func(name string) ([]byte, error) {
		f, err := zr.Open(name)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return io.ReadAll(f)
	}
	shpBytes, err := readZipEntry(mrIntersectStem + ".shp")
	if err != nil {
		return nil, err
	}
	dbfBytes, err := readZipEntry(mrIntersectStem + ".dbf")
	if err != nil {
		return nil, err
	}
	geoms, err := shapefile.Polygons(shpBytes)
	if err != nil {
		return nil, err
	}
	recs, err := shapefile.Records(dbfBytes)
	if err != nil {
		return nil, err
	}
	if len(geoms) != len(recs) {
		return nil, fmt.Errorf("marine regions: %d polygons vs %d dbf records", len(geoms), len(recs))
	}
	out := make([]seaPoly, 0, len(recs))
	for i, rec := range recs {
		mrgid := strings.TrimSpace(rec["MRGID"])
		ihoID := strings.TrimSpace(rec["IHO_MRGID"])
		name := strings.TrimSpace(rec["MarRegion"])
		ihoName := strings.TrimSpace(rec["IHO_Sea"])
		if mrgid == "" || ihoID == "" || name == "" || ihoName == "" {
			return nil, fmt.Errorf("marine regions record %d: missing field (MRGID=%q, IHO_MRGID=%q)", i, mrgid, ihoID)
		}
		minX, maxX := math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for _, ring := range geoms[i] {
			for _, pt := range ring {
				if pt[0] < minX {
					minX = pt[0]
				}
				if pt[0] > maxX {
					maxX = pt[0]
				}
				if pt[1] < minY {
					minY = pt[1]
				}
				if pt[1] > maxY {
					maxY = pt[1]
				}
			}
		}
		out = append(out, seaPoly{
			id:       "MRGID:" + mrgid,
			name:     name,
			parentID: "MRGID:" + ihoID,
			parent:   ihoName,
			minX:     minX,
			maxX:     maxX,
			minY:     minY,
			maxY:     maxY,
			rings:    geoms[i],
		})
	}
	return out, nil
}

func loadGlobalShore(neDir string) (*geo.Shore, error) {
	files := []struct{ file, stem, want string }{
		{"ne_10m_land.zip", "ne_10m_land", neLandSHA256},
		{"ne_10m_minor_islands.zip", "ne_10m_minor_islands", neMinorSHA256},
	}
	var all [][][][2]float64
	for _, f := range files {
		p := filepath.Join(neDir, f.file)
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		if got := hex.EncodeToString(sum[:]); got != f.want {
			return nil, fmt.Errorf("%s has SHA-256 %s, want pinned %s", p, got, f.want)
		}
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return nil, err
		}
		sf, err := zr.Open(f.stem + ".shp")
		if err != nil {
			return nil, err
		}
		shp, err := io.ReadAll(sf)
		sf.Close()
		if err != nil {
			return nil, err
		}
		polys, err := shapefile.Polygons(shp)
		if err != nil {
			return nil, err
		}
		all = append(all, polys...)
	}
	return geo.NewShore(all, 180), nil
}

func writeWorldSeasCatalog(outPath string, polys []seaPoly) error {
	ihoNames := map[string]string{}
	for _, p := range polys {
		ihoNames[p.parentID] = p.parent
	}
	type item struct{ id, name string }
	ihos := make([]item, 0, len(ihoNames))
	for id, name := range ihoNames {
		ihos = append(ihos, item{id, name})
	}
	sort.Slice(ihos, func(i, j int) bool {
		if ihos[i].name != ihos[j].name {
			return ihos[i].name < ihos[j].name
		}
		return ihos[i].id < ihos[j].id
	})
	subs := append([]seaPoly(nil), polys...)
	sort.Slice(subs, func(i, j int) bool {
		if subs[i].parentID != subs[j].parentID {
			return subs[i].parentID < subs[j].parentID
		}
		if subs[i].name != subs[j].name {
			return subs[i].name < subs[j].name
		}
		return subs[i].id < subs[j].id
	})

	var buf bytes.Buffer
	buf.WriteString("# Worldwide Marine Regions sea catalog (IHO Sea Areas -> EEZ / High Seas parts).\n")
	buf.WriteString("# Derived from Flanders Marine Institute (VLIZ) Intersect_EEZ_IHO_v5_20241010 (doi:10.14284/699, CC BY 4.0).\n")
	buf.WriteString("# Generated by cmd/birdview-regions -seas (decisions.worldwideSeasAndMarineRegions); no geometry is stored.\n")
	buf.WriteString("# Format: Z<tab>zone | M<tab>id<tab>name<tab>zone | E<tab>parent_id<tab>id<tab>name\n")
	buf.WriteString("Z\tSeas & Oceans\n")
	for _, s := range ihos {
		fmt.Fprintf(&buf, "M\t%s\t%s\tSeas & Oceans\n", s.id, s.name)
	}
	for _, s := range subs {
		fmt.Fprintf(&buf, "E\t%s\t%s\t%s\n", s.parentID, s.id, s.name)
	}
	return os.WriteFile(outPath, buf.Bytes(), 0o644)
}

type seaStats struct {
	RowsRead       int64
	UniqueCells    int
	LandCells      int
	MatchedCells   int
	UnmatchedWater int
	IHOSeas        int
	SubSeas        int
	TotalRecords   int64
	OrphanRecords  int64
}

func runWorldSeas(mrZip, neDir, downloadZip, dataPath, catalogOut, seaOut, seaSubOut string) (seaStats, error) {
	var stats seaStats
	log.Printf("birdview-regions: loading Marine Regions polygons from %s ...", mrZip)
	polys, err := loadMarineRegions(mrZip)
	if err != nil {
		return stats, err
	}
	if err := writeWorldSeasCatalog(catalogOut, polys); err != nil {
		return stats, err
	}
	log.Printf("birdview-regions: wrote %s (%d EEZ/High Seas parts)", catalogOut, len(polys))

	log.Printf("birdview-regions: indexing Marine Regions (%d polygons) and Natural Earth global land ...", len(polys))
	idx := newSeaIndex(polys)
	shore, err := loadGlobalShore(neDir)
	if err != nil {
		return stats, err
	}

	species, err := loadSpecies(dataPath)
	if err != nil {
		return stats, err
	}

	zr, err := zip.OpenReader(downloadZip)
	if err != nil {
		return stats, err
	}
	defer zr.Close()
	if len(zr.File) != 1 {
		return stats, fmt.Errorf("%s holds %d files, want 1", downloadZip, len(zr.File))
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		return stats, err
	}
	defer rc.Close()

	ihoRaw := map[string]map[string]map[int]map[string]int64{}
	subRaw := map[string]map[string]map[int]map[string]int64{}
	type cellKey struct{ lat10, lon10 int }
	type cellAssign struct {
		subIDs []string
		ihoIDs []string
	}
	cellCache := map[cellKey]cellAssign{}

	pool := map[string]string{}
	intern := func(s string) string {
		if v, ok := pool[s]; ok {
			return v
		}
		pool[s] = s
		return s
	}

	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	col := map[string]int{}
	for line := 0; sc.Scan(); line++ {
		f := strings.Split(sc.Text(), "\t")
		if line == 0 {
			for i, name := range f {
				col[name] = i
			}
			for _, want := range []string{"datasetkey", "lat10", "lon10", "month", "v_scientificname", "n"} {
				if _, ok := col[want]; !ok {
					return stats, fmt.Errorf("download missing column %q", want)
				}
			}
			continue
		}
		stats.RowsRead++
		lat10, err1 := strconv.Atoi(f[col["lat10"]])
		lon10, err2 := strconv.Atoi(f[col["lon10"]])
		m, err3 := strconv.Atoi(f[col["month"]])
		n, err4 := strconv.ParseInt(f[col["n"]], 10, 64)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || m < 1 || m > 12 {
			continue
		}
		ck := cellKey{lat10, lon10}
		asgn, seen := cellCache[ck]
		if !seen {
			stats.UniqueCells++
			lat, lon := (float64(lat10)+0.5)/10, (float64(lon10)+0.5)/10
			if shore.OnLand(lat, lon) {
				stats.LandCells++
			} else {
				pis := idx.match(lat, lon)
				if len(pis) == 0 {
					stats.UnmatchedWater++
				} else {
					stats.MatchedCells++
					ihoSeen := map[string]bool{}
					for _, pi := range pis {
						p := &polys[pi]
						asgn.subIDs = append(asgn.subIDs, p.id)
						if !ihoSeen[p.parentID] {
							ihoSeen[p.parentID] = true
							asgn.ihoIDs = append(asgn.ihoIDs, p.parentID)
						}
					}
				}
			}
			cellCache[ck] = asgn
		}
		if len(asgn.ihoIDs) == 0 {
			continue
		}
		dsKey := intern(f[col["datasetkey"]])
		sci := intern(f[col["v_scientificname"]])
		for _, iid := range asgn.ihoIDs {
			addSeaRaw(ihoRaw, iid, dsKey, m, sci, n)
		}
		for _, sid := range asgn.subIDs {
			addSeaRaw(subRaw, sid, dsKey, m, sci, n)
		}
	}
	if err := sc.Err(); err != nil {
		return stats, err
	}

	aviName := make(map[string]string, len(species))
	drawnName := make(map[string]bool, len(species))
	for _, sp := range species {
		lc := strings.ToLower(sp)
		aviName[lc] = sp
		drawnName[lc] = true
	}

	ihoNameByID := map[string]string{}
	subNameByID := map[string]string{}
	subParentByID := map[string]string{}
	for _, p := range polys {
		ihoNameByID[p.parentID] = p.parent
		subNameByID[p.id] = p.name
		subParentByID[p.id] = p.parentID
	}

	downloadName := strings.TrimSuffix(filepath.Base(downloadZip), ".zip")

	ihoIDs := make([]string, 0, len(ihoRaw))
	for id := range ihoRaw {
		ihoIDs = append(ihoIDs, id)
	}
	sort.Strings(ihoIDs)

	ihoRegionsOf := map[string][]region.Reported{}
	ihoTotals := make(map[string]int64, len(ihoIDs))
	ihoMonthly := make(map[string][12]int64, len(ihoIDs))
	ihoListed := make(map[string]map[string]bool, len(ihoIDs))

	for _, id := range ihoIDs {
		m, err := measureWith(ihoRaw[id], id, aviName, taxonomy.WorldOccurrence, taxonomy.WorldSharedNames)
		if err != nil {
			return stats, err
		}
		ihoTotals[id] = m.total
		ihoMonthly[id] = m.monthlyTotal
		stats.TotalRecords += m.total
		stats.IHOSeas++
		listed := map[string]bool{}
		for _, sp := range species {
			lc := strings.ToLower(sp)
			if m.counts[lc] == 0 {
				continue
			}
			if m.present[lc] {
				listed[sp] = true
			}
			rep := region.Reported{ID: id, Records: m.counts[lc], Below: !m.present[lc], Withheld: m.withheld[lc]}
			if mo := m.monthly[lc]; mo != nil {
				rep.Months = *mo
			}
			ihoRegionsOf[sp] = append(ihoRegionsOf[sp], rep)
		}
		ihoListed[id] = listed
		for n, c := range m.counts {
			if !drawnName[n] {
				stats.OrphanRecords += c
			}
		}
	}

	seaRule := fmt.Sprintf(
		"# Worldwide IHO Sea Area presence (Marine Regions Intersect_EEZ_IHO_v5_20241010, doi:10.14284/699).\n"+
			"# From GBIF download %s (doi recorded in data/gbif-downloads.tsv); Natural Earth 1:10m land cells dropped.\n",
		downloadName)
	if err := writeWith(seaOut, species, ihoRegionsOf, ihoNameByID, ihoTotals, ihoMonthly, seaRule, true); err != nil {
		return stats, err
	}

	subIDs := make([]string, 0, len(subRaw))
	for id := range subRaw {
		subIDs = append(subIDs, id)
	}
	sort.Strings(subIDs)

	subRegionsOf := map[string][]region.Reported{}
	subTotals := make(map[string]int64, len(subIDs))
	subMonthly := make(map[string][12]int64, len(subIDs))

	for _, id := range subIDs {
		parentListed := ihoListed[subParentByID[id]]
		m, err := measureWith(subRaw[id], id, aviName, taxonomy.WorldOccurrence, taxonomy.WorldSharedNames)
		if err != nil {
			return stats, err
		}
		subTotals[id] = m.total
		subMonthly[id] = m.monthlyTotal
		stats.SubSeas++
		for _, sp := range species {
			lc := strings.ToLower(sp)
			if m.counts[lc] == 0 {
				continue
			}
			listed := m.present[lc] && parentListed[sp] && m.counts[lc] >= minCountyRecords
			rep := region.Reported{ID: id, Records: m.counts[lc], Below: !listed}
			if mo := m.monthly[lc]; mo != nil {
				rep.Months = *mo
			}
			if listed {
				rep.Withheld = m.withheld[lc]
			}
			subRegionsOf[sp] = append(subRegionsOf[sp], rep)
		}
	}

	subRule := fmt.Sprintf(
		"# Worldwide EEZ-by-IHO and High Seas presence (Marine Regions Intersect_EEZ_IHO_v5_20241010, doi:10.14284/699).\n"+
			"# Parent-IHO gated with at least %d records; from GBIF download %s.\n",
		minCountyRecords, downloadName)
	if err := writeWith(seaSubOut, species, subRegionsOf, subNameByID, subTotals, subMonthly, subRule, true); err != nil {
		return stats, err
	}

	log.Printf("birdview-regions: seas processed: %d rows, %d cells (%d land dropped, %d matched Marine Regions, %d unmatched water), %d IHO seas, %d EEZ/High Seas parts, %d/%d orphan records (%.4f%%)",
		stats.RowsRead, stats.UniqueCells, stats.LandCells, stats.MatchedCells, stats.UnmatchedWater,
		stats.IHOSeas, stats.SubSeas, stats.OrphanRecords, stats.TotalRecords,
		100*float64(stats.OrphanRecords)/float64(max(int64(1), stats.TotalRecords)))
	return stats, nil
}

func addSeaRaw(dst map[string]map[string]map[int]map[string]int64, id, dsKey string, month int, sci string, n int64) {
	byDS := dst[id]
	if byDS == nil {
		byDS = map[string]map[int]map[string]int64{}
		dst[id] = byDS
	}
	byMo := byDS[dsKey]
	if byMo == nil {
		byMo = map[int]map[string]int64{}
		byDS[dsKey] = byMo
	}
	for _, m := range [2]int{0, month} {
		bySci := byMo[m]
		if bySci == nil {
			bySci = map[string]int64{}
			byMo[m] = bySci
		}
		bySci[sci] += n
	}
}
