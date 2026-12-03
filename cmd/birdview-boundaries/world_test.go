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
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"birdview/internal/boundary"
	"birdview/internal/region"
)

// TestWorldBoundariesMeetSizeAndLookup verifies Stage-1 data/world-region-boundaries.json
// and Stage-2 data/world-admin1-boundaries/*.json.gz: both stay under the 200 KB gzipped
// transfer budget, every Stage-1 Land with Sub=true has a matching Stage-2 file, and Stage-1 ->
// Stage-2 two-step coordinate lookups resolve global cities, overseas territories, atolls, and
// country-only entries accurately.
//
// Verifies: dataset.worldRegionCatalogAndBoundaries
func TestWorldBoundariesMeetSizeAndLookup(t *testing.T) {
	const budget = 200 << 10

	catFile, err := os.Open(filepath.Join("..", "..", "data", "world-regions.tsv"))
	if err != nil {
		t.Fatalf("opening world-regions.tsv: %v", err)
	}
	defer catFile.Close()
	cat, err := region.LoadWorld(catFile)
	if err != nil {
		t.Fatalf("region.LoadWorld: %v", err)
	}

	rawStage1, err := os.ReadFile(filepath.Join("..", "..", "data", "world-region-boundaries.json"))
	if err != nil {
		t.Fatalf("reading data/world-region-boundaries.json: %v", err)
	}
	var gzBuf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gzBuf, gzip.BestCompression)
	zw.Write(rawStage1)
	zw.Close()
	if gzBuf.Len() > budget {
		t.Errorf("world-region-boundaries.json compressed size = %d bytes, want <= %d", gzBuf.Len(), budget)
	}

	stage1, err := boundary.Parse(rawStage1)
	if err != nil {
		t.Fatalf("parsing world-region-boundaries.json: %v", err)
	}
	if len(stage1.Land) < 230 {
		t.Errorf("Stage-1 world boundaries cover %d regions, want >= 230", len(stage1.Land))
	}

	admin1Dir := filepath.Join("..", "..", "data", "world-admin1-boundaries")
	stage2 := map[string]*boundary.File{}
	subLand := map[string]bool{}
	for _, l := range stage1.Land {
		if _, ok := cat.Get(l.ID); !ok {
			t.Errorf("Stage-1 land %s (%s) not in world catalog", l.ID, l.Region)
		}
		if !l.Sub {
			continue
		}
		subLand[l.ID] = true
		p := filepath.Join(admin1Dir, l.ID+".json.gz")
		gzBytes, err := os.ReadFile(p)
		if err != nil {
			t.Errorf("Stage-1 marks %s Sub=true, but reading %s failed: %v", l.ID, p, err)
			continue
		}
		if len(gzBytes) > budget {
			t.Errorf("%s Stage-2 boundaries = %d bytes gzipped, want <= %d", l.ID, len(gzBytes), budget)
		}
		gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
		if err != nil {
			t.Errorf("%s gunzip: %v", l.ID, err)
			continue
		}
		raw, err := io.ReadAll(gr)
		gr.Close()
		if err != nil {
			t.Errorf("%s gunzip read: %v", l.ID, err)
			continue
		}
		f, err := boundary.Parse(raw)
		if err != nil {
			t.Errorf("%s parse: %v", l.ID, err)
			continue
		}
		if len(f.Land) == 0 {
			t.Errorf("%s Stage-2 file has 0 regions", l.ID)
		}
		for _, sub := range f.Land {
			rg, ok := cat.Get(sub.ID)
			if !ok || rg.Kind != region.Admin1 || rg.Parent != l.ID {
				t.Errorf("%s Stage-2 contains invalid subdivision %s", l.ID, sub.ID)
			}
		}
		stage2[l.ID] = f
	}
	if len(subLand) < 100 {
		t.Errorf("only %d countries have Stage-2 files, want >= 100", len(subLand))
	}

	// Verify country-only Singapore (no Stage-2 file).
	if sgp, ok := stage2["SGP"]; ok || subLand["SGP"] {
		t.Errorf("expected SGP to have no Stage-2 file, got Sub=%v file=%v", subLand["SGP"], sgp != nil)
	}

	resolvePoint := func(lat, lon float64) (country string, sub string) {
		country = stage1.Lookup(lat, lon)
		if country == "" {
			return "", ""
		}
		if subLand[country] {
			if f := stage2[country]; f != nil {
				sub = f.Lookup(lat, lon)
			}
		}
		return country, sub
	}

	// Global coordinate test matrix across continents, territories, atolls, and country-only microstate.
	cases := []struct {
		place       string
		lat, lon    float64
		wantCountry string
		wantSubID   string // empty if checking country-only or by name
		wantSubName string // checked against catalog Name if non-empty
	}{
		{"Brooklyn NY", 40.6501, -73.9496, "USA", "USA.33_1", "New York"},
		{"London UK", 51.5074, -0.1278, "GBR", "GBR.1_1", "England"},
		{"São Paulo BRA", -23.5505, -46.6333, "BRA", "BRA.25_1", "São Paulo"},
		{"Sydney AUS", -33.8688, 151.2093, "AUS", "", "New South Wales"},
		{"Tokyo JPN", 35.6762, 139.6503, "JPN", "", "Tokyo"},
		{"Nairobi KEN", -1.2921, 36.8219, "KEN", "", "Nairobi"},
		{"San José CRI", 9.9281, -84.0907, "CRI", "", "San José"},
		{"Cayenne GUF", 4.9224, -52.3135, "GUF", "", ""},
		{"Saint-Denis REU", -20.8820, 55.4507, "REU", "", ""},
		{"Longyearbyen SJM", 78.2000, 15.6500, "SJM", "", ""},
		{"Kralendijk BES", 12.1500, -68.2667, "BES", "", ""},
		{"Midway Atoll UMI", 28.2100, -177.3760, "UMI", "UMI.6_1", "Midway"},
		{"Singapore SGP", 1.3521, 103.8198, "SGP", "", ""},
	}
	for _, tc := range cases {
		c, sub := resolvePoint(tc.lat, tc.lon)
		if c != tc.wantCountry {
			t.Errorf("%s (%.4f, %.4f): Stage-1 country = %q, want %q", tc.place, tc.lat, tc.lon, c, tc.wantCountry)
		}
		if tc.wantSubID != "" && sub != tc.wantSubID {
			t.Errorf("%s: Stage-2 sub = %q, want %q", tc.place, sub, tc.wantSubID)
		}
		if tc.wantSubName != "" {
			rg, ok := cat.Get(sub)
			if !ok || !strings.EqualFold(rg.Name, tc.wantSubName) {
				t.Errorf("%s: Stage-2 sub %q resolved to %v (%v), want name %q", tc.place, sub, rg.Name, ok, tc.wantSubName)
			}
		}
		if tc.wantCountry == "SGP" && sub != "" {
			t.Errorf("Singapore resolved Stage-2 sub %q, want empty", sub)
		}
	}
}
