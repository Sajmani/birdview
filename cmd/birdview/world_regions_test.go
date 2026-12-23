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
	"fmt"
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
	if !strings.Contains(home, `title="Browse countries, territories, and seas"`) || !strings.Contains(home, "World (1)") {
		t.Errorf("world home page missing World (1) chip with browse dropdown")
	}
	detail := mustGet(t, s, "/species/"+ds.Species[0].ID)
	if !strings.Contains(detail, `>United States <span class="regfrac">2/2</span></a>`) {
		t.Errorf("detail page missing United States 2/2 chip")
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
		foundRe := regexp.MustCompile(`<div class="placefinds"[^>]*>(?s:(.*?))</div>\s*(?:<details class="browse">|</div>)`)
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

	// 5b. Two- and three-stage Here geolocation in Chrome across global coordinates.
	const start = "/?by=mass&month=May"
	for _, tc := range []struct {
		name           string
		frag           string
		wantLanding    string
		wantStageFiles []string
		leaks          []string
	}{
		{"Brooklyn NY (3-stage county)", "#probe=1&click=40.6501,-73.9496", "/?by=mass&month=May&region=USA.33.24_1", []string{s.countyBoundaryPrefix + "USA.json", s.countyBoundaryPrefix + "USA.33_1.json"}, []string{"40.65", "73.94"}},
		{"São Paulo BRA (3-stage admin-2)", "#probe=1&click=-23.5505,-46.6333", "/?by=mass&month=May&region=BRA.25.565_2", []string{s.countyBoundaryPrefix + "BRA.json", s.countyBoundaryPrefix + "BRA.25_1.json"}, []string{"23.55", "46.63"}},
		{"London UK (Stage-3 fallback to England)", "#probe=1&click=51.5074,-0.1278", "/?by=mass&month=May&region=GBR.1_1", []string{s.countyBoundaryPrefix + "GBR.json", s.countyBoundaryPrefix + "GBR.1_1.json"}, []string{"51.50", "0.12"}},
		{"Cayenne GUF", "#probe=1&click=4.9224,-52.3135", "/?by=mass&month=May&region=GUF", nil, []string{"4.92", "52.31"}},
		{"Singapore SGP", "#probe=1&click=1.3521,103.8198", "/?by=mass&month=May&region=SGP", nil, []string{"1.35", "103.81"}},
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
				case strings.HasPrefix(q, "/static/"), q == s.boundaryURL, q == s.placeMapURL, q == "/places.json":
				case strings.HasPrefix(q, "/boundaries/"):
					stage2 = append(stage2, q)
				default:
					pages = append(pages, q)
				}
			}
			if len(pages) < 2 || pages[1] != tc.wantLanding {
				t.Errorf("navigated to pages %v, want %s after %s", pages, tc.wantLanding, start)
			}
			if !slices.Equal(stage2, tc.wantStageFiles) {
				t.Errorf("fetched stage-2/3 boundaries %v, want %v", stage2, tc.wantStageFiles)
			}
		})
	}
}

