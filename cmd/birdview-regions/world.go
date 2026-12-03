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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"birdview/internal/gbif"
	"birdview/internal/region"
	"birdview/internal/shapefile"
	"birdview/internal/taxonomy"
)

// Natural Earth 1:10m Admin 0 Countries source used to assign continental zones
// cleanly when building data/world-regions.tsv (decisions.worldwideRegionsAndBoundaries).
const (
	neAdmin0URL    = "https://naciscdn.org/naturalearth/10m/cultural/ne_10m_admin_0_countries.zip"
	neAdmin0SHA256 = "ce1ac7036499a0edd641fbc093cd209a98f96a49d2eca8480aaacad35138a7f6"
	neAdmin0Stem   = "ne_10m_admin_0_countries"
	worldUserAgent = "birdview-regions/1.0 (contact: birdview@ajmani.net)" // tech.identifiedClient
)

// worldZones orders global browse groups geographically from the Americas east
// around the globe.
var worldZones = []string{
	"North America",
	"Central America & Caribbean",
	"South America",
	"Europe",
	"Africa",
	"Middle East & Central Asia",
	"South Asia",
	"East & Southeast Asia",
	"Oceania",
	"Antarctica & Southern Ocean",
}

// worldNameFixes repairs the four 32-character DBF truncations in GBIF's GADM
// level-0 directory verbatim names (decisions.worldwideRegionsAndBoundaries).
var worldNameFixes = map[string]string{
	"HMD": "Heard Island and McDonald Islands",
	"SGS": "South Georgia and the South Sandwich Islands",
	"SHN": "Saint Helena, Ascension and Tristan da Cunha",
	"UMI": "United States Minor Outlying Islands",
}

// worldZoneOverrides assigns GADM level-0 entries whose polygons come from
// Natural Earth admin-1 or span "Seven seas (open ocean)" to their geographic zone.
var worldZoneOverrides = map[string]string{
	"ATF": "Antarctica & Southern Ocean",
	"BES": "Central America & Caribbean",
	"BVT": "Antarctica & Southern Ocean",
	"CCK": "Oceania",
	"CXR": "Oceania",
	"GLP": "Central America & Caribbean",
	"GUF": "South America",
	"HKG": "East & Southeast Asia",
	"HMD": "Antarctica & Southern Ocean",
	"IOT": "South Asia",
	"MAC": "East & Southeast Asia",
	"MDV": "South Asia",
	"MEX": "Central America & Caribbean",
	"MTQ": "Central America & Caribbean",
	"MUS": "Africa",
	"MYT": "Africa",
	"REU": "Africa",
	"SGS": "Antarctica & Southern Ocean",
	"SHN": "Africa",
	"SJM": "Europe",
	"SYC": "Africa",
	"TKL": "Oceania",
	"UMI": "Oceania",
	"XAD": "Middle East & Central Asia",
	"XCL": "Central America & Caribbean",
	"XKO": "Europe",
	"XPI": "East & Southeast Asia",
	"XSP": "East & Southeast Asia",
	"Z01": "South Asia",
	"Z02": "South Asia",
	"Z03": "South Asia",
	"Z04": "South Asia",
	"Z05": "South Asia",
	"Z06": "South Asia",
	"Z07": "South Asia",
	"Z08": "South Asia",
	"Z09": "South Asia",
	"ZNC": "Middle East & Central Asia",
}

func loadAdmin0Zip(path string) ([]byte, error) {
	var b []byte
	var err error
	if path != "" {
		b, err = os.ReadFile(path)
	} else {
		req, rerr := http.NewRequest(http.MethodGet, neAdmin0URL, nil)
		if rerr != nil {
			return nil, rerr
		}
		req.Header.Set("User-Agent", worldUserAgent)
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			return nil, derr
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("GET %s: %s", neAdmin0URL, resp.Status)
		}
		b, err = io.ReadAll(resp.Body)
	}
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != neAdmin0SHA256 {
		return nil, fmt.Errorf("ne_10m_admin_0_countries.zip SHA-256 = %s, want %s", got, neAdmin0SHA256)
	}
	return b, nil
}

