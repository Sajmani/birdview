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

package region_test

import (
	"os"
	"path/filepath"
	"testing"

	"birdview/internal/region"
)

// TestWorldCatalogInvariants checks data/world-regions.tsv and region.LoadWorld:
// >= 250 GADM level-0 countries/territories (excluding XCA Caspian Sea, fixing
// the 4 32-char DBF truncations), >= 3,000 GADM level-1 subdivisions, clean
// geographic zone partition over all countries, unique slugs, and preservation
// of all North American GADM codes, postal codes, and retired URL redirects.
//
// Verifies: dataset.worldRegionCatalogAndBoundaries
func TestWorldCatalogInvariants(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "data", "world-regions.tsv"))
	if err != nil {
		t.Fatalf("opening data/world-regions.tsv: %v", err)
	}
	defer f.Close()

	cat, err := region.LoadWorld(f)
	if err != nil {
		t.Fatalf("region.LoadWorld: %v", err)
	}
	if !cat.IsWorld() {
		t.Fatal("LoadWorld catalog reports IsWorld() == false")
	}

	countries := cat.LandIDs()
	if len(countries) < 250 {
		t.Fatalf("world catalog has %d countries/territories, want >= 250", len(countries))
	}
	if _, ok := cat.Get("XCA"); ok {
		t.Error("XCA (Caspian Sea) should be excluded from land countries")
	}

	// Verify DBF truncation fixes.
	fixed := map[string]string{
		"HMD": "Heard Island and McDonald Islands",
		"SGS": "South Georgia and the South Sandwich Islands",
		"SHN": "Saint Helena, Ascension and Tristan da Cunha",
		"UMI": "United States Minor Outlying Islands",
	}
	for id, want := range fixed {
		rg, ok := cat.Get(id)
		if !ok {
			t.Errorf("missing fixed country %s", id)
			continue
		}
		if rg.Name != want {
			t.Errorf("%s Name = %q, want %q", id, rg.Name, want)
		}
	}

	// Verify strict zone partition over top-level countries.
	inZones := map[string]int{}
	for _, z := range cat.Zones() {
		for _, rg := range cat.InZone(z) {
			inZones[rg.ID]++
		}
	}
	if len(inZones) != cat.Len() {
		t.Errorf("zone partition covers %d regions, catalog.Len() = %d", len(inZones), cat.Len())
	}
	for id, n := range inZones {
		if n != 1 {
			t.Errorf("region %s appears in %d zones, want 1", id, n)
		}
	}

	// Count admin-1 subdivisions and check label formatting + parent resolution.
	admin1Count := 0
	for _, cid := range countries {
		children := cat.ChildrenOf(cid)
		admin1Count += len(children)
		for _, ch := range children {
			if ch.Kind != region.Admin1 || ch.Parent != cid {
				t.Errorf("child %s under %s has Kind=%q Parent=%q", ch.ID, cid, ch.Kind, ch.Parent)
			}
			if parent, ok := region.Admin1Parent(ch.ID); !ok || parent != cid {
				t.Errorf("Admin1Parent(%q) = (%q, %v), want (%q, true)", ch.ID, parent, ok, cid)
			}
			if got, ok := cat.BySlug(ch.Slug()); !ok || got.ID != ch.ID {
				t.Errorf("BySlug(%q) = (%v, %v), want %s", ch.Slug(), got, ok, ch.ID)
			}
		}
	}
	if admin1Count < 3000 {
		t.Fatalf("world catalog has %d admin-1 subdivisions, want >= 3000", admin1Count)
	}

	// All NA land GADM codes, postal abbreviations, and retired slugs must preserve.
	na := region.NorthAmerica()
	for _, id := range na.LandIDs() {
		want, _ := na.Get(id)
		got, ok := cat.Get(id)
		if !ok {
			t.Errorf("world catalog missing NA region %s (%s)", id, want.Name)
			continue
		}
		if got.Kind != region.Admin1 {
			t.Errorf("NA region %s in world catalog has Kind=%q, want %q", id, got.Kind, region.Admin1)
		}
		if want.Code != "" && got.Code != want.Code {
			t.Errorf("NA region %s Code = %q, want %q", id, got.Code, want.Code)
		}
		if bySlug, ok := cat.BySlug(want.Slug()); !ok || bySlug.ID != id {
			t.Errorf("NA slug %q -> (%v, %v), want %s", want.Slug(), bySlug, ok, id)
		}
	}
	for _, old := range []string{"NY", "CA", "ON", "QC", "HI", "JohnstonAtoll", "MidwayAtoll", "NavassaIsland", "PalmyraAtoll", "WakeIsland"} {
		want, ok := na.Retired(old)
		if !ok {
			t.Fatalf("NA catalog missing retired %q", old)
		}
		got, ok := cat.Retired(old)
		if !ok || got.ID != want.ID {
			t.Errorf("world catalog Retired(%q) = (%v, %v), want %s", old, got, ok, want.ID)
		}
	}

	// Three-level Country -> Admin1 -> County hierarchy (decisions.worldwideAdmin2OnDemand).
	if err := cat.AddSubdivision("USA.33.24_1", "Kings", "USA.33_1", region.County); err != nil {
		t.Fatalf("AddSubdivision(Kings, NY) under -world: %v", err)
	}
	kings, ok := cat.Get("USA.33.24_1")
	if !ok || kings.Kind != region.County || kings.Parent != "USA.33_1" {
		t.Fatalf("Kings = %+v (%v), want County under USA.33_1", kings, ok)
	}
	if lbl := cat.Label(kings); lbl != "Kings, NY" {
		t.Errorf("Label(Kings) = %q, want %q", lbl, "Kings, NY")
	}
	anc := cat.Ancestors("USA.33.24_1")
	if len(anc) != 2 || anc[0] != "USA.33_1" || anc[1] != "USA" {
		t.Errorf("Ancestors(USA.33.24_1) = %v, want [USA.33_1 USA]", anc)
	}
	if !cat.IsDescendant("USA.33.24_1", "USA") || !cat.IsDescendant("USA.33.24_1", "USA.33_1") || cat.IsDescendant("USA.33.24_1", "CAN") {
		t.Errorf("IsDescendant checks failed for USA.33.24_1")
	}
}