// TestWorldAdmin2OnDemandAndThreeLevelToggle asserts decisions.worldwideAdmin2OnDemand:
// US/Canada counties work under -world via on-demand bounded-LRU loading, support
// 3-level ancestor/descendant replacement in Place search, and serve Stage-3 boundaries.
func TestWorldAdmin2OnDemandAndThreeLevelToggle(t *testing.T) {
	ds := realDataset(t)
	s, err := newWorldServer(ds, nil)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}
	if s.counties == nil || s.counties.admin2 == nil {
		t.Fatal("world server did not attach on-demand admin2Store")
	}
	// 1. Place search finds Kings, NY under -world.
	entries := s.placeEntries()
	hits := placeMatches(entries, "kings ny")
	if len(hits) == 0 || hits[0].Slug != "USA.33.24_1" || hits[0].Label != "Kings, NY" {
		t.Fatalf("placeMatches('kings ny') = %v, want Kings, NY (USA.33.24_1) first", hits[:min(3, len(hits))])
	}
	// 2. Three-level ancestor/descendant replacement: USA <-> USA.33_1 <-> USA.33.24_1.
	if got := string(placeToggle(s.regions, url.Values{"region": {"USA"}}, "USA.33.24_1")); got != "/?region=USA.33.24_1" {
		t.Errorf("USA -> Kings, NY = %q, want /?region=USA.33.24_1", got)
	}
	if got := string(placeToggle(s.regions, url.Values{"region": {"USA.33_1"}}, "USA.33.24_1")); got != "/?region=USA.33.24_1" {
		t.Errorf("NY -> Kings, NY = %q, want /?region=USA.33.24_1", got)
	}
	if got := string(placeToggle(s.regions, url.Values{"region": {"USA.33.24_1", "BRA.25_1"}}, "USA")); got != "/?region=BRA.25_1&region=USA" {
		t.Errorf("Kings+SP -> USA = %q, want /?region=BRA.25_1&region=USA", got)
	}
	// 3. On-demand county request returns 200 with Kings, NY in both the page heading
	// and the Place control summary, and respects the bounded LRU cache.
	code, body := get(t, s, "/?region=USA.33.24_1")
	if code != http.StatusOK {
		t.Fatalf("GET /?region=USA.33.24_1 = %d, want 200", code)
	}
	if !strings.Contains(body, "Showing birds in Kings, NY") {
		t.Errorf("GET /?region=USA.33.24_1 heading missing 'Showing birds in Kings, NY'")
	}
	pbox := html.UnescapeString(box(t, body, "Place"))
	if !strings.Contains(pbox, `<summary><b>Place</b> Kings, NY</summary>`) {
		t.Errorf("GET /?region=USA.33.24_1 Place control label missing Kings, NY")
	}
	// Mixing an admin-2 county with admin-1 states includes all three in heading and Place label.
	_, mixed := get(t, s, "/?region=USA.33.24_1&region=USA.2_1&region=USA.3_1")
	wantMixed := "Alaska, United States; Arizona, United States; or Kings, NY"
	if !strings.Contains(mixed, "Showing birds in "+wantMixed) {
		t.Errorf("mixed admin-1 + admin-2 heading missing %q", wantMixed)
	}
	if !strings.Contains(html.UnescapeString(box(t, mixed, "Place")), `<summary><b>Place</b> `+wantMixed+`</summary>`) {
		t.Errorf("mixed admin-1 + admin-2 Place label missing %q", wantMixed)
	}
	// Trigger > admin2CacheMax distinct states to verify LRU eviction bounds cache size.
	for _, cid := range []string{
		"USA.1.1_1", "USA.2.1_1", "USA.3.1_1", "USA.4.1_1", "USA.5.1_1",
		"USA.6.1_1", "USA.7.1_1", "USA.8.1_1", "USA.10.1_1", "USA.11.1_1",
	} {
		s.counties.county(cid)
	}
	s.counties.admin2.mu.Lock()
	cached := s.counties.admin2.order.Len()
	s.counties.admin2.mu.Unlock()
	if cached > admin2CacheMax {
		t.Errorf("admin2 LRU cache holds %d states, exceeds cap %d", cached, admin2CacheMax)
	}
	// 4. Stage-3 county boundary endpoint serves USA.33_1.json under -world.
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, s.countyBoundaryPrefix+"USA.33_1.json", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "USA.33.24_1") {
		t.Errorf("GET %sUSA.33_1.json = %d, want 200 containing USA.33.24_1", s.countyBoundaryPrefix, w.Code)
	}
}

// TestPlaceChipSubregionDrilldown asserts decisions.placeChipSubregionDrilldown:
// selected place chips with subdivisions carry a dropdown trigger, and selecting
// one or more subregions keeps each ancestor as a parent control chip for
// multi-selecting siblings or returning to "All of <parent>".
func TestPlaceChipSubregionDrilldown(t *testing.T) {
	ds := realDataset(t)
	s, err := newWorldServer(ds, nil)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}

	// 1. Selecting United States shows World (1) parent chip + split chip for United States with dropdown listing New York.
	_, body := get(t, s, "/?region=USA")
	pbox := html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{"World (1)", "All of World", `class="chipwrap"`, `Narrow United States to subregions`, `region=USA.33_1`} {
		if !strings.Contains(pbox, want) {
			t.Errorf("USA Place popover missing %q", want)
		}
	}

	// 2. Selecting New York keeps United States (1) as a parent control chip AND gives NY its own county dropdown.
	_, body = get(t, s, "/?region=USA.33_1")
	pbox = html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{
		"United States (1)",
		"All of United States",
		`Narrow New York to subregions`,
		`region=USA.33.24_1`,
	} {
		if !strings.Contains(pbox, want) {
			t.Errorf("NY Place popover missing %q", want)
		}
	}

	// 3. Selecting two states updates the parent control chip count to United States (2).
	_, body = get(t, s, "/?region=USA.33_1&region=USA.5_1")
	pbox = html.UnescapeString(box(t, body, "Place"))
	if !strings.Contains(pbox, "United States (2)") {
		t.Error("two selected US states should show parent control chip 'United States (2)'")
	}

	// 4. Selecting Kings County, NY keeps both United States (1) and New York (1) parent control chips.
	_, body = get(t, s, "/?region=USA.33.24_1")
	pbox = html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{"United States (1)", "New York (1)", "All of New York", "Kings, NY"} {
		if !strings.Contains(pbox, want) {
			t.Errorf("Kings, NY Place popover missing %q", want)
		}
	}

	// 5. Sea drill-down: Gulf of Mexico -> United States part of the Gulf of Mexico keeps Gulf of Mexico (1).
	_, body = get(t, s, "/?region=MRGID:25281")
	pbox = html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{"Gulf of Mexico (1)", "All of Gulf of Mexico", "High Seas of the Gulf of Mexico"} {
		if !strings.Contains(pbox, want) {
			t.Errorf("US Gulf of Mexico Place popover missing %q", want)
		}
	}
}