func readNEZones(zipBytes []byte) (map[string]string, error) {
	r, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return nil, err
	}
	var dbfBytes []byte
	for _, f := range r.File {
		if f.Name == neAdmin0Stem+".dbf" {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			dbfBytes, err = io.ReadAll(rc)
			rc.Close()
			if err != nil {
				return nil, err
			}
			break
		}
	}
	if dbfBytes == nil {
		return nil, fmt.Errorf("ne_10m_admin_0_countries.zip has no %s.dbf", neAdmin0Stem)
	}
	recs, err := shapefile.Records(dbfBytes)
	if err != nil {
		return nil, err
	}
	zones := map[string]string{}
	assign := func(rec map[string]string) (string, bool) {
		cont, sub := rec["CONTINENT"], rec["SUBREGION"]
		switch {
		case sub == "Northern America":
			return "North America", true
		case sub == "Central America" || sub == "Caribbean":
			return "Central America & Caribbean", true
		case cont == "South America":
			return "South America", true
		case cont == "Europe":
			return "Europe", true
		case cont == "Africa":
			return "Africa", true
		case sub == "Western Asia" || sub == "Central Asia":
			return "Middle East & Central Asia", true
		case sub == "Southern Asia":
			return "South Asia", true
		case sub == "Eastern Asia" || sub == "South-Eastern Asia":
			return "East & Southeast Asia", true
		case cont == "Oceania":
			return "Oceania", true
		case cont == "Antarctica":
			return "Antarctica & Southern Ocean", true
		default:
			return "", false
		}
	}
	for _, rec := range recs {
		z, ok := assign(rec)
		if !ok {
			continue
		}
		if a := rec["ADM0_A3"]; a != "" && a != "-99" {
			zones[a] = z
		}
		if iso := rec["ISO_A3_EH"]; iso != "" && iso != "-99" {
			if _, exists := zones[iso]; !exists {
				zones[iso] = z
			}
		}
	}
	return zones, nil
}

