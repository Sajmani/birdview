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
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"birdview/internal/gbif"
	"birdview/internal/region"
)

// TestWorldDownloadBuildsCountryAndAdmin1Tables verifies that processing a
// world-regions.sql download zip produces deterministic gzipped country and
// parent-gated per-country admin-1 presence tables, preserving withheld
// iNaturalist counts and below-bar totals.
//
// Verifies: dataset.worldRegionCatalogAndBoundaries
func TestWorldDownloadBuildsCountryAndAdmin1Tables(t *testing.T) {
	catText := "# world catalog test\n" +
		"Z\tNorth America\n" +
		"Z\tSouth America\n" +
		"C\tUSA\t\tUnited States\tNorth America\n" +
		"C\tBRA\t\tBrazil\tSouth America\n" +
		"S\tUSA\tUSA.33_1\tNY\tNew York\t\n" +
		"S\tUSA\tUSA.5_1\tCA\tCalifornia\t\n" +
		"S\tBRA\tBRA.25_1\t\tSão Paulo\t\n"
	cat, err := region.LoadWorld(strings.NewReader(catText))
	if err != nil {
		t.Fatalf("LoadWorld: %v", err)
	}

	eb := gbif.EBirdDatasetKey
	inat := iNatDatasetKey
	var tsv bytes.Buffer
	tsv.WriteString("datasetkey\tlevel0gid\tlevel1gid\tmonth\tv_scientificname\tspecieskey\tn\n")
	// Dense US + NY + CA, plus withheld iNaturalist species in USA.33_1, plus sparse Brazil + Sao Paulo.
	rows := []string{
		eb + "\tUSA\tUSA.33_1\t5\tTurdus migratorius\t1\t500000",
		eb + "\tUSA\tUSA.5_1\t5\tTurdus migratorius\t1\t500000",
		eb + "\tUSA\tUSA.33_1\t5\tSpinus pinus\t2\t4", // >= 1 ppm and listed in USA, but < 5 records so Below in admin-1
		eb + "\tUSA\tUSA.33_1\t5\tNumenius phaeopus\t6\t20",
		eb + "\tUSA\tUSA.33_1\t5\tNumenius hudsonicus\t9\t30",
		eb + "\tUSA\tUSA.33_1\t5\tCorvus cornix\t7\t20",
		// Unlisted in Brazil (below 1 ppm) vs listed in BRA.25_1? Verify parent-country gating keeps BRA.25_1 below-bar!
		eb + "\tBRA\tBRA.25_1\t7\tTurdus migratorius\t1\t10",
		eb + "\tBRA\tBRA.25_1\t7\tRamphastos toco\t3\t100",
		eb + "\tBRA\tBRA.25_1\t7\tRamphocelus bresilius\t8\t200",
		eb + "\tBRA\tBRA.25_1\t7\tPasser domesticus\t4\t20000000", // pushes Turdus migratorius (10 / 20M = 0.5 ppm) below 1 ppm in BRA
		// Sensitive species withheld in USA.33_1 in month 6 by eBird, reported in iNaturalist.
		inat + "\tUSA\tUSA.33_1\t6\tHimatione sanguinea\t5\t25",
		inat + "\tUSA\tUSA.33_1\t6\tPasser domesticus\t4\t1000",
	}
	tsv.WriteString(strings.Join(rows, "\n") + "\n")

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	f, _ := zw.Create("0009999-261201000000000.csv")
	f.Write(tsv.Bytes())
	zw.Close()

	dir := t.TempDir()
	zipPath := filepath.Join(dir, "0009999-261201000000000.zip")
	if err := os.WriteFile(zipPath, zipBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	countryOut := filepath.Join(dir, "world-country-presence.tsv.gz")
	admin1Dir := filepath.Join(dir, "world-admin1-presence")

	species := []string{
		"Turdus migratorius", "Spinus pinus", "Ramphastos toco", "Himatione sanguinea",
		"Numenius phaeopus", "Numenius hudsonicus", "Corvus corone", "Ramphocelus bresilia",
		"Anthus rubescens",
	}
	stats, err := processWorldDownload(zipPath, cat, species, countryOut, admin1Dir)
	if err != nil {
		t.Fatalf("processWorldDownload: %v", err)
	}
	if stats.Countries != 2 || stats.Admin1 != 3 {
		t.Errorf("stats = %+v, want 2 countries and 3 admin1", stats)
	}

	// Country presence must load cleanly via cat.LoadPresence.
	cg, err := os.Open(countryOut)
	if err != nil {
		t.Fatal(err)
	}
	defer cg.Close()
	cgr, err := gzip.NewReader(cg)
	if err != nil {
		t.Fatal(err)
	}
	defer cgr.Close()
	ctable, ctotals, _, err := cat.LoadPresence(cgr)
	if err != nil {
		t.Fatalf("cat.LoadPresence(country): %v", err)
	}
	if ctotals["USA"] == 0 || ctotals["BRA"] == 0 {
		t.Errorf("missing country totals: %v", ctotals)
	}
	// Turdus migratorius should be Below in BRA (0.5 ppm < 1 ppm).
	var braBelow bool
	for _, r := range ctable["Turdus migratorius"] {
		if r.ID == "BRA" {
			braBelow = r.Below
		}
	}
	if !braBelow {
		t.Errorf("expected Turdus migratorius in BRA to stay Below=true, got %+v", ctable["Turdus migratorius"])
	}

	// Deterministic gzip output: re-running must produce identical bytes.
	b1, _ := os.ReadFile(countryOut)
	countryOut2 := filepath.Join(dir, "world-country-presence2.tsv.gz")
	admin1Dir2 := filepath.Join(dir, "world-admin1-presence2")
	if _, err := processWorldDownload(zipPath, cat, species, countryOut2, admin1Dir2); err != nil {
		t.Fatal(err)
	}
	b2, _ := os.ReadFile(countryOut2)
	if !bytes.Equal(b1, b2) {
		t.Error("country gzip output is not deterministic")
	}

	// Per-country admin-1 presence files must exist for USA and BRA.
	usaBytes, err := os.ReadFile(filepath.Join(admin1Dir, "USA.tsv.gz"))
	if err != nil {
		t.Fatalf("reading USA.tsv.gz: %v", err)
	}
	ugr, _ := gzip.NewReader(bytes.NewReader(usaBytes))
	var usaRaw bytes.Buffer
	usaRaw.ReadFrom(ugr)
	ugr.Close()
	if strings.Contains(usaRaw.String(), "Anthus rubescens") {
		t.Error("USA.tsv.gz should omit species with no records in USA")
	}
	atable, atotals, _, err := cat.LoadPresence(strings.NewReader(usaRaw.String()))
	if err != nil {
		t.Fatalf("LoadPresence(USA admin1): %v", err)
	}
	if atotals["USA.33_1"] == 0 || atotals["USA.5_1"] == 0 {
		t.Errorf("missing USA admin1 totals: %v", atotals)
	}
	if len(atable["Turdus migratorius"]) != 2 {
		t.Errorf("Turdus migratorius USA admin1 entries = %v, want 2", atable["Turdus migratorius"])
	}
	if rs := atable["Spinus pinus"]; len(rs) != 1 || !rs[0].Below {
		t.Errorf("Spinus pinus in USA.33_1 (4 records < 5) = %+v, want Below=true", rs)
	}
	for want, recs := range map[string]int64{
		"Numenius phaeopus":   20,
		"Numenius hudsonicus": 30,
		"Corvus corone":       20,
	} {
		if rs := atable[want]; len(rs) != 1 || rs[0].Below || rs[0].Records != recs {
			t.Errorf("%s in USA admin1 = %+v, want listed with %d records", want, rs, recs)
		}
	}
	if rs := ctable["Ramphocelus bresilia"]; len(rs) != 1 || rs[0].Below || rs[0].Records != 200 {
		t.Errorf("Ramphocelus bresilia in BRA = %+v, want listed with 200 records", rs)
	}
}
