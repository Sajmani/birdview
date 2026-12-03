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
	"context"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"birdview/internal/dataset"
)

// TestWorldPlaceSearchRedirectsAndHere verifies -world catalog integration in
// the server: extended Latin folding and GADM variant matching in Place search
// (in both Go and next-place.js in Chrome), parent/child replacement between
// countries and admin-1 subdivisions, retired NA URL redirects, admin-1 counts
// on species pages, and Chrome Here two-stage worldwide geolocation.
//
// Verifies: app.worldPlaceSearchAndHere
func TestWorldPlaceSearchRedirectsAndHere(t *testing.T) {
	ds := testDataset()
	// Place first species in USA and BRA, plus admin-1 units under both.
	ds.RegionTotals = map[string]int64{
		"USA": 1_000_000,
		"BRA": 500_000,
	}
	ds.RegionMonthlyTotals = map[string][12]int64{
		"USA": {4: 1_000_000},
		"BRA": {4: 500_000},
	}
	for i := range ds.Species {
		ds.Species[i].Regions = []string{"USA", "BRA"}
		ds.Species[i].RegionCounts = []int64{1000, 500}
		ds.Species[i].RegionMonths = [][12]int64{{4: 1000}, {4: 500}}
	}
	subs := &dataset.Counties{
		Counties: []dataset.County{
			{ID: "USA.33_1", Name: "New York", State: "USA", Total: 200000, Monthly: [12]int64{4: 200000}},
			{ID: "USA.5_1", Name: "California", State: "USA", Total: 300000, Monthly: [12]int64{4: 300000}},
			{ID: "BRA.25_1", Name: "São Paulo", State: "BRA", Total: 250000, Monthly: [12]int64{4: 250000}},
			{ID: "GBR.1_1", Name: "England", State: "GBR", Total: 400000, Monthly: [12]int64{4: 400000}},
		},
		Species: []string{ds.Species[0].ScientificName},
	}
	eNY, _ := dataset.NewCountyEntry(0, [12]int64{4: 600}, false, [12]bool{})
	eCA, _ := dataset.NewCountyEntry(0, [12]int64{4: 900}, false, [12]bool{})
	eSP, _ := dataset.NewCountyEntry(0, [12]int64{4: 750}, false, [12]bool{})
	eEN, _ := dataset.NewCountyEntry(0, [12]int64{4: 800}, false, [12]bool{})
	subs.Entries = [][]dataset.CountyEntry{{eNY}, {eCA}, {eSP}, {eEN}}
	if err := subs.Index(); err != nil {
		t.Fatal(err)
	}

	s, err := newWorldServer(ds, subs)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}

	// 1. Place search: country ranking, extended Latin folding, variantName, postal code.
	entries := s.placeEntries()
	if len(entries) < 3500 {
		t.Fatalf("world placeEntries = %d, want >= 3500 (countries + admin-1)", len(entries))
	}
	if hits := placeMatches(entries, "sao paulo"); len(hits) == 0 || hits[0].Slug != "BRA.25_1" {
		t.Errorf("sao paulo = %v, want BRA.25_1 first", hits[:min(3, len(hits))])
	}
	if hits := placeMatches(entries, "quebec"); len(hits) == 0 || hits[0].Slug != "CAN.11_1" {
		t.Errorf("quebec = %v, want CAN.11_1 first", hits[:min(3, len(hits))])
	}
	if hits := placeMatches(entries, "lodz"); len(hits) == 0 || !strings.Contains(strings.ToLower(hits[0].Label), "poland") {
		t.Errorf("lodz = %v, want Łódź, Poland first", hits[:min(3, len(hits))])
	}
	if hits := placeMatches(entries, "zurich"); len(hits) == 0 || !strings.Contains(strings.ToLower(hits[0].Label), "switzerland") {
		t.Errorf("zurich = %v, want Zürich, Switzerland first", hits[:min(3, len(hits))])
	}
	if hits := placeMatches(entries, "zurigo"); len(hits) == 0 || !strings.Contains(strings.ToLower(hits[0].Label), "switzerland") {
		t.Errorf("zurigo = %v, want Zürich, Switzerland via GADM variantName first", hits[:min(3, len(hits))])
	}
	if hits := placeMatches(entries, "alba"); len(hits) == 0 || !slices.ContainsFunc(hits, func(e placeEntry) bool { return e.Slug == "GBR.3_1" }) {
		t.Errorf("alba did not match Scotland (GBR.3_1) via GADM variantName; got %v", hits[:min(5, len(hits))])
	}
	if hits := placeMatches(entries, "ny"); len(hits) == 0 || !slices.ContainsFunc(hits, func(e placeEntry) bool { return e.Slug == "USA.33_1" }) {
		t.Errorf("ny did not match New York (USA.33_1) via US postal code; got %v", hits[:min(5, len(hits))])
	}

	// 2. Parent/child toggle replacement (USA <-> USA.33_1, and IHO Sea <-> EEZ/High Seas).
	q := url.Values{"region": {"USA"}}
	if got := string(placeToggle(s.regions, q, "USA.33_1")); !strings.Contains(got, "region=USA.33_1") || strings.Contains(got, "region=USA&") {
		t.Errorf("placeToggle(USA, USA.33_1) = %q, want USA replaced by USA.33_1", got)
	}
	q2 := url.Values{"region": {"USA.33_1", "BRA.25_1"}}
	if got := string(placeToggle(s.regions, q2, "USA")); !strings.Contains(got, "region=USA") || strings.Contains(got, "USA.33_1") || !strings.Contains(got, "region=BRA.25_1") {
		t.Errorf("placeToggle(USA.33_1+BRA.25_1, USA) = %q, want USA replacing USA.33_1 while keeping BRA.25_1", got)
	}
	qSea := url.Values{"region": {"MRGID:4288"}}
	if got := string(placeToggle(s.regions, qSea, "MRGID:25281")); !strings.Contains(got, "MRGID%3A25281") || strings.Contains(got, "4288") {
		t.Errorf("placeToggle(MRGID:4288, MRGID:25281) = %q, want Gulf of Mexico replaced by US part", got)
	}
	qSea2 := url.Values{"region": {"MRGID:25281"}}
	if got := string(placeToggle(s.regions, qSea2, "MRGID:4288")); !strings.Contains(got, "MRGID%3A4288") || strings.Contains(got, "25281") {
		t.Errorf("placeToggle(MRGID:25281, MRGID:4288) = %q, want US part replaced by Gulf of Mexico", got)
	}

	// 3. Retired NA URL redirects (land and sea) work under -world.
	for old, want := range map[string]string{
		"/?region=NY":             "/?region=USA.33_1",
		"/?region=MidwayAtoll":    "/?region=UMI.6_1",
		"/?region=GulfOfMexico":   "/?region=MRGID%3A4288",
		"/?region=NorthAtlantic":  "/?region=MRGID%3A1912",
		"/?region=NorthPacific":   "/?region=MRGID%3A1908",
		"/?region=CentralPacific": "/?region=MRGID%3A1908",
		"/?region=ArcticOcean":    "/?region=MRGID%3A1906",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, old, nil))
		if w.Code != http.StatusMovedPermanently {
			t.Errorf("GET %s = %d, want 301", old, w.Code)
		}
		if loc := w.Header().Get("Location"); loc != want {
			t.Errorf("GET %s Location = %q, want %q", old, loc, want)
		}
	}

	// 4. Country + admin-1 filtering and species page subdivision count.
	home := mustGet(t, s, "/?region=BRA.25_1&month=May")
	tiles := html.UnescapeString(tileArea(t, home))
	if !strings.Contains(tiles, ds.Species[0].Name(dataset.LocaleNA)) {
		t.Errorf("filtered /?region=BRA.25_1 missing %s", ds.Species[0].Name(dataset.LocaleNA))
	}
	if !strings.Contains(home, "Browse countries and territories") {
		t.Errorf("world home page missing \"Browse countries and territories\"")
	}
	detail := mustGet(t, s, "/species/"+ds.Species[0].ID)
	if !strings.Contains(detail, "United States 2/2") {
		t.Errorf("detail page missing \"United States 2/2\"")
	}

	// 5. Chrome verification of next-place.js parity and Here two-stage lookup.
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); world Place search & Here were not tested in a browser")
	}

	// 5a. Browser Place search parity (extended Latin, variantName, parent replacement).
	t.Run("PlaceSearchInBrowser", func(t *testing.T) {
		qs := []string{"sao paulo", "lodz", "zurich", "zurigo", "alba", "ny", "new york"}
		js, _ := json.Marshal(qs)
		ts := httptest.NewServer(instrument(s, nextPlaceProbe, nil))
		defer ts.Close()
		start := "/?month=May&region=USA"
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
			"--window-size=360,800",
			"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
			"--disable-component-update", "--disable-sync", "--disable-extensions",
			"--user-data-dir="+t.TempDir(), "--virtual-time-budget=5000",
			"--dump-dom", ts.URL+start+"#queries="+url.QueryEscape(string(js))).Output()
		if err != nil {
			t.Fatalf("chrome: %v", err)
		}
		m := dataAttr("data-probe").FindSubmatch(out)
		if m == nil {
			t.Fatal("no result from the world place probe; it did not run")
		}
		var res struct {
			Typed []struct {
				Q     string `json:"q"`
				Found string `json:"found"`
				Items []struct {
					Cls  string `json:"cls"`
					Text string `json:"text"`
					Href string `json:"href"`
				} `json:"items"`
			} `json:"typed"`
		}
		if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
			t.Fatalf("reading the place probe: %v", err)
		}
		foundRe := regexp.MustCompile(`<div class="placefinds"[^>]*>(?s:(.*?))</div>\s*<details class="browse">`)
		pRe := regexp.MustCompile(`<p class="found"><a class="findclose"[^>]*>&times;</a>([^<]*)</p>`)
		aRe := regexp.MustCompile(`<a class="(btn(?: on)?)" href="([^"]*)"[^>]*>([^<]*)</a>`)
		for _, r := range res.Typed {
			_, body := get(t, s, start+"&place="+url.QueryEscape(r.Q))
			fm := foundRe.FindStringSubmatch(body)
			if fm == nil {
				t.Fatalf("server page for place=%q has no .placefinds block", r.Q)
			}
			pm := pRe.FindStringSubmatch(fm[1])
			if pm == nil {
				t.Fatalf("server page for place=%q has no .found status line", r.Q)
			}
			if want := html.UnescapeString(pm[1]); r.Found != want {
				t.Errorf("typing %q: script status = %q, server = %q", r.Q, r.Found, want)
			}
			var wantItems, gotItems []string
			for _, am := range aRe.FindAllStringSubmatch(fm[1], -1) {
				wantItems = append(wantItems, am[1]+"|"+html.UnescapeString(am[3])+"|"+html.UnescapeString(am[2]))
			}
			for _, it := range r.Items {
				gotItems = append(gotItems, it.Cls+"|"+it.Text+"|"+it.Href)
			}
			if strings.Join(gotItems, "\n") != strings.Join(wantItems, "\n") {
				t.Errorf("typing %q: script items differ from server:\ngot:\n%s\nwant:\n%s",
					r.Q, strings.Join(gotItems, "\n"), strings.Join(wantItems, "\n"))
			}
		}
	})

	// 5b. Two-stage Here geolocation in Chrome across global coordinates.
	const start = "/?by=mass&month=May"
	for _, tc := range []struct {
		name           string
		frag           string
		wantLanding    string
		wantStage2File string
		leaks          []string
	}{
		{"Brooklyn NY", "#probe=1&click=40.6501,-73.9496", "/?by=mass&month=May&region=USA.33_1", s.countyBoundaryPrefix + "USA.json", []string{"40.65", "73.94"}},
		{"São Paulo BRA", "#probe=1&click=-23.5505,-46.6333", "/?by=mass&month=May&region=BRA.25_1", s.countyBoundaryPrefix + "BRA.json", []string{"23.55", "46.63"}},
		{"London UK", "#probe=1&click=51.5074,-0.1278", "/?by=mass&month=May&region=GBR.1_1", s.countyBoundaryPrefix + "GBR.json", []string{"51.50", "0.12"}},
		{"Cayenne GUF", "#probe=1&click=4.9224,-52.3135", "/?by=mass&month=May&region=GUF", "", []string{"4.92", "52.31"}},
		{"Singapore SGP", "#probe=1&click=1.3521,103.8198", "/?by=mass&month=May&region=SGP", "", []string{"1.35", "103.81"}},
	} {
		t.Run("Here/"+tc.name, func(t *testing.T) {
			t.Parallel()
			var mu sync.Mutex
			var requests []string
			ts := httptest.NewServer(instrument(s, hereProbe, func(uri string) {
				mu.Lock()
				requests = append(requests, uri)
				mu.Unlock()
			}))
			defer ts.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
				"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
				"--disable-component-update", "--disable-sync", "--disable-extensions",
				"--user-data-dir="+profileDir(t), "--virtual-time-budget=3000",
				"--dump-dom", ts.URL+start+tc.frag)
			if err := cmd.Start(); err != nil {
				t.Fatalf("chrome: %v", err)
			}
			deadline := time.Now().Add(20 * time.Second)
			for time.Now().Before(deadline) {
				mu.Lock()
				arrived := slices.Contains(requests, tc.wantLanding)
				mu.Unlock()
				if arrived {
					time.Sleep(400 * time.Millisecond)
					break
				}
				time.Sleep(100 * time.Millisecond)
			}
			cmd.Process.Kill()
			cmd.Wait()

			mu.Lock()
			defer mu.Unlock()
			for _, q := range requests {
				for _, leak := range tc.leaks {
					if strings.Contains(strings.ToLower(q), leak) {
						t.Errorf("request %q leaked coordinate %q", q, leak)
					}
				}
			}
			var pages, stage2 []string
			for _, q := range requests {
				switch {
				case strings.HasPrefix(q, "/static/"), q == s.boundaryURL:
				case strings.HasPrefix(q, "/boundaries/"):
					stage2 = append(stage2, q)
				default:
					pages = append(pages, q)
				}
			}
			if len(pages) < 2 || pages[1] != tc.wantLanding {
				t.Errorf("navigated to pages %v, want %s after %s", pages, tc.wantLanding, start)
			}
			if tc.wantStage2File == "" {
				if len(stage2) != 0 {
					t.Errorf("fetched stage-2 boundaries %v, want none", stage2)
				}
			} else if len(stage2) != 1 || stage2[0] != tc.wantStage2File {
				t.Errorf("fetched stage-2 boundaries %v, want [%s]", stage2, tc.wantStage2File)
			}
		})
	}
}