func generateWorldCatalog(ctx context.Context, neAdmin0Path, outPath string) error {
	admin0Zip, err := loadAdmin0Zip(neAdmin0Path)
	if err != nil {
		return err
	}
	neZones, err := readNEZones(admin0Zip)
	if err != nil {
		return err
	}

	c := gbif.NewClient()
	c.UserAgent = worldUserAgent
	c.Concurrency = 4
	c.Interval = 100 * time.Millisecond

	browse, err := c.BrowseGADM(ctx)
	if err != nil {
		return err
	}
	var countries []gbif.GADMUnit
	for _, u := range browse {
		if u.ID == "XCA" {
			continue // Caspian Sea is not a land country.
		}
		countries = append(countries, u)
	}
	sort.Slice(countries, func(i, j int) bool { return countries[i].ID < countries[j].ID })

	// Preserve USPS / Canada Post abbreviations on North American level-1 units.
	na := region.NorthAmerica()
	naCodes := map[string]string{}
	for _, id := range na.LandIDs() {
		if rg, ok := na.Get(id); ok && rg.Code != "" {
			naCodes[id] = rg.Code
		}
	}

	// Fetch GADM level-1 subdivisions politely in parallel.
	subs := make([][]gbif.GADMUnit, len(countries))
	errs := make([]error, len(countries))
	var wg sync.WaitGroup
	sem := make(chan struct{}, c.Concurrency)
	for i, co := range countries {
		wg.Add(1)
		go func(idx int, gid string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			s, err := c.GADMSubdivisions(ctx, gid)
			if err != nil {
				errs[idx] = err
				return
			}
			sort.Slice(s, func(a, b int) bool { return s[a].ID < s[b].ID })
			subs[idx] = s
		}(i, co.ID)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("%s: %w", countries[i].ID, err)
		}
	}

	cleanField := func(s string) string {
		s = strings.ReplaceAll(s, "\t", " ")
		s = strings.ReplaceAll(s, "\n", " ")
		return strings.TrimSpace(s)
	}
	joinVariants := func(name string, vs []string) string {
		seen := map[string]bool{strings.ToLower(name): true}
		var out []string
		for _, v := range vs {
			v = strings.ReplaceAll(cleanField(v), "|", "/")
			if v == "" || seen[strings.ToLower(v)] {
				continue
			}
			seen[strings.ToLower(v)] = true
			out = append(out, v)
		}
		return strings.Join(out, "|")
	}

	var b strings.Builder
	b.WriteString("# BirdView worldwide region catalog (GADM 4.1 via GBIF).\n")
	b.WriteString("# Generated by: cmd/birdview-regions -world-catalog (decisions.worldwideRegionsAndBoundaries).\n")
	b.WriteString("# Z\tzone\n")
	b.WriteString("# C\tid\tcode\tname\tzone\tvariants\n")
	b.WriteString("# S\tparent\tid\tcode\tname\tvariants\n")
	for _, z := range worldZones {
		fmt.Fprintf(&b, "Z\t%s\n", z)
	}
	totalSubs := 0
	for i, co := range countries {
		name := cleanField(co.Name)
		if fix, ok := worldNameFixes[co.ID]; ok {
			name = fix
		}
		zone := worldZoneOverrides[co.ID]
		if zone == "" {
			zone = neZones[co.ID]
		}
		if zone == "" {
			return fmt.Errorf("country %s (%s) has no geographic zone assignment", co.ID, name)
		}
		fmt.Fprintf(&b, "C\t%s\t\t%s\t%s\t%s\n", co.ID, name, zone, joinVariants(name, co.VariantName))
		for _, sub := range subs[i] {
			subName := cleanField(sub.Name)
			fmt.Fprintf(&b, "S\t%s\t%s\t%s\t%s\t%s\n", co.ID, sub.ID, naCodes[sub.ID], subName, joinVariants(subName, sub.VariantName))
			totalSubs++
		}
	}
	content := b.String()
	if _, err := region.LoadWorld(strings.NewReader(content)); err != nil {
		return fmt.Errorf("generated catalog failed validation: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return err
	}
	log.Printf("birdview-regions: wrote %s (%d countries/territories, %d admin-1 subdivisions across %d zones)",
		outPath, len(countries), totalSubs, len(worldZones))
	return nil
}

// worldDownloadStats summarizes the outputs written by processWorldDownload.
type worldDownloadStats struct {
	Countries        int
	Admin1           int
	RowsRead         int64
	OrphanRecords    int64
	TotalRecords     int64
	UnknownCountries int64
	UnknownAdmin1    int64
}