// TestPaginationOnLargeViews asserts decisions.paginatedLargeViews: views over
// maxUnpaged (1,200) birds paginate at pageSize (500) birds per page with
// rel="nofollow" pager links, clamp out-of-range page numbers, clear page= when
// filters change, and leave views <= 1,200 birds unpaginated.
func TestPaginationOnLargeViews(t *testing.T) {
	// Build a synthetic 1,350-species dataset (> maxUnpaged=1200 -> 3 pages of 500, 500, 350).
	base := realDataset(t)
	big := *base
	big.Species = make([]dataset.Species, 0, 1350)
	for i := 0; i < 1350; i++ {
		sp := base.Species[i%len(base.Species)]
		sp.ID = fmt.Sprintf("sp%04d", i)
		sp.CodeAliases = nil
		sp.Exotic = ""
		sp.ScientificName = fmt.Sprintf("Aves species%04d", i)
		big.Species = append(big.Species, sp)
	}
	s, err := newWorldServer(&big, nil)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}
	// Page 1: 1–500 (page 1 of 3), has Next link to page=2, no Prev link.
	_, p1 := get(t, s, "/?show=all")
	for _, want := range []string{"showing 1&ndash;500 (page 1 of 3)", `class="pager"`, `page=2&amp;show=all`, `page=3&amp;show=all`} {
		if !strings.Contains(p1, want) {
			t.Errorf("page 1 missing %q", want)
		}
	}
	// Page 2: 501–1000 (page 2 of 3).
	_, p2 := get(t, s, "/?show=all&page=2")
	if !strings.Contains(p2, "showing 501&ndash;1000 (page 2 of 3)") {
		t.Error("page 2 missing 'showing 501–1000 (page 2 of 3)'")
	}
	// Out-of-range page=99 clamps to page 3 (1001–1350).
	_, p99 := get(t, s, "/?show=all&page=99")
	if !strings.Contains(p99, "showing 1001&ndash;1350 (page 3 of 3)") {
		t.Error("page=99 did not clamp to page 3 (1001–1350)")
	}
	// North America (<= 1,200 species) stays unpaginated.
	na := newTestServer(t)
	_, naBody := get(t, na, "/?show=all")
	if strings.Contains(naBody, `class="pager"`) {
		t.Error("small dataset should not render pagination bar")
	}
}

