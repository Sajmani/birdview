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
	"compress/gzip"
	"context"
	"fmt"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"birdview/internal/gbif"
	"birdview/internal/region"
	"birdview/internal/taxonomy"
)

const (
	// minAdmin2UnitRecords omits sparsely birded non-US/CA admin-2 units with
	// fewer than 100 total eBird records (decisions.worldwideAdmin2Rollout).
	minAdmin2UnitRecords = 100
	// admin2RecencyYears is the sliding recency window anchored to the GBIF
	// download's created year (Rule C, decisions.worldwideAdmin2Rollout).
	admin2RecencyYears = 10
	admin2Shards       = 16
)

type admin2YearAgg struct {
	firstYear int
	lastYear  int
	maxMoYrs  int
}

func (a *admin2YearAgg) merge(fy, ly, yrs int) {
	if fy > 0 && (a.firstYear == 0 || fy < a.firstYear) {
		a.firstYear = fy
	}
	if ly > a.lastYear {
		a.lastYear = ly
	}
	if yrs > a.maxMoYrs {
		a.maxMoYrs = yrs
	}
}

func (a admin2YearAgg) qualifies(minLastYear int) bool {
	multiYear := (a.firstYear > 0 && a.lastYear > a.firstYear) || a.maxMoYrs >= 2
	return multiYear && a.lastYear >= minLastYear
}

// downloadCreatedYear reads the created year (e.g. 2026) for key from
// data/gbif-downloads.tsv so the 10-year sliding recency window tracks the
// download automatically (decisions.worldwideAdmin2Rollout).
func downloadCreatedYear(downloadsPath, key string) (int, error) {
	f, err := os.Open(downloadsPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fs := strings.Split(line, "\t")
		if len(fs) >= 3 && fs[0] == key {
			if len(fs[2]) >= 4 {
				yr, err := strconv.Atoi(fs[2][:4])
				if err == nil && yr >= 2020 {
					return yr, nil
				}
			}
		}
	}
	return 0, fmt.Errorf("download key %q not found in %s", key, downloadsPath)
}

func loadAdmin2NameCache(path string) (map[string]map[string]string, error) {
	out := map[string]map[string]string{}
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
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
		gid1, gid2, name := fs[0], fs[1], fs[2]
		if out[gid1] == nil {
			out[gid1] = map[string]string{}
		}
		out[gid1][gid2] = name
	}
	return out, sc.Err()
}

func saveAdmin2NameCache(path string, cache map[string]map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var lines []string
	for gid1, m := range cache {
		for gid2, name := range m {
			lines = append(lines, gid1+"\t"+gid2+"\t"+name)
		}
	}
	sort.Strings(lines)
	var b strings.Builder
	b.WriteString("# Cached GADM 4.1 level-2 names from GBIF /geocode/gadm/<admin1>/subdivisions.\n")
	for _, l := range lines {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// fetchMissingAdmin2Names populates GADM level-2 names for every admin-1 unit
// not yet in cache using GBIF's GADM endpoint, writing the cache on completion.
func fetchMissingAdmin2Names(ctx context.Context, adm1IDs []string, cachePath string) (map[string]map[string]string, error) {
	cache, err := loadAdmin2NameCache(cachePath)
	if err != nil {
		return nil, err
	}
	var todo []string
	for _, id := range adm1IDs {
		if len(cache[id]) == 0 {
			todo = append(todo, id)
		}
	}
	if len(todo) == 0 {
		return cache, nil
	}
	log.Printf("birdview-regions: fetching GADM level-2 names for %d admin-1 units from GBIF...", len(todo))
	client := gbif.NewClient()
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 8)
	var done int
	for _, gid1 := range todo {
		wg.Add(1)
		sem <- struct{}{}
		go func(id string) {
			defer wg.Done()
			defer func() { <-sem }()
			subs, err := client.Subdivisions(ctx, id)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				log.Printf("birdview-regions: warning: GADM subdivisions for %s: %v", id, err)
				return
			}
			m := make(map[string]string, len(subs))
			for _, s := range subs {
				m[s.ID] = s.Name
			}
			if len(m) > 0 {
				cache[id] = m
			}
			done++
			if done%250 == 0 || done == len(todo) {
				log.Printf("birdview-regions: GADM level-2 names %d/%d", done, len(todo))
			}
		}(gid1)
	}
	wg.Wait()
	if err := saveAdmin2NameCache(cachePath, cache); err != nil {
		return nil, err
	}
	return cache, nil
}