// processWorldDownload reads a recorded world-regions.sql GBIF download zip,
// aggregates country (level0gid) and admin-1 (level1gid) records without
// allocating a giant intermediate slice, evaluates regional presence, and writes
// reproducible gzipped tables to countryOut and admin1Dir/<country>.tsv.gz.
func processWorldDownload(zipPath string, cat *region.Catalog, species []string, countryOut, admin1Dir string) (worldDownloadStats, error) {
	var stats worldDownloadStats
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return stats, err
	}
	defer zr.Close()
	if len(zr.File) != 1 {
		return stats, fmt.Errorf("%s holds %d files, want the one table", zipPath, len(zr.File))
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		return stats, err
	}
	defer rc.Close()

	// datasetKey -> month (0..12) -> name -> count, scoped per region ID.
	countryRaw := map[string]map[string]map[int]map[string]int64{}
	admin1Raw := map[string]map[string]map[string]map[int]map[string]int64{}
	addRaw := func(dst map[string]map[int]map[string]int64, dsKey string, mo int, name string, n int64) {
		byMo := dst[dsKey]
		if byMo == nil {
			byMo = make(map[int]map[string]int64, 13)
			for m := 0; m <= 12; m++ {
				byMo[m] = map[string]int64{}
			}
			dst[dsKey] = byMo
		}
		byMo[mo][name] += n
		byMo[0][name] += n
	}

	pool := map[string]string{}
	intern := func(s string) string {
		if s == "" {
			return ""
		}
		if v, ok := pool[s]; ok {
			return v
		}
		c := strings.Clone(s)
		pool[c] = c
		return c
	}
	sc := bufio.NewScanner(rc)
	sc.Buffer(make([]byte, 1<<20), 8<<20)
	col := map[string]int{}
	for line := 0; sc.Scan(); line++ {
		f := strings.Split(sc.Text(), "\t")
		if line == 0 {
			for i, name := range f {
				col[name] = i
			}
			for _, want := range []string{"datasetkey", "level0gid", "level1gid", "month", "v_scientificname", "n"} {
				if _, ok := col[want]; !ok {
					return stats, fmt.Errorf("%s has no %s column; not a world-regions.sql download", zipPath, want)
				}
			}
			continue
		}
		stats.RowsRead++
		m, err1 := strconv.Atoi(f[col["month"]])
		n, err2 := strconv.ParseInt(f[col["n"]], 10, 64)
		if err1 != nil || err2 != nil || m < 1 || m > 12 {
			return stats, fmt.Errorf("line %d: month %q, count %q", line+1, f[col["month"]], f[col["n"]])
		}
		dsKey := intern(f[col["datasetkey"]])
		gid0 := intern(f[col["level0gid"]])
		gid1 := f[col["level1gid"]]
		if gid1 == `\N` {
			gid1 = ""
		} else {
			gid1 = intern(gid1)
		}
		sci := intern(f[col["v_scientificname"]])

		cReg, ok := cat.Get(gid0)
		if !ok || cReg.Kind != region.Land {
			stats.UnknownCountries++
			continue
		}
		if countryRaw[gid0] == nil {
			countryRaw[gid0] = map[string]map[int]map[string]int64{}
		}
		addRaw(countryRaw[gid0], dsKey, m, sci, n)

		if gid1 != "" {
			if p, isSub := region.Admin1Parent(gid1); isSub && p == gid0 {
				if subReg, ok := cat.Get(gid1); ok && subReg.Kind == region.Admin1 {
					if admin1Raw[gid0] == nil {
						admin1Raw[gid0] = map[string]map[string]map[int]map[string]int64{}
					}
					if admin1Raw[gid0][gid1] == nil {
						admin1Raw[gid0][gid1] = map[string]map[int]map[string]int64{}
					}
					addRaw(admin1Raw[gid0][gid1], dsKey, m, sci, n)
				} else {
					stats.UnknownAdmin1++
				}
			} else {
				stats.UnknownAdmin1++
			}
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

	downloadName := strings.TrimSuffix(filepath.Base(zipPath), ".zip")
	countryIDs := make([]string, 0, len(countryRaw))
	for gid := range countryRaw {
		countryIDs = append(countryIDs, gid)
	}
	sort.Strings(countryIDs)

	countryRegionsOf := map[string][]region.Reported{}
	countryNames := make(map[string]string, len(countryIDs))
	countryTotals := make(map[string]int64, len(countryIDs))
	countryMonthly := make(map[string][12]int64, len(countryIDs))
	countryListed := make(map[string]map[string]bool, len(countryIDs))
	orphan := map[string]int64{}

	for _, gid := range countryIDs {
		rg, _ := cat.Get(gid)
		m, err := measureWith(countryRaw[gid], gid, aviName, taxonomy.WorldOccurrence, taxonomy.WorldSharedNames)
		if err != nil {
			return stats, err
		}
		countryNames[gid] = rg.Name
		countryTotals[gid] = m.total
		countryMonthly[gid] = m.monthlyTotal
		stats.TotalRecords += m.total
		stats.Countries++
		listed := map[string]bool{}
		for _, sp := range species {
			lc := strings.ToLower(sp)
			if m.counts[lc] == 0 {
				continue
			}
			if m.present[lc] {
				listed[sp] = true
			}
			rep := region.Reported{ID: gid, Records: m.counts[lc], Below: !m.present[lc], Withheld: m.withheld[lc]}
			if mo := m.monthly[lc]; mo != nil {
				rep.Months = *mo
			}
			countryRegionsOf[sp] = append(countryRegionsOf[sp], rep)
		}
		countryListed[gid] = listed
		for n, c := range m.counts {
			if !drawnName[n] {
				orphan[n] += c
				stats.OrphanRecords += c
			}
		}
	}

	countryRule := fmt.Sprintf(
		"# Worldwide country/territory presence (GADM level0, decisions.worldwideRegionsAndBoundaries).\n"+
			"# From GBIF download %s, whose DOI is recorded in data/gbif-downloads.tsv (tech.gbifDownloadsRecorded).\n",
		downloadName)
	if err := write(countryOut, species, countryRegionsOf, countryNames, countryTotals, countryMonthly, countryRule); err != nil {
		return stats, err
	}

	if err := os.MkdirAll(admin1Dir, 0o755); err != nil {
		return stats, err
	}
	for _, gid0 := range countryIDs {
		subs := admin1Raw[gid0]
		if len(subs) == 0 {
			continue
		}
		subIDs := make([]string, 0, len(subs))
		for gid1 := range subs {
			subIDs = append(subIDs, gid1)
		}
		sort.Strings(subIDs)

		parentListed := countryListed[gid0]
		subRegionsOf := map[string][]region.Reported{}
		subNames := make(map[string]string, len(subIDs))
		subTotals := make(map[string]int64, len(subIDs))
		subMonthly := make(map[string][12]int64, len(subIDs))
		for _, gid1 := range subIDs {
			rg, _ := cat.Get(gid1)
			m, err := measureWith(subs[gid1], gid1, aviName, taxonomy.WorldOccurrence, taxonomy.WorldSharedNames)
			if err != nil {
				return stats, err
			}
			subNames[gid1] = rg.Name
			subTotals[gid1] = m.total
			subMonthly[gid1] = m.monthlyTotal
			stats.Admin1++
			for _, sp := range species {
				lc := strings.ToLower(sp)
				if m.counts[lc] == 0 {
					continue
				}
				listed := m.present[lc] && parentListed[sp] && m.counts[lc] >= minCountyRecords
				rep := region.Reported{ID: gid1, Records: m.counts[lc], Below: !listed}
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
			"# Worldwide admin-1 presence for %s (GADM level1, decisions.worldwideRegionsAndBoundaries).\n"+
				"# Parent-country gated against %s with at least %d records; from GBIF download %s.\n",
			gid0, countryNames[gid0], minCountyRecords, downloadName)
		out := filepath.Join(admin1Dir, gid0+".tsv.gz")
		if err := writeWith(out, species, subRegionsOf, subNames, subTotals, subMonthly, subRule, true); err != nil {
			return stats, err
		}
	}

	log.Printf("birdview-regions: world download processed: %d countries, %d admin-1 units, %d rows, %d/%d orphan records (%.4f%%)",
		stats.Countries, stats.Admin1, stats.RowsRead, stats.OrphanRecords, stats.TotalRecords,
		100*float64(stats.OrphanRecords)/float64(max(int64(1), stats.TotalRecords)))
	if len(orphan) > 0 {
		type kv struct {
			k string
			v int64
		}
		var top []kv
		for k, v := range orphan {
			top = append(top, kv{k, v})
		}
		sort.Slice(top, func(i, j int) bool {
			if top[i].v != top[j].v {
				return top[i].v > top[j].v
			}
			return top[i].k < top[j].k
		})
		for i := 0; i < min(15, len(top)); i++ {
			log.Printf("  orphan %-40s %d", top[i].k, top[i].v)
		}
	}
	return stats, nil
}