// TestPlaceMapEndpointAndPopover asserts decisions.placeMapPicker (#52):
// the server exposes the pre-projected Equal Earth map at a hashed immutable
// URL under /boundaries/ and wires it into the Place popover with active states.
func TestPlaceMapEndpointAndPopover(t *testing.T) {
	ds := realDataset(t)
	s, err := newWorldServer(ds, nil)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}
	if s.placeMapURL == "" {
		t.Fatal("world server has empty placeMapURL")
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, s.placeMapURL, nil))
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200", s.placeMapURL, w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable", cc)
	}
	var payload struct {
		W float64 `json:"w"`
		H float64 `json:"h"`
		O string  `json:"o"`
		L []struct {
			S string `json:"s"`
		} `json:"l"`
		M []struct {
			S string `json:"s"`
		} `json:"m"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatalf("unmarshal place map JSON: %v", err)
	}
	if payload.W <= 0 || payload.H <= 0 || payload.O == "" || len(payload.L) < 150 || len(payload.M) != 101 {
		t.Errorf("unexpected place map payload: w=%.0f h=%.0f outline=%d land=%d seas=%d",
			payload.W, payload.H, len(payload.O), len(payload.L), len(payload.M))
	}
	// Place popover carries data-map, Circle regions button, and on/sub active states.
	_, body := get(t, s, "/?region=CRI&region=USA.33_1&region=MRGID:1907")
	pbox := html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{
		`data-map="` + s.placeMapURL + `"`,
		`Circle regions`,
		`CRI=on`,
		`USA=sub`,
		`MRGID:1907=on`,
	} {
		if !strings.Contains(pbox, want) {
			t.Errorf("Place popover missing %q", want)
		}
	}
}

// TestSpeciesPageRegionSubregions asserts decisions.speciesPageRegionSubregions:
// on species pages, any region chip with registered subdivisions renders with a
// dropdown arrow (▾) opening its subregions, with subregions where the bird occurs
// highlighted with class "on" and linking to /?region=<subregion>.
//
// Verifies: app.categoryOriginShown
func TestSpeciesPageRegionSubregions(t *testing.T) {
	ds := testDataset()
	ds.RegionTotals = map[string]int64{
		"USA": 1_000_000,
		"BRA": 500_000,
	}
	ds.RegionMonthlyTotals = map[string][12]int64{
		"USA": {4: 1_000_000},
		"BRA": {4: 500_000},
	}
	ds.Species[0].Regions = []string{"USA", "BRA"}
	ds.Species[0].RegionCounts = []int64{1000, 500}
	ds.Species[0].RegionMonths = [][12]int64{{4: 1000}, {4: 500}}

	subs := &dataset.Counties{
		Counties: []dataset.County{
			{ID: "USA.33_1", Name: "New York", State: "USA", Total: 200000, Monthly: [12]int64{4: 200000}},
			{ID: "USA.5_1", Name: "California", State: "USA", Total: 300000, Monthly: [12]int64{4: 300000}},
			{ID: "BRA.25_1", Name: "São Paulo", State: "BRA", Total: 250000, Monthly: [12]int64{4: 250000}},
			{ID: "BRA.14_1", Name: "Pará", State: "BRA", Total: 250000, Monthly: [12]int64{4: 250000}},
		},
		Species: []string{ds.Species[0].ScientificName},
	}
	eNY, _ := dataset.NewCountyEntry(0, [12]int64{4: 600}, false, [12]bool{})
	eSP, _ := dataset.NewCountyEntry(0, [12]int64{4: 750}, false, [12]bool{})
	// Pará is below the presence bar (e.g. <5 records): must NOT be marked on in data-subs.
	ePA, _ := dataset.NewCountyEntry(0, [12]int64{4: 2}, true, [12]bool{})
	subs.Entries = [][]dataset.CountyEntry{{eNY}, nil, {eSP}, {ePA}}
	if err := subs.Index(); err != nil {
		t.Fatal(err)
	}

	s, err := newWorldServer(ds, subs)
	if err != nil {
		t.Fatalf("newWorldServer: %v", err)
	}

	_, body := get(t, s, "/species/"+ds.Species[0].ID)

	// 1. Brazil chip has .chipwrap.regchip-wrap, .regchip for Brazil, and .subdrop with .regsubtrig.
	// Subregion choices are omitted from static HTML when BRA is already in data-subs, and
	// populated lazily on toggle by detail.html's script.
	for _, want := range []string{
		`class="chipwrap regchip-wrap"`,
		`class="regchip" href="/?region=BRA" rel="nofollow" title="Brazil: 1 of 2 subdivisions`,
		`Brazil <span class="regfrac">1/2</span>`,
		`<details class="subdrop" name="subdrop" data-sub="BRA">`,
		`<summary class="subtrig regsubtrig" title="Choose subregions of Brazil" aria-label="Choose subregions of Brazil">&#9662;</summary>`,
		`<div class="subpop"><a class="btn suball" href="/?region=BRA" rel="nofollow">All birds in Brazil</a></div>`,
		`data-subs="`,
		`São Paulo`,
		`Pará`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("species page missing %q", want)
		}
	}
	if strings.Contains(body, `title="Present in São Paulo`) {
		t.Error("BRA subregions should not be duplicated as static HTML when data-subs already carries them")
	}
	// Above-bar São Paulo must have on:true in data-subs; below-bar Pará must NOT.
	if !strings.Contains(body, `&#34;n&#34;:&#34;São Paulo&#34;,&#34;u&#34;:&#34;/?region=BRA.25_1&#34;,&#34;on&#34;:true`) {
		t.Error("data-subs missing on:true for above-bar São Paulo")
	}
	if strings.Contains(body, `&#34;n&#34;:&#34;Pará&#34;,&#34;u&#34;:&#34;/?region=BRA.14_1&#34;,&#34;on&#34;:true`) {
		t.Error("below-bar Pará must not be marked on:true in data-subs")
	}
}