// loadAdmin1ListedMap loads the set of listed species for each admin-1 unit in
// country iso from data/world-admin1-presence/<ISO>.tsv.gz.
func loadAdmin1ListedMap(admin1Dir, iso string) (map[string]map[string]bool, error) {
	p := filepath.Join(admin1Dir, iso+".tsv.gz")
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
	table, _, _, err := (*region.Catalog)(nil).LoadPresence(gr)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]bool{}
	for sp, rs := range table {
		for _, r := range rs {
			if r.Below {
				continue
			}
			if out[r.ID] == nil {
				out[r.ID] = map[string]bool{}
			}
			out[r.ID][sp] = true
		}
	}
	return out, nil
}

func shardOf(gid1 string) int {
	h := fnv.New32a()
	h.Write([]byte(gid1))
	return int(h.Sum32() % admin2Shards)
}

// resolveAdmin2Species maps a GBIF raw binomial to its AviList lowercase key
// using the exact same synonym function as measureWith.
func resolveAdmin2Species(rawName string, aviName map[string]string) string {
	trimmed := strings.TrimSpace(rawName)
	lc := strings.ToLower(trimmed)
	if _, ok := aviName[lc]; ok {
		return lc
	}
	if mapped := taxonomy.WorldOccurrence(trimmed); mapped != "" {
		mlc := strings.ToLower(mapped)
		if _, ok := aviName[mlc]; ok {
			return mlc
		}
	}
	return lc
}

// processWorldAdmin2Download builds worldwide admin-2 presence tables using
// Rule C (decisions.worldwideAdmin2Rollout), recalibrating US/CA in countyDir
// and writing non-US/CA tables to outDir plus a unified startup index at
// indexPath.
func processWorldAdmin2Download(ctx context.Context, downloadZip, downloadsTSV string, downloadYear int,
	species []string, admin1Dir, countyDir, outDir, indexPath, nameCachePath string) error {

	key := strings.TrimSuffix(filepath.Base(downloadZip), ".zip")
	if downloadYear == 0 {
		yr, err := downloadCreatedYear(downloadsTSV, key)
		if err != nil {
			return err
		}
		downloadYear = yr
	}
	minLastYear := downloadYear - admin2RecencyYears
	log.Printf("birdview-regions: processing world-admin2 download %s (Rule C: n>=%d, >=2 years, last_year>=%d, unit floor>=%d)",
		key, minCountyRecords, minLastYear, minAdmin2UnitRecords)

	zr, err := zip.OpenReader(downloadZip)
	if err != nil {
		return err
	}
	defer zr.Close()
	if len(zr.File) != 1 {
		return fmt.Errorf("%s holds %d files, want 1", downloadZip, len(zr.File))
	}

	// Pass 1: count eBird records per admin-2 unit and partition rows into 16
	// temporary shard files by level1gid so Pass 2 stays within ~500 MB RAM.
	tmpDir, err := os.MkdirTemp("", "bv-admin2-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	shardFiles := make([]*os.File, admin2Shards)
	shardBufs := make([]*bufio.Writer, admin2Shards)
	for i := 0; i < admin2Shards; i++ {
		sf, err := os.Create(filepath.Join(tmpDir, fmt.Sprintf("shard-%02d.tsv", i)))
		if err != nil {
			return err
		}
		shardFiles[i] = sf
		shardBufs[i] = bufio.NewWriterSize(sf, 256<<10)
	}

	zf, err := zr.File[0].Open()
	if err != nil {
		return err
	}
	sc := bufio.NewScanner(zf)
	sc.Buffer(make([]byte, 1<<20), 4<<20)

	var col map[string]int
	unitTotals := map[string]int64{} // gid2 -> total eBird+iNat records
	unitISO := map[string]string{}   // gid2 -> level0gid
	unitAdm1 := map[string]string{}  // gid2 -> level1gid
	var rowsRead int64

	for sc.Scan() {
		line := sc.Text()
		fs := strings.Split(line, "\t")
		if col == nil {
			col = map[string]int{}
			for i, h := range fs {
				col[h] = i
			}
			for _, req := range []string{"datasetkey", "level0gid", "level1gid", "level2gid", "month", "v_scientificname", "n", "years", "first_year", "last_year"} {
				if _, ok := col[req]; !ok {
					zf.Close()
					return fmt.Errorf("%s missing column %q", downloadZip, req)
				}
			}
			continue
		}
		rowsRead++
		ds := fs[col["datasetkey"]]
		iso := fs[col["level0gid"]]
		gid1 := fs[col["level1gid"]]
		gid2 := fs[col["level2gid"]]
		if gid1 == "" || gid2 == "" {
			continue
		}
		n, err := strconv.ParseInt(fs[col["n"]], 10, 64)
		if err != nil || n <= 0 {
			continue
		}
		if ds == gbif.EBirdDatasetKey {
			unitTotals[gid2] += n
		} else if _, seen := unitTotals[gid2]; !seen {
			unitTotals[gid2] += 0
		}
		if _, seen := unitISO[gid2]; !seen {
			unitISO[gid2] = iso
			unitAdm1[gid2] = gid1
		}
		sh := shardOf(gid1)
		// Write compact 9-column shard row: iso, gid1, gid2, ds, month, name, n, years, fy, ly
		w := shardBufs[sh]
		w.WriteString(iso)
		w.WriteByte('\t')
		w.WriteString(gid1)
		w.WriteByte('\t')
		w.WriteString(gid2)
		w.WriteByte('\t')
		w.WriteString(ds)
		w.WriteByte('\t')
		w.WriteString(fs[col["month"]])
		w.WriteByte('\t')
		w.WriteString(fs[col["v_scientificname"]])
		w.WriteByte('\t')
		w.WriteString(fs[col["n"]])
		w.WriteByte('\t')
		w.WriteString(fs[col["years"]])
		w.WriteByte('\t')
		w.WriteString(fs[col["first_year"]])
		w.WriteByte('\t')
		w.WriteString(fs[col["last_year"]])
		w.WriteByte('\n')
	}
	zf.Close()
	if err := sc.Err(); err != nil {
		return err
	}
	for i := 0; i < admin2Shards; i++ {
		if err := shardBufs[i].Flush(); err != nil {
			return err
		}
		shardFiles[i].Close()
	}

	// Determine qualifying admin-2 units: keep all US/CA units (preserving
	// 100% alignment with existing data/county-boundaries/) and all non-US/CA
	// units with >= minAdmin2UnitRecords eBird records.
	qualify := map[string]bool{}
	adm1Set := map[string]bool{}
	for gid2, tot := range unitTotals {
		iso := unitISO[gid2]
		if iso == "USA" || iso == "CAN" || tot >= minAdmin2UnitRecords {
			qualify[gid2] = true
			adm1Set[unitAdm1[gid2]] = true
		}
	}
	adm1List := make([]string, 0, len(adm1Set))
	for id := range adm1Set {
		adm1List = append(adm1List, id)
	}
	sort.Strings(adm1List)
	log.Printf("birdview-regions: Pass 1 scanned %d rows -> %d qualifying admin-2 units across %d admin-1 units",
		rowsRead, len(qualify), len(adm1List))

	// Fetch/load GADM level-2 names for all qualifying admin-1 units.
	nameCache, err := fetchMissingAdmin2Names(ctx, adm1List, nameCachePath)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(countyDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}

	aviName := make(map[string]string, len(species))
	for _, sp := range species {
		aviName[strings.ToLower(sp)] = sp
	}
	parentCache := map[string]map[string]map[string]bool{} // iso -> gid1 -> species -> listed
	getParentListed := func(iso, gid1 string) map[string]bool {
		if m, ok := parentCache[iso]; ok {
			return m[gid1]
		}
		m, err := loadAdmin1ListedMap(admin1Dir, iso)
		if err != nil {
			parentCache[iso] = map[string]map[string]bool{}
			return nil
		}
		parentCache[iso] = m
		return m[gid1]
	}

	type idxEntry struct {
		gid2, gid1, name string
	}
	var allIndex []idxEntry
	var writtenFiles, writtenUnits, totalListed int

	// Pass 2: process each shard independently.
	for sh := 0; sh < admin2Shards; sh++ {
		sf, err := os.Open(filepath.Join(tmpDir, fmt.Sprintf("shard-%02d.tsv", sh)))
		if err != nil {
			return err
		}
		// gid1 -> gid2 -> ds -> month -> name -> count
		raw := map[string]map[string]map[string]map[int]map[string]int64{}
		// gid1 -> gid2 -> aviLower -> yearAgg
		yrs := map[string]map[string]map[string]*admin2YearAgg{}
		isoOf := map[string]string{}

		ssc := bufio.NewScanner(sf)
		ssc.Buffer(make([]byte, 1<<20), 4<<20)
		for ssc.Scan() {
			fs := strings.Split(ssc.Text(), "\t")
			if len(fs) < 10 {
				continue
			}
			iso, gid1, gid2, ds := fs[0], fs[1], fs[2], fs[3]
			if !qualify[gid2] {
				continue
			}
			m, err1 := strconv.Atoi(fs[4])
			n, err2 := strconv.ParseInt(fs[6], 10, 64)
			if err1 != nil || err2 != nil || m < 1 || m > 12 || n <= 0 {
				continue
			}
			yCount, _ := strconv.Atoi(fs[7])
			fy, _ := strconv.Atoi(fs[8])
			ly, _ := strconv.Atoi(fs[9])
			name := fs[5]

			isoOf[gid1] = iso
			if raw[gid1] == nil {
				raw[gid1] = map[string]map[string]map[int]map[string]int64{}
				yrs[gid1] = map[string]map[string]*admin2YearAgg{}
			}
			if raw[gid1][gid2] == nil {
				raw[gid1][gid2] = map[string]map[int]map[string]int64{}
				yrs[gid1][gid2] = map[string]*admin2YearAgg{}
			}
			byMonth := raw[gid1][gid2][ds]
			if byMonth == nil {
				byMonth = map[int]map[string]int64{}
				for mo := 0; mo <= 12; mo++ {
					byMonth[mo] = map[string]int64{}
				}
				raw[gid1][gid2][ds] = byMonth
			}
			byMonth[m][name] += n
			byMonth[0][name] += n

			// Track year stats per resolved species (both eBird and iNat feed
			// withheld/primary counts; track across all rows for the species).
			lc := resolveAdmin2Species(name, aviName)
			ya := yrs[gid1][gid2][lc]
			if ya == nil {
				ya = &admin2YearAgg{}
				yrs[gid1][gid2][lc] = ya
			}
			ya.merge(fy, ly, yCount)
		}
		sf.Close()
		if err := ssc.Err(); err != nil {
			return err
		}

		gid1s := make([]string, 0, len(raw))
		for g := range raw {
			gid1s = append(gid1s, g)
		}
		sort.Strings(gid1s)

		for _, gid1 := range gid1s {
			iso := isoOf[gid1]
			parentListed := getParentListed(iso, gid1)
			if len(parentListed) == 0 {
				continue
			}
			g2Names := nameCache[gid1]
			gid2s := make([]string, 0, len(raw[gid1]))
			for g2 := range raw[gid1] {
				gid2s = append(gid2s, g2)
			}
			sort.Strings(gid2s)

			regionsOf := map[string][]region.Reported{}
			names := map[string]string{}
			totals := map[string]int64{}
			monthly := map[string][12]int64{}

			for _, gid2 := range gid2s {
				nm := g2Names[gid2]
				if nm == "" {
					continue // skip unnamed GADM artifacts
				}
				m, err := measureWith(raw[gid1][gid2], gid2, aviName, taxonomy.WorldOccurrence, taxonomy.WorldSharedNames)
				if err != nil {
					return err
				}
				if m.total == 0 {
					continue
				}
				var unitListed int
				var unitReps []struct {
					sp  string
					rep region.Reported
				}
				for _, sp := range species {
					lc := strings.ToLower(sp)
					c := m.counts[lc]
					if c == 0 {
						continue
					}
					ya := yrs[gid1][gid2][lc]
					listed := m.present[lc] && parentListed[sp] && c >= minCountyRecords && ya != nil && ya.qualifies(minLastYear)
					rep := region.Reported{ID: gid2, Records: c, Below: !listed}
					if mo := m.monthly[lc]; mo != nil {
						rep.Months = *mo
					}
					if listed {
						rep.Withheld = m.withheld[lc]
						unitListed++
					}
					unitReps = append(unitReps, struct {
						sp  string
						rep region.Reported
					}{sp, rep})
				}
				if unitListed == 0 && iso != "USA" && iso != "CAN" {
					continue
				}
				names[gid2] = nm
				totals[gid2] = m.total
				monthly[gid2] = m.monthlyTotal
				for _, ur := range unitReps {
					regionsOf[ur.sp] = append(regionsOf[ur.sp], ur.rep)
				}
				totalListed += unitListed
				writtenUnits++
				allIndex = append(allIndex, idxEntry{gid2: gid2, gid1: gid1, name: nm})
			}
			if len(names) == 0 {
				continue
			}
			destDir := outDir
			if iso == "USA" || iso == "CAN" {
				destDir = countyDir
			}
			outPath := filepath.Join(destDir, gid1+".tsv.gz")
			rule := fmt.Sprintf(
				"# Admin-2 presence for %s (Rule C: >=%d records, 1 in 1M, >=2 distinct years, last_year>=%d,\n"+
					"# parent admin-1 listed; decisions.worldwideAdmin2Rollout). From GBIF download %s,\n"+
					"# whose DOI is recorded in data/gbif-downloads.tsv (tech.gbifDownloadsRecorded).\n",
				gid1, minCountyRecords, minLastYear, key)
			if err := writeWith(outPath, species, regionsOf, names, totals, monthly, rule, true); err != nil {
				return err
			}
			writtenFiles++
		}
		log.Printf("birdview-regions: shard %d/%d complete (%d files, %d units, %d listed pairs so far)",
			sh+1, admin2Shards, writtenFiles, writtenUnits, totalListed)
	}

	// Write the unified startup index data/world-admin2-index.tsv.
	sort.Slice(allIndex, func(i, j int) bool { return allIndex[i].gid2 < allIndex[j].gid2 })
	var ib strings.Builder
	ib.WriteString("# Worldwide admin-2 catalog index for instant startup registration (decisions.worldwideAdmin2Rollout).\n")
	ib.WriteString("# id\tparent\tname\n")
	for _, e := range allIndex {
		ib.WriteString(e.gid2)
		ib.WriteByte('\t')
		ib.WriteString(e.gid1)
		ib.WriteByte('\t')
		ib.WriteString(e.name)
		ib.WriteByte('\n')
	}
	if err := os.WriteFile(indexPath, []byte(ib.String()), 0o644); err != nil {
		return err
	}
	log.Printf("birdview-regions: wrote %d admin-2 files (%d units, %d listed pairs) and index %s",
		writtenFiles, writtenUnits, totalListed, indexPath)
	return nil
}
