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
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"birdview/docs"
	"birdview/internal/dataset"
	"birdview/internal/month"
	"birdview/internal/region"
	"birdview/internal/status"
	"birdview/internal/taxonomy"
	"birdview/internal/trait"
	"birdview/internal/view"
	"birdview/web"
)

// fixtureHabitat and fixtureNiche give each fixture family a plausible
// AVONET value, spread across the vocabulary so the controls have more than
// one option and the "hidden when empty" rule is exercised rather than
// assumed. Ardeidae gets a second, ours-marked habitat so the origin
// distinction appears in the fixture too.
func fixtureHabitat(fam string) dataset.Assignment {
	switch fam {
	case "Ardeidae", "Recurvirostridae":
		return trait.Published("Wetland")
	case "Alcidae":
		return trait.Published("Marine")
	case "Corvidae":
		return trait.Published("Human Modified")
	default:
		return trait.Published("Forest")
	}
}

func fixtureNiche(fam string) dataset.Assignment {
	switch fam {
	case "Ardeidae", "Alcidae", "Recurvirostridae":
		return trait.Published("Aquatic predator")
	case "Trochilidae":
		return trait.Published("Nectarivore")
	case "Corvidae":
		return trait.Published("Omnivore")
	default:
		return trait.Published("Invertivore")
	}
}

func testDataset() *dataset.Dataset {
	mk := func(id, common, sci, fam string, bill, head, neck, body, tail, span, mass, chord float64, k dataset.Kind) dataset.Species {
		m := func(v float64) dataset.Metric {
			return dataset.Metric{Value: v, Prov: dataset.Provenance{
				Kind: dataset.Measured, Source: "AVONET v7, sheet AVONET2_eBird", SourceTaxon: sci}}
		}
		mod := func(v float64, s string) dataset.Metric {
			return dataset.Metric{Value: v, Prov: dataset.Provenance{Kind: dataset.Modeled, Model: s}}
		}
		sp := dataset.Species{
			// The id IS the eBird code in production (product.englishNameChoice), so the fixture
			// mirrors that rather than keeping the scientific-name slug it
			// used to carry. The slug argument survives only as a readable
			// label in the table below.
			ID: code(common),
			Names: map[dataset.Locale]string{
				dataset.LocaleNA:    common,
				dataset.LocaleWorld: worldName(common),
			},
			SpeciesCode: code(common), ScientificName: sci, Family: fam,
			FamilyCommon: fam + " family", FamilyColor: "#86efac", FamilyText: "#000000",
			TotalLength: mod(bill+head+neck+body+tail, "sum of the five drawn segments"),
			Wingspan:    dataset.Metric{Value: span, Prov: dataset.Provenance{Kind: k, Source: "Fox et al. 2026", SourceTaxon: "Other species"}},
			Mass:        m(mass),
			WingChord:   m(chord),
			Segments: dataset.Segments{
				Bill: m(bill), Head: mod(head, "cranial vault model"), Neck: mod(neck, "neck ratio for "+fam),
				Body: mod(body, "trunk model"), Tail: m(tail),
			},
			// Habitat and diet (product.habitatAndDietFilters). The fixture carries real AVONET
			// values so the trait controls have something to offer: an
			// option no fixture species holds is correctly hidden, and a
			// fixture with no assignments renders an empty control.
			Habitats: []dataset.Assignment{fixtureHabitat(fam)},
			Niches:   []dataset.Assignment{fixtureNiche(fam)},
		}
		return sp
	}
	// Passeriformes deliberately holds TWO families. With one family per order,
	// "select the whole group" and "select the first family" are the same
	// operation, and a bug in the group logic passes unnoticed.
	orders := map[string]string{
		"Trochilidae": "Apodiformes", "Turdidae": "Passeriformes",
		"Corvidae": "Passeriformes", "Ardeidae": "Pelecaniformes",
		"Recurvirostridae": "Charadriiformes", "Alcidae": "Charadriiformes",
	}
	// The stilt adds a fourth order, so the order-group controls are exercised
	// against something other than the two-family Passeriformes case.
	//
	// The final column is the wing chord, and the crow's wingspan is MODELED on
	// purpose: without one modeled span in the fixture, every crossbar renders
	// solid and the split of product.measuredVersusModeled is never exercised. Every chord is shorter
	// than its own half-span, as it is for all 841 real species.
	sp := []dataset.Species{
		mk("annhum", "Anna's Hummingbird", "Calypte anna", "Trochilidae", 18, 12, 6, 40, 26, 120, 4, 49, dataset.Measured),
		mk("amerob", "American Robin", "Turdus migratorius", "Turdidae", 20, 18, 12, 90, 85, 390, 77, 130, dataset.Measured),
		mk("amecro", "American Crow", "Corvus brachyrhynchos", "Corvidae", 50, 30, 22, 170, 180, 1000, 450, 330, dataset.Modeled),
		mk("blasti", "Black-necked Stilt", "Himantopus mexicanus", "Recurvirostridae", 66.6, 42.1, 40.3, 89.5, 73.6, 750, 176.8, 230, dataset.NearMatch),
		mk("greblu", "Great Blue Heron", "Ardea herodias", "Ardeidae", 140, 40, 200, 300, 180, 1825, 2400, 466.4, dataset.NearMatch),
		// The murre is heavier than the crow while being shorter and
		// narrower-winged, and it is the only species here for which the
		// three metrics disagree. Without it the fixture is monotonic in
		// length, wingspan, and mass alike, so every sort produces the same
		// order and a Sort by control that ignored its metric entirely would
		// pass its own test. Real values: Uria lomvia is a dense diver.
		mk("thimur", "Thick-billed Murre", "Uria lomvia", "Alcidae", 32, 40, 28, 200, 46, 726, 964, 206, dataset.Measured),
	}
	// Regions, so the filter of product.regionAndMonthFilter has something to filter. Deliberately
	// uneven: the hummingbird is western only, the murre is a seabird that
	// also comes ashore, and the heron is in no region at all -- which is the
	// case the filter must not silently swallow.
	regionsOf := map[string][]string{
		"annhum": {"USA.5_1", "USA.38_1"},            // California, Oregon
		"amerob": {"USA.5_1", "USA.39_1", "CAN.9_1"}, // CA, Pennsylvania, Ontario
		"amecro": {"USA.39_1", "CAN.9_1"},            // Pennsylvania, Ontario
		"blasti": {"USA.5_1"},                        // California
		"thimur": {"USA.2_1", "MRGID:1908"},          // Alaska, and at sea (North Pacific Ocean)
	}
	// Where each is the biggest share of what its region records (product.shareOfRecords).
	// The heron is left without one on purpose: it is in no region either,
	// and the tile must render the em-dash line rather than a shorter tile
	// that takes its row out of step.
	commonestOf := map[string]*dataset.Commonest{
		"annhum": {Region: "USA.5_1", Records: 4000, RegionRecords: 1000000},
		"amerob": {Region: "CAN.9_1", Records: 73005, RegionRecords: 1817968},
		"amecro": {Region: "USA.39_1", Records: 1200, RegionRecords: 480000},
		"blasti": {Region: "USA.5_1", Records: 90, RegionRecords: 1000000},
		"thimur": {Region: "USA.2_1", Records: 5000, RegionRecords: 6055121},
	}
	// Records per region, parallel to Regions, and the regions' own totals.
	// Uneven on purpose: the robin is dense in Ontario and thin in
	// California, so narrowing the filter to Ontario must raise its share.
	countsOf := map[string][]int64{
		"annhum": {4000, 900},
		"amerob": {9000, 21000, 73005},
		"amecro": {1200, 40000},
		"blasti": {90},
		"thimur": {5000, 300},
	}
	for i := range sp {
		sp[i].Regions = regionsOf[sp[i].ID]
		sp[i].RegionCounts = countsOf[sp[i].ID]
		sp[i].Commonest = commonestOf[sp[i].ID]
	}
	// One assignment of each non-published origin, so the fixture exercises
	// what BirdView adds rather than only what AVONET publishes. Without
	// these the /added page renders empty and its test proves nothing.
	for i := range sp {
		switch sp[i].ID {
		case "greblu": // heron: AVONET's wetland, plus the tidal flats it also works
			sp[i].Habitats = append(sp[i].Habitats,
				trait.BirdView("Coastal", "forages on tidal flats as readily as on fresh water"))
		case "thimur": // murre: AVONET's Marine, refined from where its records lie (decisions.openOceanSplit)
			sp[i].Habitats = append(sp[i].Habitats,
				dataset.Assignment{Value: "Marine-inshore", Origin: dataset.Derived, Doc: "data#open-ocean-or-near-shore",
					Why: "12% of its 2,000 eBird records on water are more than 10 km from shore (under 25%)"})
		case "amecro": // crow: level says mixed, niche names one food
			sp[i].Niches = append(sp[i].Niches,
				trait.Derived("Invertivore", "AVONET's trophic level is Omnivore though its niche names seeds"))
		}
	}

	// One mass is a near-match, as 10 of the 841 real ones are. Without it
	// every mass square renders solid and the dashed branch of product.measuredVersusModeled is never
	// drawn -- the same gap the crow's modeled wingspan fills for the crossbar,
	// and it was found by breaking the code and watching the check not fail.
	// Banding codes on two birds, so the find box's list is checked with and
	// without one (product.bandingCodes).
	for i := range sp {
		switch sp[i].ID {
		case "amecro":
			sp[i].BandingCode = "AMCR"
		case "annhum":
			sp[i].BandingCode = "ANHU"
		}
	}
	for i := range sp {
		if sp[i].ID == "blasti" {
			sp[i].Mass.Prov = dataset.Provenance{Kind: dataset.NearMatch,
				Source: "AVONET v7, sheet AVONET2_eBird", SourceTaxon: "Himantopus himantopus"}
		}
	}

	var fams []dataset.Family
	seenFam := map[string]bool{}
	for i := range sp {
		sp[i].Order = orders[sp[i].Family]
		if seenFam[sp[i].Family] {
			continue
		}
		seenFam[sp[i].Family] = true
		fams = append(fams, dataset.Family{
			Name: sp[i].Family, Common: sp[i].FamilyCommon, Order: sp[i].Order,
			Color: "#86efac", TextColor: "#000000",
			OrderCommon: orders[sp[i].Family] + " (group)",
		})
	}
	// Every bird record each region holds, over all species. The
	// denominator of the share a tile shows: dividing by what the same
	// observers saw in the same place is what cancels out how hard they
	// were looking.
	//
	// SEA.PAC carries one again (decisions.honestSeaDenominator). Its value is far larger than the
	// murre's 300 records there, as a real sea's is -- every bird recorded
	// on that water, not a sum over the few species placed in it, which is
	// the error that made a marine share meaningless.
	totals := map[string]int64{
		"USA.5_1": 1000000, "USA.38_1": 200000, "USA.39_1": 480000,
		"CAN.9_1": 1817968, "USA.2_1": 6055121, "MRGID:1908": 1596171,
	}
	// A second code for the heron, as Cornell's taxonomy gives some species
	// one AviList does not (product.ebirdLink, decisions.ebirdCodeAliases).
	for i := range sp {
		if sp[i].ID == "greblu" {
			sp[i].CodeAliases = []string{"grbher3"}
		}
	}
	return &dataset.Dataset{Families: fams, Species: sp, RegionTotals: totals,
		Undrawn: undrawnFixture()}
}

// undrawnFixture holds one bird of each verdict the derivation can reject a
// species with (product.undrawnSpeciesAnswer).
//
// All three, because the page says genuinely different things for each, and
// the one that matters is `absent`: it is the verdict whose counts were never
// measured, so it is the only case that can catch a page printing zeros as
// though they were a result. A fixture carrying the two measured verdicts
// would render correctly and prove nothing about the third.
//
// The figures are the real ones, so the prose read while developing is the
// prose a reader gets: Passenger Pigeon really does recur across 89 episodes
// in 52 years, and really does stop on 1902-05-18.
func undrawnFixture() []dataset.Undrawn {
	names := func(na string) map[dataset.Locale]string {
		return map[dataset.Locale]string{
			dataset.LocaleNA: na, dataset.LocaleWorld: worldName(na)}
	}
	return []dataset.Undrawn{{
		ID: "paspig", CodeAliases: []string{"ectopistes_migratorius"}, Names: names("Passenger Pigeon"),
		ScientificName: "Ectopistes migratorius", Status: "historical",
		Region: "CAN.9_1", Episodes: 89, Years: 52, Records: 145,
		LastSeen: "1902-05-18",
	}, {
		ID: "sedwar1", Names: names("Sedge Warbler"),
		ScientificName: "Acrocephalus schoenobaenus", Status: "vagrant",
		Region: "USA.2_1", Episodes: 2, Years: 2, Records: 4,
		LastSeen: "2018-10-04",
	}, {
		// No region, no counts, no date -- which is exactly what the ingest
		// emits for `absent`, the derivation never having run a date query
		// for this bird.
		ID: "lillov1", Names: names("Lilian's Lovebird"),
		ScientificName: "Agapornis lilianae", Status: "absent",
	}}
}

// code builds a plausible eBird species code from a common name, so the
// fixture exercises the same rendering path as real data.
//
// Lower case and SIX characters where the name allows, matching the real
// shape: "American Robin" gives "amerob". Real codes run 4 to 8 characters,
// which is why nothing may assume a width.
func code(common string) string {
	var out []byte
	for _, w := range strings.Fields(common) {
		for len(w) < 3 {
			w += "x"
		}
		out = append(out, strings.ToLower(w[:3])...)
		if len(out) >= 6 {
			break
		}
	}
	for len(out) < 6 {
		out = append(out, 'x')
	}
	return string(out[:6])
}

// worldName gives the fixture a world name that is different from its North
// American one AND is not a superstring of it, so "the page does not contain
// the other locale's name" is a check that can actually fail.
//
// The first version appended " (world)", which contains the NA name whole --
// so the world page trivially contained both and the negative assertion was
// vacuous. Reversing the words avoids it: "American Robin" / "Robin American".
func worldName(common string) string {
	w := strings.Fields(common)
	for i, j := 0, len(w)-1; i < j; i, j = i+1, j-1 {
		w[i], w[j] = w[j], w[i]
	}
	return strings.Join(w, " ")
}

func newTestServer(t *testing.T) *server {
	t.Helper()
	s, err := newServer(testDataset(), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	return s
}

func get(t *testing.T, s *server, path string) (int, string) {
	t.Helper()
	// Drop the fragment, because a browser does: it is dereferenced on the
	// client and never sent. httptest.NewRequest takes the target literally,
	// so without this a pick link's "#s-annhum" lands inside RawQuery
	// and the last species value becomes "annhum#s-annhum" --
	// which resolves to nothing and is quietly dropped as a dead id. Following
	// a pick link in a test would then exercise something no browser can do.
	if i := strings.IndexByte(path, '#'); i >= 0 {
		path = path[:i]
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code, w.Body.String()
}

// Verifies: repo.bothCommandsBuild
func TestRoutesServe(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{
		"/?month=all&show=all", "/static/styles.css", "/species/greblu",
		"/?month=all&show=all&family=Ardeidae", "/?month=all&show=all&by=mass&units=metric&step=30",
	} {
		if code, body := get(t, s, path); code != http.StatusOK {
			t.Errorf("%s: status %d", path, code)
		} else if len(body) == 0 {
			t.Errorf("%s: empty body", path)
		}
	}
	if code, _ := get(t, s, "/species/nonesuch"); code != http.StatusNotFound {
		t.Errorf("unknown species: status %d, want 404", code)
	}
}

// externalSubresource finds something the browser would FETCH from another
// host: any src attribute, or a stylesheet link.
//
// Deliberately not every external href. A hyperlink the reader may click is not
// a subresource and does not affect self-containment -- and CC BY requires
// links to each source and license, so a rule against all external hrefs is in
// direct conflict with app.attributionComplete. The first version of this check made exactly
// that mistake and failed the moment proper attribution was added.
var externalSubresource = regexp.MustCompile(
	`(?:src\s*=\s*"(?:https?:)?//[^"]+|<link[^>]+href\s*=\s*"(?:https?:)?//[^"]+)`)

// TestNoExternalResources asserts tech.selfContainedServer where it actually bites: a page that
// pulls a stylesheet or script from a CDN is not self-contained, however
// self-contained the binary is. The previous design loaded Tailwind from
// cdn.tailwindcss.com and would have failed this.
//
// What it must NOT forbid is an ordinary hyperlink. tech.selfContainedServer is about what the
// page loads, not where it points, and CC BY obliges BirdView to link out to
// every source and license.
//
// Verifies: app.noServerNetworkRequest
func TestNoExternalResources(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{"/?month=all&show=all", "/species/greblu"} {
		_, body := get(t, s, path)
		if m := externalSubresource.FindAllString(body, -1); len(m) > 0 {
			t.Errorf("%s fetches external resources: %v", path, m)
		}
	}
}

// Verifies: app.tileCarriesHeaderAndMetrics
func TestTileShowsHeaderAndMetrics(t *testing.T) {
	_, body := get(t, newTestServer(t), "/?month=all&show=all")
	for _, want := range []string{
		"American Robin",     // common name
		"(amerob)",           // eBird species code, in parentheses after it
		"Turdus migratorius", // scientific name
		"Turdidae",           // family badge, scientific name
		"Turdidae family",    // family badge, common name alongside it
		"<svg",               // the diagram
		// The three main metrics, named in full rather than as L/W/M (product.tileContents).
		// Spelled out they are also worth asserting: "M " matched almost
		// anything on the page.
		"Length ", ">Wingspan ", ">Mass</span> ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("tile is missing %q", want)
		}
	}

	// The numbers come first (product.tileContents, decisions.tileMeasurementLines): the common
	// name and its codes, length, bill, and tail, wingspan, inner span, and chord, and the
	// share line, all above the drawing; the mass named beside the cube in it;
	// and under it the short family badge, then the scientific name. The crow
	// is the fixture's bird with a banding code.
	crow := tileOf(t, body, "amecro")
	order := []struct{ what, mark string }{
		{"the common name", `<span class="cnname">American Crow</span>`},
		{"the banding code", "AMCR"},
		{"the eBird code", "(amecro)"},
		{"the length", ">Length "},
		{"the bill", ">Bill</span> "},
		{"the tail", ">Tail</span> "},
		{"the wingspan", ">Wingspan "},
		{"the inner span", ">Inner</span> "},
		{"the chord", ">Chord</span> "},
		{"the share line", `<div class="share">`},
		{"the drawing", `<svg class="dia"`},
		{"the mass, beside the cube", `<span class="ml`},
		{"the scientific name", "Corvus brachyrhynchos"},
	}
	last := -1
	for i, o := range order {
		at := strings.Index(crow, o.mark)
		if at < 0 {
			t.Errorf("the crow's tile has no %s (%q)", o.what, o.mark)
			continue
		}
		if at < last {
			t.Errorf("on the crow's tile %s comes before %s", o.what, order[i-1].what)
		}
		last = at
	}
	// The short badge: the family's scientific name, its common name only as
	// the tooltip.
	if m := regexp.MustCompile(`(?s)<(?:span|a) class="badge"[^>]*>(.*?)</(?:span|a)>`).FindStringSubmatch(crow); m == nil ||
		strings.TrimSpace(m[1]) != "Corvidae" {
		t.Errorf("the crow's badge reads %q; on a tile it is the family's scientific name alone", m)
	}
	if !strings.Contains(crow, `class="chip genus"`) {
		t.Error("the crow's tile has no genus chip")
	}
}

// TestTileMassLabelSitsOnTheCube asserts the drawing's one label (product.tileContents): on
// every tile, the mass, set as page text placed in percent of the drawing, starts right of the
// cube and stands on the cube's foot, and the drawing holds no text of its own.
//
// Verifies: app.tileCarriesHeaderAndMetrics
func TestTileMassLabelSitsOnTheCube(t *testing.T) {
	_, body := get(t, newTestServer(t), "/?month=all&show=all")
	face := regexp.MustCompile(`(?s)<rect class="mcface" x="([\d.]+)" y="([\d.]+)"\s*width="([\d.]+)" height="([\d.]+)"/>`)
	label := regexp.MustCompile(`<span class="ml(?: est)?"(?: title="[^"]*")?\s*style="left:([\d.]+)%;bottom:([\d.]+)%"><span class="k k-mass">Mass</span> `)
	f := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	n := 0
	for _, id := range []string{"annhum", "amerob", "amecro", "greblu", "blasti"} {
		seg := tileOf(t, body, id)
		c, l := face.FindStringSubmatch(seg), label.FindStringSubmatch(seg)
		if c == nil || l == nil {
			t.Errorf("%s: cube %v, mass label %v; the tile needs both", id, c != nil, l != nil)
			continue
		}
		n++
		w, h := tileBox.W, tileBox.H
		// Percentages are written to a tenth, so a tenth of a percent is the tolerance.
		if foot, base := f(c[2])+f(c[4]), h-f(l[2])*h/100; math.Abs(foot-base) > h/1000+0.01 {
			t.Errorf("%s: the mass label's baseline is at %.1f, the cube's foot at %.1f", id, base, foot)
		}
		if right, x := f(c[1])+f(c[3]), f(l[1])*w/100; x <= right {
			t.Errorf("%s: the mass label starts at %.1f, inside the cube, which ends at %.1f", id, x, right)
		}
		if svg := mustMatch(t, seg, `(?s)(<svg class="dia".*?</svg>)`, "the drawing"); strings.Contains(svg, "<text") {
			t.Errorf("%s: the drawing carries text; the mass is its one label, beside it as page text", id)
		}
	}
	if n == 0 {
		t.Fatal("no tile measured")
	}
}

// diagrams splits a page into its individual <svg> blocks.
func diagrams(t *testing.T, body string) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<svg class="dia".*?</svg>`).FindAllString(body, -1) {
		out = append(out, m)
	}
	if len(out) == 0 {
		t.Fatal("page contains no diagrams")
	}
	return out
}

// TestDiagramStaysInsideItsBox checks the whole scale chain end to end on the rendered page:
// Reference picks the scale, Layout turns it into pixels, and the template centers the result. An
// error anywhere in that chain shows up here as a drawing that runs off the top or bottom of its own
// viewBox. The longest bird shown fills its box exactly, leaving no slack for an arithmetic error to
// hide in; under the one scale the rest are drawn smaller, where a bad offset merely looks off-center.
//
// Verifies: app.nextViewDrawsOneSet, app.tileCarriesHeaderAndMetrics.
func TestDiagramStaysInsideItsBox(t *testing.T) {
	_, body := get(t, newTestServer(t), "/?month=all&show=all")

	coord := regexp.MustCompile(`\b(?:y1|y2|cy)="(-?[0-9.]+)"`)
	for _, d := range diagrams(t, body) {
		vb := mustMatch(t, d, `viewBox="0 0 [0-9.]+ ([0-9.]+)"`, "the diagram viewBox")
		boxH, err := strconv.ParseFloat(vb, 64)
		if err != nil {
			t.Fatalf("unreadable viewBox height %q", vb)
		}
		dy, err := strconv.ParseFloat(mustMatch(t, d, `translate\(0,(-?[0-9.]+)\)`, "the centering transform"), 64)
		if err != nil {
			t.Fatalf("unreadable transform offset: %v", err)
		}
		var lowest float64
		for _, m := range coord.FindAllStringSubmatch(d, -1) {
			v, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				t.Fatalf("unreadable coordinate %q", m[1])
			}
			if v > lowest {
				lowest = v
			}
		}
		// The template rounds to one decimal, so allow a rounding epsilon.
		name := mustMatch(t, d, `aria-label="scaled outline of ([^"]+)"`, "the diagram label")
		if dy+lowest > boxH+0.2 {
			t.Errorf("%s: drawing reaches %.1f in a %.1f box -- it is clipped at the bottom",
				name, dy+lowest, boxH)
		}
		if dy < -0.2 {
			t.Errorf("%s: drawing starts at %.1f, above the top of the box", name, dy)
		}
	}
}

// TestDiagramIsVerticallyCentered asserts product.tileContents: a bird shorter than the
// drawing area sits in the middle of it, not on the floor.
//
// This matters most under global scale, where a small bird occupies a fraction
// of the tile's height and bottom-alignment reads as a rendering fault rather
// than as the size difference it is.
//
// Verifies: app.tileCarriesHeaderAndMetrics
func TestDiagramIsVerticallyCentered(t *testing.T) {
	_, body := get(t, newTestServer(t), "/?month=all&show=all")

	if strings.Contains(body, "xMidYMax") {
		t.Error("diagram is bottom-anchored (xMidYMax); it should be centered")
	}
	m := regexp.MustCompile(`translate\(0,([0-9.]+)\)`).FindAllStringSubmatch(body, -1)
	if len(m) == 0 {
		t.Fatal("no diagram transforms found")
	}
	// Under one global scale the smallest bird has the most slack, so at least
	// one diagram must be inset from the top.
	var inset bool
	for _, g := range m {
		if v, _ := strconv.ParseFloat(g[1], 64); v > 0.05 {
			inset = true
		}
	}
	if !inset {
		t.Error("every diagram sits at offset 0; under global scale smaller birds should be inset")
	}
}

// TestDetailShowsEverySegmentWithProvenance asserts product.tileOpensDetail and product.metricProvenanceExplained: the detail
// view lists all five segments as well as the three main metrics, each with its
// provenance explained.
//
// Verifies: app.detailShowsProvenance
func TestDetailShowsEverySegmentWithProvenance(t *testing.T) {
	_, body := get(t, newTestServer(t), "/species/greblu")
	for _, label := range []string{"Total length", "Wingspan", "Mass",
		"Bill", "Head", "Neck", "Body", "Tail"} {
		if !strings.Contains(body, ">"+label+"<") {
			t.Errorf("detail view omits %q", label)
		}
	}
	for _, want := range []string{
		"neck ratio for Ardeidae",   // the family's model is named (product.neckModelPerFamily)
		"measured on Other species", // near-match names the borrowed taxon
		"drawing convention",        // the neck disclosure (product.metricProvenanceExplained)
	} {
		if !strings.Contains(body, want) {
			t.Errorf("detail view omits %q", want)
		}
	}
	// It is the same tile, enlarged: the header must be there too.
	for _, want := range []string{"Great Blue Heron", "Ardea herodias", "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail view is not the tile enlarged; missing %q", want)
		}
	}
}

// Verifies: app.familyFilterSelectsAndClears
func TestFamilyFilter(t *testing.T) {
	s := newTestServer(t)
	_, all := get(t, s, "/?month=all&show=all")
	if !strings.Contains(all, "American Robin") || !strings.Contains(all, "Great Blue Heron") {
		t.Fatal("unfiltered view should show every species")
	}
	_, one := get(t, s, "/?month=all&show=all&family=Ardeidae")
	if strings.Contains(one, "American Robin") {
		t.Error("filtering to Ardeidae still shows a Turdidae species")
	}
	if !strings.Contains(one, "Great Blue Heron") {
		t.Error("filtering to Ardeidae dropped the heron")
	}

	// The selector labels each family with both names (product.familyFilter): the scientific
	// name alone makes the user translate before they can choose.
	sel := box(t, all, "Family")
	for _, want := range []string{"Ardeidae", "Ardeidae family", "Turdidae", "Trochilidae"} {
		if !strings.Contains(sel, want) {
			t.Errorf("family selector is missing %q", want)
		}
	}
	// And carries NO per-control count. One count sits above the list instead,
	// because a per-chip count is only true while family is the only filter:
	// add a region and "Parulidae 51" is false in Hawaii (product.familyFilter).
	// A chip count rendered as "<em>common</em><b>51</b>".
	if strings.Contains(sel, "</em><b>") {
		t.Error("the family selector still carries per-entry counts; they belong above the list")
	}
	if !strings.Contains(all, `<span class="shown">`) {
		t.Error("no count above the list, so the counts were removed and not replaced")
	}

	// Grouped by order, in checklist sequence rather than alphabetically
	// (product.familyFilter). Alphabetical would put Ardeidae first; the fixture's checklist
	// order puts Trochilidae first.
	for _, order := range []string{"Apodiformes", "Passeriformes", "Pelecaniformes"} {
		if !strings.Contains(sel, order) {
			t.Errorf("selector does not show the order %q as a group", order)
		}
	}
	if a, b := strings.Index(sel, "Apodiformes"), strings.Index(sel, "Pelecaniformes"); a > b {
		t.Error("selector is not in checklist sequence; groups appear reordered")
	}
	// Each family chip sits inside its order's group.
	gi := strings.Index(sel, "Passeriformes")
	next := strings.Index(sel[gi+1:], `<span class="lbl">`)
	if next < 0 {
		next = len(sel) - gi
	}
	if !strings.Contains(sel[gi:gi+next], "Turdidae") {
		t.Error("Turdidae is not inside the Passeriformes group")
	}
}

// tileArea returns the part of the home page below its count line's
// settings, whose choices name families and regions. Every assertion about
// which birds are DISPLAYED has to be scoped here, or it silently answers a
// different question.
func tileArea(t *testing.T, body string) string {
	t.Helper()
	i := strings.LastIndex(body, "</details>")
	if i < 0 {
		t.Fatal("no count-line settings on the page; cannot locate the tile area")
	}
	return body[i:]
}

// footer returns the first tile's measurements: its two lines of lengths
// and its mass label, beside the cube (product.tileContents).
func footer(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, `<div class="tilewrap"`)
	if i < 0 {
		t.Fatal("no tile in the page")
	}
	tile := body[i:]
	if j := strings.Index(tile[1:], `<div class="tilewrap"`); j > 0 {
		tile = tile[:j+1]
	}
	var out []string
	for _, m := range regexp.MustCompile(`(?s)<div class="ft">.*?</div>|<span class="ml[^>]*>.*?</span>.*?</span>`).FindAllString(tile, -1) {
		out = append(out, m)
	}
	if len(out) != 3 {
		t.Fatalf("the first tile has %d of its two measurement lines and its mass label", len(out))
	}
	return strings.Join(out, "\n")
}

// TestUnitToggle asserts product.imperialByDefault where the user actually reads the numbers.
//
// The earlier version of this check only looked for a centimeter value
// somewhere on the page, and passed while every tile was hardcoded to inches:
// the section headers alone satisfied it. Asserting on the tile footer is the
// difference between checking the requirement and checking that some part of
// the page happens to mention the right unit.
//
// Verifies: app.unitToggleSwitches
func TestUnitToggle(t *testing.T) {
	s := newTestServer(t)

	// Counting units, rather than looking for a forbidden substring, is what
	// makes this bite. A footer hardcoded to render inches as `3.9"` contains
	// no " in" token at all, so an exclusion list silently misses it; requiring
	// that all three metrics carry the selected system's units does not.
	check := func(path string, wantLen, wantMass []string) {
		t.Helper()
		_, body := get(t, s, path)
		// The tooltips are not what the reader reads, and their definitions say "in" and "the
		// tip"; count only the numbers shown.
		f := regexp.MustCompile(`\stitle="[^"]*"`).ReplaceAllString(footer(t, body), "")
		// Length, bill, tail, wingspan, and the chord where it is known: every
		// number on the tile, less the mass, carries a length unit of the system.
		values := len(regexp.MustCompile(`\d ?[a-z]+</span>`).FindAllString(f, -1))
		if n := countAny(f, wantLen); n < 4 || n != values-1 {
			t.Errorf("%s: footer %q has %d length values in %v for %d measurements", path, f, n, wantLen, values-1)
		}
		if n := countAny(f, wantMass); n != 1 {
			t.Errorf("%s: footer %q has %d of the one mass value in %v", path, f, n, wantMass)
		}
	}
	check("/?month=all&show=all", []string{" in"}, []string{" oz", " lb"})
	check("/?month=all&show=all&units=metric", []string{" cm"}, []string{" g", " kg"})

	_, a := get(t, s, "/?month=all&show=all")
	_, b := get(t, s, "/?month=all&show=all&units=metric")
	if footer(t, a) == footer(t, b) {
		t.Error("tile footer is identical in both unit systems; the toggle does nothing")
	}
}

// countAny counts how many of the given tokens appear in s, totaled.
func countAny(s string, tokens []string) int {
	n := 0
	for _, tok := range tokens {
		n += strings.Count(s, tok)
	}
	return n
}

// TestMassUnitsBySystem pins the mass conversions, which are the ones an
// earlier version got backwards by rendering kilograms under imperial.
//
// Expected values are computed from the definition (1 oz = 28.349523125 g),
// not read off a run.
//
// Verifies: app.unitToggleSwitches
func TestMassUnitsBySystem(t *testing.T) {
	cases := []struct {
		g                float64
		imperial, metric string
	}{
		{4, "0.14 oz", "4 g"},       // hummingbird
		{77, "2.7 oz", "77 g"},      // robin
		{2400, "5.3 lb", "2.40 kg"}, // heron
	}
	for _, c := range cases {
		// One bird is its own scope, which is the old per-value behavior.
		if got := unitsFor(false, c.g).format(c.g, view.ByMass); got != c.imperial {
			t.Errorf("%.0f g imperial: got %q, want %q", c.g, got, c.imperial)
		}
		if got := unitsFor(true, c.g).format(c.g, view.ByMass); got != c.metric {
			t.Errorf("%.0f g metric: got %q, want %q", c.g, got, c.metric)
		}
	}
}

// TestDetailDrawsFullScale asserts product.tileOpensDetail: the detail view fills its box with
// the one bird it is about, whatever scale the index is using.
//
// Under the global default a kinglet is a few pixels tall on the index, which
// is the honest comparison. Inheriting that here would leave nothing to look at
// on the page devoted to it.
//
// Verifies: app.detailDrawsFullScale
func TestDetailDrawsFullScale(t *testing.T) {
	s := newTestServer(t)
	// The hummingbird is the smallest fixture bird, so it is the one that would
	// be reduced to nothing if the index's scale leaked through.
	for _, path := range []string{
		"/species/annhum",
		"/species/annhum?scale=global",
		"/species/annhum?scale=section",
	} {
		_, body := get(t, s, path)
		m := regexp.MustCompile(`translate\(0,([0-9.]+)\)`).FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: no diagram transform", path)
		}
		// Filling the box vertically means no vertical slack, so no inset.
		if v, _ := strconv.ParseFloat(m[1], 64); v > 0.5 {
			t.Errorf("%s: diagram inset by %.1f px; it should fill the view", path, v)
		}
	}
}

// TestChipTextInheritsItsBackgroundsTextColor guards a bug that shipped: chips
// carry a generated background with a matching black-or-white text color, and
// the stylesheet set the family common name to a fixed gray. Gray is unreadable
// on both halves of the palette, so the common name vanished on roughly a
// dozen chips.
//
// The rule is structural: nothing inside a colored chip or badge may set its
// own color. Checking the stylesheet is crude but it catches precisely the
// regression, which a rendering test cannot see.
//
// Verifies: app.badgeTextInheritsColor
func TestChipTextInheritsItsBackgroundsTextColor(t *testing.T) {
	css, err := web.Static.ReadFile("static/styles.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range strings.Split(string(css), "}") {
		open := strings.Index(rule, "{")
		if open < 0 {
			continue
		}
		sel, body := rule[:open], rule[open+1:]
		// Only descendants matter. A default color on the bare .chip is fine --
		// the "All" chip has no generated background and needs one. The bug was
		// in the parts nested inside a chip whose background IS generated.
		if !descendantOfColored(sel) {
			continue
		}
		for _, decl := range strings.Split(body, ";") {
			decl = strings.TrimSpace(decl)
			if !strings.HasPrefix(decl, "color:") {
				continue
			}
			v := strings.TrimSpace(strings.TrimPrefix(decl, "color:"))
			if v != "inherit" && v != "currentColor" {
				t.Errorf("%s sets %q; text on a generated background must inherit "+
					"that background's own text color", strings.TrimSpace(sel), decl)
			}
		}
		// Dimming has the same effect as the wrong color: it undercuts the
		// contrast ratio the background was picked for.
		if strings.Contains(body, "opacity:") && strings.Contains(sel, "em") {
			t.Errorf("%s dims its text; hierarchy must come from weight, not opacity, "+
				"or the 7:1 guarantee is lost", strings.TrimSpace(sel))
		}
	}
}

// descendantOfColored reports whether a selector targets something nested
// inside an element whose background is a generated color.
func descendantOfColored(selector string) bool {
	for _, sel := range strings.Split(selector, ",") {
		parts := strings.Fields(strings.TrimSpace(sel))
		for i, p := range parts {
			if i == len(parts)-1 {
				break // the subject itself, not a descendant of it
			}
			if strings.Contains(p, ".chip") || strings.Contains(p, ".badge") {
				return true
			}
		}
	}
	return false
}

// mustMatch returns the first capture group, failing the test rather than
// panicking when the pattern does not match -- a break that changes the markup
// should report what it could not find, not an index-out-of-range.
func mustMatch(t *testing.T, body, pattern, what string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(body)
	if m == nil {
		t.Fatalf("could not find %s (pattern %s)", what, pattern)
	}
	return m[1]
}

// TestAttributionIsComplete checks every CC BY source is credited the way that
// license asks: creator, title, a link to the source, and a link to the license.
//
// The obligation is real and becomes enforceable the moment the app is public.
// An earlier footer named the datasets but linked neither the deposits nor the
// license, which is credit rather than attribution.
//
// Verifies: goals.goodDataCitizen, app.attributionComplete
func TestAttributionIsComplete(t *testing.T) {
	_, body := get(t, newTestServer(t), "/?month=all&show=all")
	f := body[strings.Index(body, "<footer"):]

	for _, want := range []string{
		"Tobias",                              // AVONET creator
		"10.6084/m9.figshare.16586228",        // AVONET source
		"Fox",                                 // wingspan creator
		"10.6084/m9.figshare.32089083",        // wingspan source
		"creativecommons.org/licenses/by/4.0", // the license itself
		"AviList",                             // every name on the page comes from it
		"10.2173/avilist.v2025b",              // AviList source
		"GBIF",                                // the occurrence records behind regions and scope
		"10.15468/aomfnb",                     // the eBird Observation Dataset
		"iNaturalist",                         // the other occurrence dataset
	} {
		if !strings.Contains(f, want) {
			t.Errorf("attribution is missing %q", want)
		}
	}
	// The ABA checklist must NOT be credited: decisions.scopeFromRecurrence replaced the one thing
	// it supplied, and crediting a source for nothing is its own kind of
	// false statement -- it tells a reader the page reproduces something it
	// does not, which is what blocked deployment in the first place.
	for _, gone := range []string{"American Birding Association", "ABA Checklist"} {
		if strings.Contains(f, gone) {
			t.Errorf("the footer still credits %q, but nothing on the page comes from it "+
				"since scope was derived (decisions.scopeFromRecurrence)", gone)
		}
	}
	// And the honesty note that the numbers are mostly modeled.
	if !strings.Contains(f, "modeled") {
		t.Error("footer does not disclose that lengths are modeled")
	}
	// The detail view is a shareable URL of its own, so it carries credit too.
	_, detail := get(t, s2(t), "/species/greblu")
	if !strings.Contains(detail, "creativecommons.org/licenses/by/4.0") {
		t.Error("detail view carries no license attribution")
	}
}

func s2(t *testing.T) *server { t.Helper(); return newTestServer(t) }

// TestGBIFDatasetsCitedWithTheirLicenses checks the two occurrence datasets are cited as GBIF's
// terms ask (gbifterms.CiteApiDataByDerivedDataset, gbifterms.PublisherLicencesPrevail): the full
// credits cite each by its publisher, title, DOI as a URL, and "accessed via GBIF.org", and every
// page that shows their output gives each its own license, iNaturalist's being CC BY-NC 4.0, not
// the CC BY 4.0 the footers once claimed for both.
//
// Verifies: app.attributionComplete
func TestGBIFDatasetsCitedWithTheirLicenses(t *testing.T) {
	s := newTestServer(t)
	_, home := get(t, s, "/?month=all&show=all")
	credits := strings.Join(strings.Fields(html.UnescapeString(home[strings.Index(home, "<footer"):])), " ")
	for _, want := range []string{
		"EOD – eBird Observation Dataset", "Cornell Lab of Ornithology", "https://doi.org/10.15468/aomfnb",
		"iNaturalist Research-grade Observations", "iNaturalist contributors", "https://doi.org/10.15468/ab3s5x",
		"accessed via GBIF.org",
	} {
		if !strings.Contains(credits, want) {
			t.Errorf("the full credits do not cite %q", want)
		}
	}
	for _, page := range []string{"/?month=all&show=all", "/species/greblu", "/species/" + undrawnFixture()[0].ID} {
		_, body := get(t, s, page)
		f := html.UnescapeString(body[strings.Index(body, "<footer"):])
		inat := strings.Index(f, "iNaturalist")
		if inat < 0 {
			t.Errorf("%s: the footer does not credit iNaturalist", page)
			continue
		}
		if !strings.Contains(f, "creativecommons.org/licenses/by-nc/4.0") || !strings.Contains(f, "CC BY-NC 4.0") {
			t.Errorf("%s: the footer does not give iNaturalist's license, CC BY-NC 4.0", page)
		}
		if regexp.MustCompile(`iNaturalist[^.]*both[^.]*CC BY 4\.0`).MatchString(regexp.MustCompile(`<[^>]*>`).ReplaceAllString(f, "")) {
			t.Errorf("%s: the footer licenses iNaturalist's records CC BY 4.0", page)
		}
	}
}

// TestNoUnearnedPermissionClaim guards against the page asserting a permission
// the project does not hold.
//
// The ABA checklist is all rights reserved and BirdView has not asked for a
// license yet. A footer reading "used by permission" was written during the
// attribution pass and is simply false; claiming a right you have not been
// granted is worse than claiming none, because it misleads the rights holder's
// own readers.
//
// Delete this test only when a written grant exists and is recorded in
// river/requirements/imports/.
//
// Verifies: goals.goodDataCitizen. Criterion: app.attributionComplete.
func TestNoUnearnedPermissionClaim(t *testing.T) {
	for _, page := range []string{"/?month=all&show=all", "/species/greblu"} {
		_, body := get(t, newTestServer(t), page)
		for _, claim := range []string{"used by permission", "with permission", "licensed from", "under licence", "under license"} {
			if strings.Contains(strings.ToLower(body), claim) {
				t.Errorf("%s claims %q; no such grant exists", page, claim)
			}
		}
	}
}

// neckRow pulls the Neck row's displayed value out of a detail page, so the
// assertion is scoped to that row rather than to the whole document. A bare
// search for a formatted number matches the bill, the tail, or a section header
// just as happily, which is how several checks in this suite previously passed
// without testing anything.
func neckRow(t *testing.T, body string) string {
	t.Helper()
	return mustMatch(t, body, `<th>Neck</th>\s*<td class="v">([^<]+)</td>`, "the Neck row")
}

// TestFoldedNeckRendersAsAnArc asserts product.segmentComposition where the user sees it: a heron's
// neck reaches the page as an SVG arc path, every other bird's as a straight
// line, and the detail view still reports the neck at its full modeled length.
//
// That last part is the requirement's real content. The fold is a change to the
// silhouette only -- if it ever reached the numbers, BirdView would be quietly
// reporting a shorter heron than it measured.
//
// Verifies: app.foldedNeckSameStroke
func TestFoldedNeckRendersAsAnArc(t *testing.T) {
	s := newTestServer(t)
	_, body := get(t, s, "/?month=all&show=all")

	var folded, straight int
	for _, d := range diagrams(t, body) {
		name := mustMatch(t, d, `aria-label="scaled outline of ([^"]+)"`, "the diagram label")
		isArc := strings.Contains(d, `<path class="neck"`)
		isLine := strings.Contains(d, `<line class="neck"`)
		if isArc == isLine {
			t.Errorf("%s: neck is drawn as %d path and %d line elements; want exactly one of each kind",
				name, boolToInt(isArc), boolToInt(isLine))
			continue
		}
		// Great Blue Heron is the fixture's only Ardeidae.
		if want := name == "Great Blue Heron"; isArc != want {
			t.Errorf("%s: neck drawn as an arc = %v, want %v", name, isArc, want)
		}
		if isArc {
			folded++
		} else {
			straight++
		}
	}
	if folded == 0 || straight == 0 {
		t.Fatalf("%d folded and %d straight necks rendered; the fixture must exercise both",
			folded, straight)
	}

	// The metric is untouched: the heron's neck is 200 mm in the fixture, and
	// the detail view must say so rather than the 12.7 cm the S spans.
	_, det := get(t, s, "/species/greblu?units=metric")
	if got := neckRow(t, det); got != "20.0 cm" {
		t.Errorf("detail view reports the neck as %q, want the full modeled 20.0 cm -- the "+
			"fold has leaked out of the drawing and into the data", got)
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestEveryCodeReachesItsSpecies asserts the half of product.ebirdLink about a species' other
// codes: /species/<alias> redirects to the species' own address, query
// kept, for a drawn bird and an undrawn one alike; pin= and bird= take an
// alias and land on the own code; the find box finds a bird by an alias; and a
// code no species has is still a plain 404.
//
// Verifies: app.everyCodeReachesItsSpecies
func TestEveryCodeReachesItsSpecies(t *testing.T) {
	s := newTestServer(t)
	for alias, want := range map[string]string{
		"/species/grbher3?units=metric":   "/species/greblu?units=metric",
		"/species/ectopistes_migratorius": "/species/paspig",
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", alias, nil))
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != want {
			t.Errorf("GET %s = %d to %q; want 301 to %q", alias, rec.Code, rec.Header().Get("Location"), want)
		}
	}
	if code, _ := get(t, s, "/species/nosuchbird1"); code != http.StatusNotFound {
		t.Errorf("an unknown code answers %d, want 404", code)
	}
	for addr, want := range map[string]string{
		"/?pin=grbher3":  "pin=greblu",
		"/?bird=grbher3": "pin=greblu",
	} {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequest("GET", addr, nil))
		if loc := rec.Header().Get("Location"); rec.Code/100 != 3 || !strings.Contains(loc, want) || strings.Contains(loc, "grbher3") {
			t.Errorf("GET %s = %d to %q; want a redirect pinning by the own code (%s)", addr, rec.Code, loc, want)
		}
	}
	if p := nextAt(s, "/?find=grbher3"); len(p.Matches) != 1 || p.Matches[0].ID != "greblu" {
		t.Errorf("find=grbher3 lists %+v; want the heron alone", p.Matches)
	}
}

// TestEbirdLinks asserts product.ebirdLink on both pages that carry it. Every tile whose
// species has an eBird code carries an "eBird" link to exactly
// https://ebird.org/species/<code>, beside the tile's own link rather than
// inside it, named for the bird and eBird, and the species page links there
// in a sentence. A species with no code -- the stilt, with its code removed
// here -- gets no link on either page, and nothing links to iNaturalist's
// taxon pages any more (decisions.ebirdLinkReplacesInaturalist). Neither page carries an image: the link
// is the word, and BirdView copies nothing.
//
// Verifies: app.ebirdLinkOnTilesAndPages
func TestEbirdLinks(t *testing.T) {
	ds := testDataset()
	for i := range ds.Species {
		if ds.Species[i].ID == "blasti" {
			ds.Species[i].SpeciesCode = ""
		}
	}
	s, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	_, body := get(t, s, "/?month=all&show=all")
	link := regexp.MustCompile(`<a class="ebird" href="([^"]*)"[^>]*aria-label="([^"]*)"[^>]*>([^<]*)</a>`)
	for id, name := range map[string]string{"greblu": "Great Blue Heron", "amerob": "American Robin"} {
		seg := tileOf(t, body, id)
		m := link.FindStringSubmatch(seg)
		if m == nil {
			t.Errorf("%s's tile has no eBird link", id)
			continue
		}
		if want := "https://ebird.org/species/" + id; m[1] != want {
			t.Errorf("%s's eBird link goes to %q, want %q", id, m[1], want)
		}
		if m[2] != name+" on eBird" {
			t.Errorf("%s's eBird link is named %q, want %q", id, m[2], name+" on eBird")
		}
		if m[3] != "eBird" {
			t.Errorf("%s's eBird link reads %q, want the word eBird", id, m[3])
		}
		// Beside the tile's link, not in it: anchors cannot nest. The tile
		// holds no other anchor, so its first </a> is its own.
		open := strings.Index(seg, `<a class="tile"`)
		if open < 0 || strings.Index(seg, `class="ebird"`) < open+strings.Index(seg[open:], "</a>") {
			t.Errorf("%s's eBird link is inside the tile's own link", id)
		}

		_, page := get(t, s, "/species/"+id)
		if !strings.Contains(page, `<a href="https://ebird.org/species/`+id+`"`) {
			t.Errorf("/species/%s does not link to its eBird page", id)
		}
		if !strings.Contains(strings.Join(strings.Fields(stripTags(page)), " "), name+" on eBird") {
			t.Errorf("/species/%s's link does not name the bird and eBird", id)
		}
		if strings.Contains(strings.ToLower(page), "<img") {
			t.Errorf("/species/%s carries an image; BirdView links and copies nothing", id)
		}
	}
	stilt := tileOf(t, body, "blasti")
	_, stiltPage := get(t, s, "/species/blasti")
	if !strings.Contains(stiltPage, "Black-necked Stilt") {
		t.Fatal("the stilt's page did not render")
	}
	for where, h := range map[string]string{"tile": stilt, "page": stiltPage} {
		if strings.Contains(h, "ebird.org/species") {
			t.Errorf("the stilt has no eBird code, and its %s still links to eBird", where)
		}
	}
	for _, page := range []string{body, stiltPage} {
		if strings.Contains(page, "inaturalist.org/taxa") {
			t.Error("a page still links to an iNaturalist taxon page")
		}
	}
	if strings.Contains(strings.ToLower(body), "<img") {
		t.Error("the home page carries an image; the eBird link is the word, never a logo")
	}
}

// TestFaviconIsServedLocally asserts the icon is BirdView's own, not a remote
// one (tech.selfContainedServer), and that both pages actually reference it.
//
// No new requirement was needed: tech.selfContainedServer already forbids fetching a subresource
// from another host, and app.noServerNetworkRequest's scan already covers a `<link href>` pointing
// off-host. What that scan cannot see is a favicon that is referenced but not
// served, or served but referenced by nothing -- so this checks the two ends
// match.
//
// Verifies: app.ownRenderableFavicon
func TestFaviconIsServedLocally(t *testing.T) {
	s := newTestServer(t)

	code, body := get(t, s, "/static/favicon.svg")
	if code != http.StatusOK {
		t.Fatalf("favicon returned %d; the pages reference an asset that is not served", code)
	}
	// Parse it, rather than searching for "<svg". The first version of this
	// check looked for that substring and passed against a file XML cannot
	// read: the comment contained a double hyphen, which XML forbids, so every
	// browser would have shown no icon at all. A format assertion that does not
	// run the parser is not a format assertion.
	var probe struct {
		XMLName xml.Name
		ViewBox string `xml:"viewBox,attr"`
	}
	if err := xml.Unmarshal([]byte(body), &probe); err != nil {
		t.Fatalf("favicon is not well-formed XML, so no browser will render it: %v", err)
	}
	if probe.XMLName.Local != "svg" {
		t.Errorf("favicon root element is %q, want svg", probe.XMLName.Local)
	}
	if probe.ViewBox == "" {
		t.Error("favicon has no viewBox, so it will not scale to a 16px tab")
	}
	// The palette check that used to sit here searched for three hardcoded
	// literals, one of which (#5ccbfa) appeared nowhere but the favicon -- so
	// it compared the icon against a copy of itself and could not fail. It is
	// now derived from the stylesheet in web.TestFaviconUsesTheAppPalette
	// (product.oneDiagramVocabulary, app.faviconFromPalette), which lives where both assets are embedded.

	for _, path := range []string{"/?month=all&show=all", "/species/greblu"} {
		_, page := get(t, s, path)
		if !strings.Contains(page, `href="/static/favicon.svg"`) {
			t.Errorf("%s does not reference the favicon", path)
		}
	}

	// A browser that probes /favicon.ico must get a clean 404, not the index
	// page -- the catch-all route makes that worth pinning.
	if code, _ := get(t, s, "/favicon.ico"); code != http.StatusNotFound {
		t.Errorf("/favicon.ico returned %d, want 404", code)
	}
}

// TestCrossbarSplitsAtTheChord asserts product.measuredVersusModeled on the rendered page: a measured
// wingspan draws no dashed segment, a modeled one draws exactly one, flanked by
// two solid segments and marked by two ticks.
//
// Verifies: app.diagramDistinguishesModeled
func TestCrossbarSplitsAtTheChord(t *testing.T) {
	s := newTestServer(t)
	// The outer segments are the chord, drawn in its own color (product.oneDiagramVocabulary); they
	// are solid, as the measured chord is.
	wing := regexp.MustCompile(`<line class="((?:wing|chord)(?: est)?)"`)

	cases := []struct {
		id, name    string
		spanModeled bool
	}{
		{"greblu", "Great Blue Heron", false},
		{"amecro", "American Crow", true},
	}
	for _, c := range cases {
		_, body := get(t, s, "/species/"+c.id)
		var solid, dash int
		for _, m := range wing.FindAllStringSubmatch(body, -1) {
			if strings.Contains(m[1], "est") {
				dash++
			} else {
				solid++
			}
		}
		ticks := strings.Count(body, `class="chordtick"`)
		if c.spanModeled {
			if dash != 1 || solid != 2 {
				t.Errorf("%s: modeled span drew %d solid and %d dashed wing segments, want 2 and 1",
					c.name, solid, dash)
			}
		} else if dash != 0 || solid != 3 {
			// A measured span still splits into three; all three are solid.
			t.Errorf("%s: measured span drew %d solid and %d dashed wing segments, want 3 and 0",
				c.name, solid, dash)
		}
		// Both cases split, so both carry ticks: the split shows where the
		// measurement reaches, which is true whether or not the span is modeled.
		if ticks != 2 {
			t.Errorf("%s: %d chord ticks, want 2", c.name, ticks)
		}
	}
}

// TestBothPagesExplainTheStrokeCode asserts the other half of product.measuredVersusModeled: a visual
// code nobody documents is decoration. The species page explains it under its
// drawing, and the guide the home page links its "stick figures" to explains it
// for the tiles.
//
// Verifies: app.diagramDistinguishesModeled
func TestBothPagesExplainTheStrokeCode(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{"/docs/using", "/species/greblu"} {
		_, body := get(t, s, path)
		low := strings.ToLower(body)
		for _, want := range []string{"solid", "dashed", "tick", "chord"} {
			if !strings.Contains(low, want) {
				t.Errorf("%s does not explain %q; the stroke code is undocumented there", path, want)
			}
		}
	}
}

// metricsOf returns the species page's measurements table rows, label to value.
func metricsOf(t *testing.T, body string) map[string]string {
	t.Helper()
	i := strings.Index(body, `<table class="prov metrics">`)
	if i < 0 {
		t.Fatal("no measurements table on the species page")
	}
	table := body[i:]
	table = table[:strings.Index(table, "</table>")]
	out := map[string]string{}
	for _, m := range regexp.MustCompile(`<th>([^<]+)</th>\s*<td class="v">([^<]+)</td>\s*<td class="k"><span class="tag t-([a-z-]+)">`).FindAllStringSubmatch(table, -1) {
		out[m[1]] = m[2] + "|" + m[3]
	}
	return out
}

// TestDetailTileNamesEverySegment asserts product.labeledDetailDiagram on the rendered page: the
// species page draws the home page's tile, larger, and its measurement lines and mass label
// carry every metric the measurements table reports, with the table's value and a ~ exactly
// where the table says the value is not measured. The names of the bill, the crossbar, and
// the mass take their parts' colors, and the drawing itself holds no text and no leader lines.
//
// Written against the table rather than a list of metric names, so it maintains itself: mass
// was once reported in the table and absent from the drawing for weeks.
//
// Verifies: app.segmentLabelsDontCollide
func TestDetailTileNamesEverySegment(t *testing.T) {
	for _, units := range []string{"metric", "imperial"} {
		body := mustGet(t, newTestServer(t), "/species/greblu?units="+units)
		rows := metricsOf(t, body)
		if len(rows) < 9 {
			t.Fatalf("%s: only %d rows in the measurements table; the fixture cannot show that every metric is named", units, len(rows))
		}
		if n := strings.Count(body, `class="tile big"`); n != 1 {
			t.Fatalf("%s: %d large tiles on the species page, want the one", units, n)
		}
		// What the tile says, name to value and whether it is marked estimated.
		said := map[string]string{}
		for _, m := range regexp.MustCompile(`(?s)<span( class="est")?(?: title="[^"]*")?>(?:<span class="k [^"]*">)?([A-Za-z]+)(?:</span>)? ([^<]+)</span>`).FindAllStringSubmatch(body, -1) {
			said[m[2]] = strings.TrimSpace(m[3]) + "|" + strconv.FormatBool(m[1] != "")
		}
		if m := regexp.MustCompile(`<span class="ml( est)?"[^>]*><span class="k k-mass">Mass</span> ([^<]+)</span>`).FindStringSubmatch(body); m != nil {
			said["Mass"] = m[2] + "|" + strconv.FormatBool(m[1] != "")
		}
		names := map[string]string{"Total length": "Length", "Wing chord": "Chord", "Inner span": "Inner"}
		for label, row := range rows {
			val, kind, _ := strings.Cut(row, "|")
			name := label
			if n, ok := names[label]; ok {
				name = n
			}
			want := val + "|" + strconv.FormatBool(kind != "measured")
			if got, ok := said[name]; !ok {
				t.Errorf("%s: the table reports %s but the tile does not name it", units, label)
			} else if got != want {
				t.Errorf("%s: %s: the tile says %q, the table %q (value|estimated)", units, name, got, want)
			}
		}
	}
	body := mustGet(t, newTestServer(t), "/species/greblu")
	for _, k := range []string{`<span class="k k-bill">Bill</span>`, `<span class="k k-wing">Inner</span>`,
		`<span class="k k-chord">Chord</span>`, `<span class="k k-tail">Tail</span>`, `<span class="k k-mass">Mass</span>`} {
		if !strings.Contains(body, k) {
			t.Errorf("the species page's tile does not key %s to its part's color", k)
		}
	}
	// Wingspan names the whole bar, not one colored part (decisions.innerSpanDerived).
	if strings.Contains(body, `">Wingspan</span>`) {
		t.Error("the species page's tile keys Wingspan to a color; it names the whole bar and is plain text")
	}
	// The full badge, with the family's common name, which the home page's tile leaves to its
	// tooltip (product.tileContents).
	if m := regexp.MustCompile(`(?s)<(?:span|a) class="badge"[^>]*>(.*?)</(?:span|a)>`).FindStringSubmatch(body); m == nil ||
		!strings.Contains(m[1], "<em>Ardeidae family</em>") {
		t.Errorf("the species page's badge is %q; it carries the family's common name", m)
	}
	svg := mustMatch(t, body, `(?s)(<svg class="dia".*?</svg>)`, "the drawing")
	if strings.Contains(svg, "<text") || strings.Contains(body, `class="leader"`) {
		t.Error("the drawing carries labels or leader lines; its measurements are on the tile")
	}
}

// TestDetailTileStatesTotalLength asserts that the species page's Length is the bird's total
// length from the table, never the drawing's height (product.labeledDetailDiagram).
//
// The Great Blue Heron is not an arbitrary fixture. Ardeidae folds its neck
// (decisions.foldedNeckAsS), so its drawn height is 6-9% short of its total length -- which is
// what makes the assertion bite. For an unfolded bird the two agree.
//
// Verifies: app.totalLengthLabeled
func TestDetailTileStatesTotalLength(t *testing.T) {
	body := mustGet(t, newTestServer(t), "/species/greblu?units=metric")
	row, _, _ := strings.Cut(metricsOf(t, body)["Total length"], "|")
	if got := mustMatch(t, body, `>Length ([^<]+)</span>`, "the tile's Length"); got != row {
		t.Errorf("the tile's Length is %q, the table's total length %q", got, row)
	}
	sp := findSpecies(t, "greblu")
	if g := view.Layout(sp, sp.TotalLength.Value, sp.Wingspan.Value, tileBox); !g.NeckFolded {
		t.Fatal("the fixture no longer folds its neck, so this test can no longer " +
			"distinguish the bird's length from the drawing's height; pick another Ardeidae")
	}
}

func keysOf(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// findSpecies returns a fixture species by id, so a test can rebuild the same
// tile the handler built and compare against it rather than against a number
// copied out of a run.
func findSpecies(t *testing.T, id string) *dataset.Species {
	t.Helper()
	ds := testDataset()
	for i := range ds.Species {
		if ds.Species[i].ID == id {
			return &ds.Species[i]
		}
	}
	t.Fatalf("no fixture species %q", id)
	return nil
}

// attrF reads a numeric attribute off a single rendered element.
func attrF(t *testing.T, el, name string) float64 {
	t.Helper()
	m := regexp.MustCompile(name + `="([0-9.-]+)"`).FindStringSubmatch(el)
	if m == nil {
		t.Fatalf("no %s attribute on %s", name, el)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		t.Fatalf("%s=%q: %v", name, m[1], err)
	}
	return v
}

func mustGet(t *testing.T, s *server, path string) string {
	t.Helper()
	code, body := get(t, s, path)
	if code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, code)
	}
	return body
}

// massCubeOf returns the mass square's attributes from a rendered diagram.
func massCubeOf(t *testing.T, body string) (class string, x, y, side float64, ok bool) {
	t.Helper()
	g := regexp.MustCompile(`(?s)<g class="(masscube[^"]*)">.*?</g>`).FindStringSubmatch(body)
	if g == nil {
		return "", 0, 0, 0, false
	}
	m := regexp.MustCompile(
		`(?s)<rect class="mcface" x="([0-9.]+)" y="([0-9.]+)"\s*width="([0-9.]+)"`).
		FindStringSubmatch(g[0])
	if m == nil {
		return "", 0, 0, 0, false
	}
	m = []string{m[0], g[1], m[1], m[2], m[3]}
	f := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
	return m[1], f(m[2]), f(m[3]), f(m[4]), true
}

// TestMassCubeIsWaterToScale asserts the mass square of product.labeledDetailDiagram and decisions.massAsWaterCube.
//
// The square's whole claim is that it is a real volume at the diagram's own
// scale, not a glyph on a scale of its own. So the assertion is arithmetic:
// its side must be the cube root of the mass in grams, converted cm to mm, at
// the diagram's px/mm — derived from the definition of the gram, never read
// off a run.
//
// Verifies: app.massDrawnAsWaterCube
func TestMassCubeIsWaterToScale(t *testing.T) {
	ds := testDataset()

	for i := range ds.Species {
		sp := &ds.Species[i]
		lt := newTile(sp, view.Layout(sp, sp.TotalLength.Value, sp.Wingspan.Value, tileBox), tileBox, units{}, dataset.LocaleNA)

		// One gram of water is one cubic centimeter, so the cube of water
		// weighing massG grams has side cbrt(massG) cm = 10*cbrt(massG) mm.
		want := 10 * math.Cbrt(sp.Mass.Value) * lt.Geom.PxPerMm
		if math.Abs(lt.MassCube.Side-want) > 0.05 {
			t.Errorf("%s: mass square side %.2f px, want %.2f — it must be the cube of water "+
				"that weighs the same, at the diagram's own scale",
				sp.Name(dataset.LocaleNA), lt.MassCube.Side, want)
		}
		// The face's base sits on the floor of the drawing area, at the same
		// place in EVERY diagram. That fixed corner is the whole point of the
		// cube form: the projection grows up and right from it, so two cubes
		// can be compared by eye. A base that moved with the bird would
		// destroy that without changing a single size.
		if base, want := lt.MassCube.Y+lt.MassCube.Side, lt.Box.H-massCubeMargin; math.Abs(base-want) > 0.01 {
			t.Errorf("%s: the cube's face stands at y=%.2f, want %.2f in every diagram",
				sp.Name(dataset.LocaleNA), base, want)
		}
		if lt.MassCube.X != massCubeMargin {
			t.Errorf("%s: the cube's face starts at x=%.2f, want %d in every diagram",
				sp.Name(dataset.LocaleNA), lt.MassCube.X, massCubeMargin)
		}
		// The projection grows up and right, and must stay in the drawing and
		// clear of the bird.
		if topY := lt.MassCube.Y - lt.MassCube.Depth; topY < 0 {
			t.Errorf("%s: the cube's top reaches y=%.1f, above the drawing", sp.Name(dataset.LocaleNA), topY)
		}
		if right := lt.MassCube.X + lt.MassCube.Side + lt.MassCube.Depth; right >= lt.Geom.CX {
			t.Errorf("%s: the cube reaches x=%.1f, past the bird's axis at %.1f",
				sp.Name(dataset.LocaleNA), right, lt.Geom.CX)
		}
		if lt.MassCube.Depth <= 0 {
			t.Errorf("%s: the cube has no depth, so it is a square", sp.Name(dataset.LocaleNA))
		}
		// Its label starts right of the cube and stands on the cube's foot,
		// placed in percent of the drawing so it follows the cube at any width
		// (product.tileContents).
		if l := lt.MassLabel; l == nil {
			t.Errorf("%s: the cube has no mass label", sp.Name(dataset.LocaleNA))
		} else {
			c := lt.MassCube
			if left := l.Left * lt.Box.W / 100; left <= c.X+c.Side+c.Depth {
				t.Errorf("%s: the mass label starts at x=%.1f, inside the cube", sp.Name(dataset.LocaleNA), left)
			}
			if foot := lt.Box.H - l.Bottom*lt.Box.H/100; math.Abs(foot-(c.Y+c.Side)) > 0.01 {
				t.Errorf("%s: the mass label stands at y=%.2f, the cube's foot at %.2f", sp.Name(dataset.LocaleNA), foot, c.Y+c.Side)
			}
		}
		// Measured mass draws solid, near-match dashed (product.measuredVersusModeled).
		if want := sp.Mass.Prov.Kind != dataset.Measured; lt.MassCube.Est != want {
			t.Errorf("%s: mass square Est=%v but provenance is %q",
				sp.Name(dataset.LocaleNA), lt.MassCube.Est, sp.Mass.Prov.Kind)
		}
	}
}

// TestMassCubeIsRenderedAndExplained asserts that the square reaches the page
// and that the page says what it is.
//
// An unexplained shape beside a bird reads as part of the bird, so the key
// naming it is not documentation of the feature — it is the feature.
//
// Verifies: app.massDrawnAsWaterCube
func TestMassCubeIsRenderedAndExplained(t *testing.T) {
	s := newTestServer(t)
	for _, u := range []string{
		"/species/greblu",
	} {
		body := mustGet(t, s, u)
		class, x, _, side, ok := massCubeOf(t, body)
		if !ok {
			t.Errorf("%s: no mass square in the diagram", u)
			continue
		}
		if side <= 0 || x < 0 {
			t.Errorf("%s: mass square has side %.1f at x=%.1f", u, side, x)
		}
		if !strings.Contains(class, "masscube") {
			t.Errorf("%s: mass square class is %q", u, class)
		}
		// Exactly one key per page however many birds, and it names the square.
		if n := strings.Count(body, `class="note diagramkey"`); n != 1 {
			t.Errorf("%s: %d diagram keys, want exactly 1", u, n)
		}
		if !strings.Contains(body, "drawn as water") {
			t.Errorf("%s: the diagram key does not say what the square is, so it reads as "+
				"part of the bird", u)
		}
	}

	// On home page tiles too, since decisions.massCubeOnTiles, each with its mass named beside it
	// and no text inside the drawing.
	_, index := get(t, s, "/?month=all&show=all")
	tiles := tileArea(t, index)
	cubes := strings.Count(tiles, `<g class="masscube`)
	n := strings.Count(tiles, `<a class="tile"`)
	if cubes != n || strings.Count(tiles, `<span class="ml`) != n {
		t.Errorf("%d mass cubes and %d mass labels across %d tiles; every tile should carry one of each",
			cubes, strings.Count(tiles, `<span class="ml`), n)
	}
	for _, svg := range diagrams(t, tiles) {
		if strings.Contains(svg, "<text") {
			t.Error("a home page tile's drawing carries text; its one label is the mass, beside it as page text")
			break
		}
	}
}

// TestNameLocaleTogglesNamesAndNothingElse asserts product.englishNameChoice's central claim: the
// reader picks a vocabulary and the identifiers stay put.
//
// The fixture gives every species a world name that differs from its North
// American one (see worldName), so a toggle that serves the same string both
// ways fails here rather than passing on data that cannot tell them apart.
//
// Verifies: app.nameLocaleToggle
func TestNameLocaleTogglesNamesAndNothingElse(t *testing.T) {
	s := newTestServer(t)
	sp := findSpecies(t, "amerob")
	na, world := sp.Name(dataset.LocaleNA), sp.Name(dataset.LocaleWorld)
	if na == world {
		t.Fatalf("fixture gives %q the same name in both locales; the check cannot bite", na)
	}

	for _, c := range []struct{ query, want, notWant string }{
		{"", na, world},
		{"?names=na", na, world},
		{"?names=world", world, na},
	} {
		_, body := get(t, s, "/species/"+sp.ID+c.query)
		if !strings.Contains(body, c.want) {
			t.Errorf("/species/%s%s omits %q", sp.ID, c.query, c.want)
		}
		if strings.Contains(body, c.notWant) {
			t.Errorf("/species/%s%s shows %q, the other locale's name", sp.ID, c.query, c.notWant)
		}
		// The identifier must not move with the vocabulary. This is the
		// property an alpha code could not have had: it was derived from the
		// English name, so it would have changed with it.
		if !strings.Contains(body, sp.SpeciesCode) {
			t.Errorf("/species/%s%s does not show the code %q", sp.ID, c.query, sp.SpeciesCode)
		}

	}
}

// TestNameFallsBackToWorldWhenNoNorthAmericanName covers the five species with
// no eBird/Clements concept: they must render a bird, not a blank (product.englishNameChoice).
//
// Verifies: app.nameLocaleToggle
func TestNameFallsBackToWorldWhenNoNorthAmericanName(t *testing.T) {
	sp := dataset.Species{
		ID:    "nonam",
		Names: map[dataset.Locale]string{dataset.LocaleWorld: "Only A World Name"},
	}
	for _, loc := range []dataset.Locale{dataset.LocaleNA, dataset.LocaleWorld} {
		if got := sp.Name(loc); got != "Only A World Name" {
			t.Errorf("locale %q: got %q, want the world name as a fallback", loc, got)
		}
	}
}

// box returns one setting on the home page's count line, by its label, so
// a test that counts choices says WHICH setting it means. Handles nested
// <details> (such as Place's collapsed browse disclosure).
func box(t *testing.T, body, label string) string {
	t.Helper()
	open := `<details class="ctl" name="ctl" data-ctl="` + label + `"`
	i := strings.Index(body, open)
	if i < 0 {
		t.Fatalf("no setting %q on the count line", label)
	}
	rest := body[i:]
	depth, pos := 0, 0
	for pos < len(rest) {
		no := strings.Index(rest[pos:], "<details")
		nc := strings.Index(rest[pos:], "</details>")
		if nc < 0 {
			t.Fatalf("setting %q is never closed", label)
		}
		if no >= 0 && no < nc {
			depth++
			pos += no + len("<details")
			continue
		}
		depth--
		if depth == 0 {
			return rest[:pos+nc]
		}
		pos += nc + len("</details>")
	}
	t.Fatalf("setting %q is never closed", label)
	return ""
}

// TestRegionFilter asserts product.regionAndMonthFilter and its composition with family (product.filtersCompose).
//
// Verifies: app.regionFilterBehaves
func TestRegionFilter(t *testing.T) {
	s := newTestServer(t)

	// One region shows what is reported there and excludes the rest.
	_, ca := get(t, s, "/?month=all&show=all&region=USA.5_1")
	// Unescaped: the fixture's names carry apostrophes, which the template
	// writes as &#39; and a raw substring search then misses.
	tiles := html.UnescapeString(tileArea(t, ca))
	for _, want := range []string{"Anna's Hummingbird", "American Robin", "Black-necked Stilt"} {
		if !strings.Contains(tiles, want) {
			t.Errorf("California omits %s", want)
		}
	}
	for _, gone := range []string{"American Crow", "Thick-billed Murre"} {
		if strings.Contains(tiles, gone) {
			t.Errorf("California shows %s, which is not reported there", gone)
		}
	}

	// Absent means everywhere, and on the home page so does explicitly
	// empty: no address can empty the page by filtering (product.nextView).
	_, all := get(t, s, "/?month=all&show=all")
	_, none := get(t, s, "/?month=all&show=all&region=")
	n := strings.Count(tileArea(t, all), "tilewrap")
	if n == 0 {
		t.Fatal("no species with no region parameter")
	}
	if m := strings.Count(tileArea(t, none), "tilewrap"); m != n {
		t.Errorf("an empty region= showed %d species; it must show all %d", m, n)
	}

	// Composition: region and family narrow together, and an empty
	// intersection names both filters rather than blaming one.
	_, both := get(t, s, "/?month=all&show=all&region=USA.5_1&family=Corvidae")
	if n := strings.Count(tileArea(t, both), "tilewrap"); n != 0 {
		t.Errorf("California plus Corvidae showed %d species; the crow is not in California", n)
	}
	if !strings.Contains(both, "No birds match") {
		t.Error("an empty intersection does not report a failed match")
	}
	for _, want := range []string{"Place", "California", "Family", "Corvidae"} {
		if !strings.Contains(both, want) {
			t.Errorf("the empty state does not name %q", want)
		}
	}

	// A seabird appears under its ocean as well as the coast it is seen from.
	_, sea := get(t, s, "/?month=all&show=all&region=MRGID:1908")
	if !strings.Contains(html.UnescapeString(tileArea(t, sea)), "Thick-billed Murre") {
		t.Error("the Pacific shows no murre; a pelagic species has nowhere else to be")
	}
	_, ak := get(t, s, "/?month=all&show=all&region=USA.2_1")
	if !strings.Contains(html.UnescapeString(tileArea(t, ak)), "Thick-billed Murre") {
		t.Error("Alaska omits the murre, which is seen from shore there as well as at sea")
	}
}

// TestRegionURLsCarryDataCodes checks what the reader actually gets: land regions linked by
// their GADM codes, seas by their prefixed Marine Regions IDs, and every older value redirected
// to the current one (decisions.regionCodesFromData, decisions.worldwideSeasAndMarineRegions).
//
// Verifies: app.regionUrlRoundTrips
func TestRegionURLsCarryDataCodes(t *testing.T) {
	s := newTestServer(t)
	_, body := get(t, s, "/?month=all&show=all")
	sel := html.UnescapeString(box(t, body, "Place"))
	for _, want := range []string{"region=USA.5_1", "region=CAN.2_1", "region=UMI.4_1", "region=MRGID%3A4288"} {
		if !strings.Contains(sel, want) {
			t.Errorf("no link carries %q", want)
		}
	}
	for _, old := range []string{"region=CA&", "region=CA\"", "region=JohnstonAtoll", "region=BC", "region=GulfOfMexico"} {
		if strings.Contains(sel, old) {
			t.Errorf("a link still carries the retired %q", old)
		}
	}

	// A region is named, with its postal code as the tooltip where it has
	// one; an uncoded one is named alone.
	if !strings.Contains(sel, `title="CA">California</a>`) {
		t.Error("California's choice does not carry its postal code")
	}
	for _, uncoded := range []string{"Johnston Atoll", "Gulf of Mexico", "North Pacific Ocean"} {
		if !strings.Contains(sel, ">"+uncoded+"</a>") {
			t.Errorf("%q does not render as a plain choice", uncoded)
		}
	}

	// Old values redirect permanently to the current ones, everything else kept.
	for from, to := range map[string]string{
		"/?region=CA&by=mass":                        "/?by=mass&region=USA.5_1",
		"/?region=JohnstonAtoll&region=GulfOfMexico": "/?region=UMI.4_1&region=MRGID%3A4288",
		"/?month=May&region=NY&region=USA.10_1":      "/?month=May&region=USA.33_1&region=USA.10_1",
		"/?region=NorthAtlantic":                     "/?region=MRGID%3A1912",
		"/?region=CentralPacific":                    "/?region=MRGID%3A1908",
		"/?region=ArcticOcean":                       "/?region=MRGID%3A1906",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, from, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("GET %s = %d to %q, want 301 to %s", from, w.Code, w.Header().Get("Location"), to)
		}
	}
	if code, _ := get(t, s, "/?region=USA.5_1&region=MRGID:4288"); code != http.StatusOK {
		t.Errorf("current values answer %d, want 200", code)
	}
}

// TestTileCarriesExactlyOneBadge pins product.tileContents's count. The family is the one
// grouping a tile names; the birder group, the order, and any grouping added
// later are navigation and stay in the controls.
//
// A count rather than a list of forbidden badges, because a list invites one
// more entry — and because every tile is one height, so a second badge costs
// a line on all of them (app.tileHeaderNeverWraps).
//
// Verifies: app.familyGroupingComplete
func TestTileCarriesExactlyOneBadge(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{"/?month=all&show=all", "/species/greblu"} {
		code, body := get(t, s, path)
		if code != http.StatusOK {
			t.Fatalf("%s: HTTP %d", path, code)
		}
		badges := strings.Count(body, `class="badge"`)
		if badges == 0 {
			t.Errorf("%s: no family badge at all", path)
			continue
		}
		// One badge per bird shown. On the index that is one per tile; on
		// the detail and compare pages it is one per species panel.
		var want int
		switch path {
		case "/?month=all&show=all":
			want = strings.Count(body, `<a class="tile" href=`)
		case "/species/greblu":
			want = 1
		default:
			want = 2
		}
		if badges != want {
			t.Errorf("%s: %d birds shown but %d badges; product.tileContents allows the family badge and "+
				"no other, so a grouping has leaked onto the tile", path, want, badges)
		}
	}
}

// TestDetailListsEveryCategoryWithItsOrigin asserts product.categoryProvenance: the detail page
// names every group the bird is sorted into and says who decided.
//
// Verifies: app.categoryOriginShown
func TestDetailListsEveryCategoryWithItsOrigin(t *testing.T) {
	s := newTestServer(t)
	// The robin, which has regions. The heron is deliberately in none, and
	// is checked below as its own case.
	body := mustGet(t, s, "/species/amerob")

	tbl := mustMatch(t, body, `(?s)<table class="prov cats">(.*?)</table>`, "the category table")
	rows := regexp.MustCompile(
		`(?s)<th>([^<]*)</th>\s*<td class="v">(.*?)</td>.*?t-([a-z]+)">[^<]*</span></td>\s*<td class="d">(.*?)</td>`).
		FindAllStringSubmatch(tbl, -1)
	if len(rows) < 4 {
		t.Fatalf("only %d category rows; want at least family, order, habitat, and diet", len(rows))
	}

	labels := map[string]bool{}
	for _, r := range rows {
		label := strings.TrimSpace(html.UnescapeString(r[1]))
		origin, detail := r[3], strings.TrimSpace(stripTags(r[4]))
		labels[strings.Fields(label + " ")[0]] = true

		switch origin {
		case "published":
			if detail == "" {
				t.Errorf("%s: published but names no source", label)
			}
		case "derived", "birdview":
			if detail == "" {
				t.Errorf("%s: %s but states no rule or reason", label, origin)
			}
		default:
			t.Errorf("%s: origin %q — an unmarked category is an opinion presented "+
				"as a finding (product.categoryProvenance)", label, origin)
		}
	}
	for _, want := range []string{"Family", "Order", "Habitat", "Diet", "Regions"} {
		if !labels[want] {
			t.Errorf("the category table omits %q", want)
		}
	}

	// Regions are ONE row carrying every region, not a row apiece: they
	// share a single rule, and repeating it per region would bury the
	// habitat rows where BirdView differs from AVONET.
	if n := strings.Count(tbl, `>Regions`); n != 1 {
		t.Errorf("%d region rows; the regions share one provenance and take one row", n)
	}
	regionRow := mustMatch(t, tbl, `(?s)<th>(Regions[^<]*)</th>\s*<td class="v">(.*?)</td>`,
		"the regions row")
	if len(strings.Fields(regionRow)) < 2 {
		t.Error("the regions row lists no regions")
	}

	// A bird in no region gets no Regions row at all, rather than an empty
	// one claiming it was placed nowhere by a rule. Six species are at sea
	// where no land polygon reaches (product.regionAndMonthFilter), and the fixture heron stands
	// for them.
	heron := mustMatch(t, mustGet(t, s, "/species/greblu"),
		`(?s)<table class="prov cats">(.*?)</table>`, "the heron's category table")
	if strings.Contains(heron, ">Regions") {
		t.Error("a bird in no region still shows a Regions row")
	}
	if !strings.Contains(heron, ">Habitat") {
		t.Error("the heron lost its other categories along with its regions")
	}

	// Every doc a provenance cites must be one this server serves, **and
	// the section it names must exist**. A link to the right document and
	// the wrong anchor resolves with a 200 and lands the reader nowhere
	// near the explanation, which is how the regions row came to cite a
	// document that said nothing about regions.
	for _, m := range regexp.MustCompile(`href="(/docs/[^"#]+)(#[^"]*)?"`).
		FindAllStringSubmatch(body, -1) {
		code, doc := get(t, s, m[1])
		if code != http.StatusOK {
			t.Errorf("provenance cites %s, which the server answers with %d", m[1], code)
			continue
		}
		if m[2] == "" {
			continue
		}
		if anchor := `id="` + strings.TrimPrefix(m[2], "#") + `"`; !strings.Contains(doc, anchor) {
			t.Errorf("provenance cites %s%s, and %s has no such section",
				m[1], m[2], m[1])
		}
	}
}

// stripTags removes markup so a cell's text can be compared.
func stripTags(s string) string {
	return html.UnescapeString(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(s, ""))
}

// TestServedDocumentsHaveNoBrokenLinks walks every document BirdView serves
// and fetches every internal link in it.
//
// The bug it was written for: the guides link to the spec as
// `../river/requirements/local/product/`, correct in a repository checkout and a 404 in a
// browser. Nothing noticed, because app.categoryOriginShown only checks the `/docs/` links
// on a species page, and these are links between documents.
//
// **Relative links are resolved the way a browser resolves them**, against
// the page they sit on. The first version followed only links beginning
// with "/", so an unrewritten repository link -- the founding bug -- was
// skipped rather than fetched, and the test passed over 53 of them when the
// bundle moved from spec/ to river/.
//
// Verifies: app.categoryOriginShown
func TestServedDocumentsHaveNoBrokenLinks(t *testing.T) {
	s := newTestServer(t)
	seen := map[string]bool{}
	repoLinks := 0
	var visit func(path string)
	visit = func(path string) {
		if seen[path] {
			return
		}
		seen[path] = true
		code, body := get(t, s, path)
		if code != http.StatusOK {
			t.Errorf("%s answers %d", path, code)
			return
		}
		base, err := url.Parse(path)
		if err != nil {
			t.Fatalf("visiting unparsable path %q: %v", path, err)
		}
		for _, m := range regexp.MustCompile(`href="([^"]*)"`).FindAllStringSubmatch(body, -1) {
			ref, err := url.Parse(html.UnescapeString(m[1]))
			if err != nil {
				continue
			}
			// A link into the published repository must name a file that
			// exists in this checkout, or it is a 404 waiting for publication.
			if rest, ok := strings.CutPrefix(ref.String(), repository+"/"); ok {
				if rest == "issues" || strings.HasPrefix(rest, "issues/") {
					continue // the issue tracker: under the repository's address, not a file in it
				}
				repoLinks++
				parts := strings.SplitN(rest, "/", 3) // blob|tree, main, path
				if len(parts) != 3 {
					t.Errorf("%s links to %s, which names no path in the repository", path, ref)
					continue
				}
				file := strings.SplitN(parts[2], "#", 2)[0]
				if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(file))); err != nil {
					t.Errorf("%s links to %s, but %s does not exist in the repository", path, ref, file)
				}
				continue
			}
			if ref.Scheme != "" || ref.Host != "" {
				continue // external, and not ours to check
			}
			href := base.ResolveReference(ref).Path
			if href == path && ref.Path == "" {
				continue // a fragment within the page
			}
			if href == "" || strings.HasPrefix(href, "/static/") {
				continue
			}
			// Every link must resolve; document links are then followed.
			if c, _ := get(t, s, href); c != http.StatusOK {
				t.Errorf("%s links to %s, which answers %d", path, href, c)
				continue
			}
			if strings.HasPrefix(href, "/docs") {
				visit(href)
			}
		}
	}
	visit("/docs/")
	if len(seen) < 4 {
		t.Errorf("only walked %d documents; the index is not listing the set", len(seen))
	}
	if repoLinks == 0 {
		t.Error("no guide links into the repository, so the existence check proved nothing")
	}
}

// TestVendoredTermsAreNotServed is a licensing check, not a routing one.
//
// river/requirements/imported/ and third_party/ hold other people's terms — the ABA
// checklist's, Wiley's, iNaturalist's — kept for hashing and provenance.
// The iNaturalist pages moved to third_party/ for the Apache 2.0 release,
// so both trees are probed: a check that only knew the old home would go on
// passing after the files it guards had moved somewhere it never looks.
// They are quoted for a record, not ours to republish, so no path may serve
// them (tech.fetchRestrictedInputs). Since decisions.requirementsNotServed nothing under river/ is embedded at all; the
// probes stay, so that serving the requirements again cannot quietly bring
// the vendored terms back with them.
//
// Verifies: app.categoryOriginShown
func TestVendoredTermsAreNotServed(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{
		"/spec/sources/aba", "/spec/sources/wiley", "/spec/sources/inat-terms",
		"/third_party", "/third_party/inatterms/terms.html",
		"/third_party/avonet/LICENSE",
		"/spec", "/spec/product", "/spec/check", "/docs/../README", "/spec/../README",
	} {
		if code, _ := get(t, s, path); code == http.StatusOK {
			t.Errorf("%s is served; vendored terms and non-documents must not be", path)
		}
	}
}

// TestDocumentTitlesAreHeadings pins the title rule: a document is listed
// and titled by its first top-level heading, not by its first line.
//
// The case that forced it was the requirements' process.md, which opened
// with an HTML comment and was listed in the index as "<!--". The
// requirements are no longer served (decisions.requirementsNotServed); the rule stands for the guides.
//
// Verifies: app.categoryOriginShown
func TestDocumentTitlesAreHeadings(t *testing.T) {
	s := newTestServer(t)
	for _, set := range []string{"/docs"} {
		body := mustGet(t, s, set)
		for _, m := range regexp.MustCompile(`<li><a href="[^"]*">([^<]*)</a>`).
			FindAllStringSubmatch(body, -1) {
			title := html.UnescapeString(m[1])
			if strings.ContainsAny(title, "<>") || strings.TrimSpace(title) == "" {
				t.Errorf("%s lists a document titled %q; a title is a heading, "+
					"not whatever is on line one", set, title)
			}
		}
	}
}

// TestAddedListsEveryUnpublishedAssignment checks the one page that answers
// "what has this project decided on its own account".
//
// The detail pages answer it bird by bird, which is a different question.
// Somebody auditing BirdView wants the whole of it at once, and a claim
// that is only discoverable one species at a time is not really disclosed.
//
// Verifies: app.categoryOriginShown
func TestAddedListsEveryUnpublishedAssignment(t *testing.T) {
	s := newTestServer(t)
	body := mustGet(t, s, "/added")

	rows := regexp.MustCompile(`<tr>\s*<td>(Habitat|Diet)</td>`).FindAllString(body, -1)

	// Count what the dataset actually carries, and insist the page shows
	// all of it: a page that quietly lists a subset is worse than none.
	want := 0
	for i := range s.ds.Species {
		sp := &s.ds.Species[i]
		for _, a := range append(append([]dataset.Assignment{}, sp.Habitats...), sp.Niches...) {
			if a.Origin != dataset.Published {
				want++
			}
		}
	}
	if want == 0 {
		t.Fatal("the fixture has no unpublished assignment; this proves nothing")
	}
	if len(rows) != want {
		t.Errorf("the page lists %d assignments, the dataset has %d that are not published",
			len(rows), want)
	}
	// Published ones are excluded: they are AVONET's and there are 1,678.
	if strings.Contains(body, "<code>published</code>") {
		t.Error("the page lists published assignments, which are not BirdView's to claim")
	}
	// Every row says who and why.
	for _, m := range regexp.MustCompile(
		`<td><code>(\w+)</code></td>\s*<td>([^<]*)</td>`).FindAllStringSubmatch(body, -1) {
		if m[1] != "derived" && m[1] != "birdview" {
			t.Errorf("row origin %q is neither derived nor birdview", m[1])
		}
		if strings.TrimSpace(m[2]) == "" {
			t.Errorf("a %s row gives no reason", m[1])
		}
	}
	// Separate sections and top ToC links for birdview, derived, and errata.
	for _, want := range []string{`href="#birdview"`, `href="#derived"`, `href="#errata"`, `id="birdview"`, `id="derived"`, `id="errata"`} {
		if !strings.Contains(body, want) {
			t.Errorf("/added missing %s", want)
		}
	}
}

// realDataset loads the compiled dataset, or skips. Tests make no network
// request and the dataset is not committed (tech.datasetNeverCommitted), so a check over the real
// data is a check that runs when the data is there.
func realDataset(t *testing.T) *dataset.Dataset {
	t.Helper()
	ds, err := load(filepath.Join("..", "..", "web", "data", "species.json"))
	if err != nil {
		t.Skipf("no compiled dataset; run birdview-ingest first (%v)", err)
	}
	return ds
}

// The tile cube must never reach the crossbar, over every species at every scale the site draws it
// at: its own, when it is alone on the page or on its species page and fills its tile, which is the
// tightest case; and the whole set's, when every bird is shown.
//
// app.massDrawnAsWaterCube recorded this as "0 overlaps in 841" in prose. It is a geometric
// invariant over the real dataset, and prose cannot be run: decisions.trunkExponentCalibrated moved
// every length in the project and nothing failed, because nothing checked.
// It was caught by reading. This is that sentence turned into a test.
//
// It asserts a CLEARANCE rather than a boolean overlap, and reports the
// tightest case. A yes/no check turned out to be a poor guard: the cube sits
// bottom-left and the crossbar crosses the upper middle, so the two
// conditions are ANDed and the vertical separation dominates. Floating the
// cube to the top of the tile, sliding it 120px right, tripling the
// projection depth and scaling the whole cube by 1.6 all leave it clear.
// Only the margin moves under those, which is exactly what a regression
// needs to see.
//
// The floor asserted is zero, taken from the requirement -- the cube must
// not reach the crossbar -- and not a figure read off a run. The measured
// minimum is logged instead of asserted, so a change that halves it is
// visible without pinning today's number as a rule.
//
// Watched fail: sizing the side on raw mass instead of its cube root --
// app.massDrawnAsWaterCube's own mutation for the arithmetic -- overlaps on 785 of 839 species
// by length, 730 by wingspan, and 790 by mass.
//
// Verifies: app.massDrawnAsWaterCube
func TestTileCubeNeverReachesTheCrossbar(t *testing.T) {
	ds := realDataset(t)
	all := make([]*dataset.Species, 0, len(ds.Species))
	for i := range ds.Species {
		all = append(all, &ds.Species[i])
	}

	setLen, setSpan := view.Reference(all)
	for _, scale := range []string{"own", "whole set"} {
		checked, overlaps := 0, 0
		minClear, tightest, worst := math.Inf(1), "", ""
		for _, sp := range all {
			refLen, refSpan := sp.TotalLength.Value, sp.Wingspan.Value
			if scale == "whole set" {
				refLen, refSpan = setLen, setSpan
			}
			g := view.Layout(sp, refLen, refSpan, tileBox)
			c := newMassCube(sp, tileBox.H, g.PxPerMm)
			if c.Side <= 0 {
				continue // no mass, no cube
			}
			checked++
			// The crossbar is a horizontal line at YShoulder running CX +/- CrossbarHalfWidth.
			// The cube is its front face plus the projection to the right. They are clear if the
			// bar passes above the cube, or begins to its right; the clearance is whichever
			// separation is larger.
			vertical := c.Y - g.YShoulder
			horizontal := (g.CX - g.CrossbarHalfWidth) - (c.X + c.Side + c.Depth)
			clear := math.Max(vertical, horizontal)
			if clear < minClear {
				minClear, tightest = clear, sp.ScientificName
			}
			if clear <= 0 {
				overlaps++
				if worst == "" {
					worst = fmt.Sprintf("%s: cube x[%.1f,%.1f] y[%.1f,%.1f], crossbar y=%.1f from x=%.1f",
						sp.ScientificName, c.X, c.X+c.Side+c.Depth, c.Y, c.Y+c.Side,
						g.YShoulder, g.CX-g.CrossbarHalfWidth)
				}
			}
		}
		if checked == 0 {
			t.Fatalf("scale=%s: no cubes checked; the test proves nothing", scale)
		}
		if overlaps > 0 {
			t.Errorf("scale=%s: the cube reaches the crossbar on %d of %d species. %s",
				scale, overlaps, checked, worst)
		}
		t.Logf("scale=%-9s %d species, tightest clearance %.1fpx (%s)", scale, checked, minClear, tightest)
	}
}

// Each bird's mass uses its own natural unit (< 16 oz in oz, >= 16 oz in lb;
// < 1,000 g in g, >= 1,000 g in kg) regardless of what else is on screen
// (decisions.perBirdMassUnit).
//
// Expected values are computed from the definition -- 1 oz = 28.349523125 g,
// 16 oz = 1 lb -- not read off a run.
//
// Verifies: app.massInOneUnit
func TestPerBirdMassUnit(t *testing.T) {
	const sparrow, mallard, swan = 27.0, 1082.0, 10886.0 // g

	uImp := unitsFor(false, swan, sparrow)
	if got, want := uImp.format(sparrow, view.ByMass), "0.95 oz"; got != want {
		t.Errorf("sparrow imperial: got %q, want %q", got, want)
	}
	if got, want := uImp.format(mallard, view.ByMass), "2.4 lb"; got != want {
		t.Errorf("mallard imperial: got %q, want %q", got, want)
	}
	if got, want := uImp.format(swan, view.ByMass), "24.0 lb"; got != want {
		t.Errorf("swan imperial: got %q, want %q", got, want)
	}

	uMet := unitsFor(true, swan, sparrow)
	if got, want := uMet.format(sparrow, view.ByMass), "27 g"; got != want {
		t.Errorf("sparrow metric: got %q, want %q", got, want)
	}
	if got, want := uMet.format(mallard, view.ByMass), "1.08 kg"; got != want {
		t.Errorf("mallard metric: got %q, want %q", got, want)
	}
	if got, want := uMet.format(swan, view.ByMass), "10.89 kg"; got != want {
		t.Errorf("swan metric: got %q, want %q", got, want)
	}
}

// A bird's formatted mass stays identical across the home page, pinned views,
// overlay mode, and its species page, regardless of what other birds are shown
// alongside it (decisions.perBirdMassUnit, #32).
//
// Verifies: app.massInOneUnit
func TestMassUnitConsistentAcrossPages(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	mallard := srv.byID["mallar3"]
	if mallard == nil {
		t.Fatal("real dataset missing mallar3")
	}
	for _, metric := range []bool{false, true} {
		want := unitsFor(metric).format(mallard.Mass.Value, view.ByMass)
		unitQ := ""
		if metric {
			unitQ = "&units=metric"
		}
		for _, url := range []string{
			"/?month=all&show=all" + unitQ,
			"/?show=pinned&pin=mallar3&pin=houspa" + unitQ,
			"/?show=overlay&pin=mallar3&pin=houspa" + unitQ,
			"/species/mallar3" + strings.Replace(unitQ, "&", "?", 1),
		} {
			_, body := get(t, srv, url)
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing Mallard mass %q", url, want)
			}
		}
	}
}

// A near-match is a measurement, of the wrong bird. The tile must say that
// rather than call it an estimate.
//
// All three footer cells used to carry title="estimated" for anything not
// measured, which is false for a near-match and contradicted the stroke
// beside it: product.measuredVersusModeled draws near-match SOLID precisely because callipers
// touched a real bird. It also told the reader nothing they could act on --
// the Chihuahuan Meadowlark and the Eastern Meadowlark render identical
// length, wingspan, and mass, and the only thing on the index distinguishing
// them was one tilde labeled with the wrong reason.
//
// Watched fail: returning "estimated" from provenanceTip for NearMatch
// reports the donor missing.
//
// Verifies: app.unitToggleSwitches
func TestNearMatchTooltipNamesTheDonor(t *testing.T) {
	near := dataset.Provenance{Kind: dataset.NearMatch, SourceTaxon: "Sturnella magna"}
	got := provenanceTip(near, "Sturnella neglecta")
	if !strings.Contains(got, "Sturnella magna") {
		t.Errorf("near-match tooltip = %q, want it to name the donor: two tiles showing "+
			"an identical mass are not a coincidence when one borrowed it", got)
	}
	if strings.HasPrefix(got, "estimated") {
		t.Errorf("near-match tooltip = %q, but a near-match is measured, with callipers, "+
			"on a sibling taxon (product.measuredVersusModeled draws it solid for that reason)", got)
	}
	// A modeled value is still an estimate, and still says so.
	mod := dataset.Provenance{Kind: dataset.Modeled, Model: "cranium modeled as 7.5 x mass^(1/3)"}
	if m := provenanceTip(mod, ""); !strings.HasPrefix(m, "estimated") {
		t.Errorf("modeled tooltip = %q, want it to lead with estimated", m)
	}
	// A near-match with no donor recorded must not claim one.
	if m := provenanceTip(dataset.Provenance{Kind: dataset.NearMatch}, ""); strings.Contains(m, "Sturnella") {
		t.Errorf("a near-match with no source taxon invented one: %q", m)
	}
}

// Every `#fragment` a page cites must resolve to a heading in the document
// it points at.
//
// TestServedDocumentsHaveNoBrokenLinks walks document links but drops the
// fragment first -- "fragments are within the page" -- so it checks that
// /docs/data exists and never that #commonest does. Nothing else looked
// either. The provenance rows on a detail page cite by anchor precisely so
// a reader lands on the rule and not the top of a 300-line document, and a
// citation that silently lands at the top is the failure that makes the
// anchor pointless.
//
// Caught for real: this test was written after adding a row citing
// /docs/data#commonest, with no such heading in the file, and the whole
// suite stayed green.
//
// Watched fail: renaming the "Commonest" heading in docs/data.md to
// anything else reports the dangling citation.
//
// Verifies: app.categoryOriginShown
func TestCitedAnchorsResolve(t *testing.T) {
	s := newTestServer(t)

	// The ids goldmark actually emitted, per served document.
	ids := map[string]map[string]bool{}
	headingID := regexp.MustCompile(`<h[1-6][^>]*\bid="([^"]+)"`)
	for _, set := range []string{"/docs/"} {
		index := mustGet(t, s, set)
		for _, m := range regexp.MustCompile(`href="(`+set+`[^"#]+)"`).
			FindAllStringSubmatch(index, -1) {
			doc := m[1]
			if ids[doc] != nil {
				continue
			}
			ids[doc] = map[string]bool{}
			for _, h := range headingID.FindAllStringSubmatch(mustGet(t, s, doc), -1) {
				ids[doc][h[1]] = true
			}
		}
	}
	if len(ids) < 4 {
		t.Fatalf("only found %d served documents; the index is not listing the set", len(ids))
	}
	var withIDs int
	for _, set := range ids {
		if len(set) > 0 {
			withIDs++
		}
	}
	if withIDs == 0 {
		t.Fatal("no document emitted a heading id, so every citation would pass vacuously")
	}

	// Every anchored citation anywhere on the site.
	cite := regexp.MustCompile(`href="(/docs/[^"#]+)#([^"]+)"`)
	checked := 0
	for _, page := range []string{"/?month=all&show=all", "/species/greblu", "/species/amerob", "/added",
		"/docs/", "/docs/data", "/docs/using", "/excluded"} {
		body := mustGet(t, s, page)
		for _, m := range cite.FindAllStringSubmatch(body, -1) {
			doc, frag := m[1], m[2]
			known, ok := ids[doc]
			if !ok {
				t.Errorf("%s cites %s#%s, but %s is not a served document", page, doc, frag, doc)
				continue
			}
			checked++
			if !known[frag] {
				t.Errorf("%s cites %s#%s, and %s has no such heading; the reader lands "+
					"at the top of the document instead of on the rule", page, doc, frag, doc)
			}
		}
	}
	if checked == 0 {
		t.Error("no anchored citations found; this test is checking nothing")
	}
}

// The share on a tile is the share of what the regions ON SCREEN record,
// and it must move when the selection moves.
//
// This replaced a fixed "commonest in Yukon" line, which answered a
// question a filtered index does not pose: narrow to Arizona and be told
// about Yukon. The figure is now a ratio of two sums over the selection,
// which is also why nothing is precomputed -- sums compose, so 69 regions
// do not imply 2^69 subaggregates.
//
// Watched fail: ignoring opt.Regions in shareOf and always summing every
// region makes the one-region and all-region shares identical.
//
// Verifies: app.commonestShareIsShare
func TestTileShareFollowsTheRegionFilter(t *testing.T) {
	s := newTestServer(t)

	// The fixture robin: 73,005 records in Ontario of 1,817,968 there.
	oneIn := func(path, bird string) string {
		_, body := get(t, s, path)
		i := strings.Index(body, ">"+bird)
		if i < 0 {
			t.Fatalf("%s: %s is not on the page", path, bird)
		}
		seg := body[i:]
		if j := strings.Index(seg, "</div></a>"); j > 0 {
			seg = seg[:j]
		}
		m := regexp.MustCompile(`<b>1 in ([\d,]+)</b>`).FindStringSubmatch(seg)
		if m == nil {
			t.Fatalf("%s: no share on %s's tile", path, bird)
		}
		return m[1]
	}

	all := oneIn("/?month=all&show=all", "American Robin")
	ontario := oneIn("/?month=all&show=all&region=CAN.9_1", "American Robin")
	if all == ontario {
		t.Errorf("the robin's figure is %q both with all regions and in Ontario "+
			"alone; the figure is not following the filter", all)
	}
	// Ontario is where the fixture robin is densest, so narrowing to it must
	// make the bird a LARGER share -- a smaller "1 in N".
	a, o := atoiComma(t, all), atoiComma(t, ontario)
	if o >= a {
		t.Errorf("robin is 1 in %d across everything and 1 in %d in Ontario alone; "+
			"narrowing to where it is densest must raise its share", a, o)
	}
}

// TestTheUnitSaysSpeciesAndNotBird asserts the noun the "1 in N" figure is
// counted in, on the tile and in the tooltip that explains it.
//
// The denominator counts species on checklists and deliberately ignores how
// many individuals each one saw -- twelve sparrows is one, and so is a flock
// of fifty thousand Snow Geese. "bird observations" named the one quantity
// the figure is NOT, so a reader taking 1 in 32 to mean one bird in
// thirty-two misread nothing except the unit, and the unit was the only
// thing that could have told them (product.shareOfRecords).
//
// It reads the tile's own cell rather than searching the page: the word
// appears in the docs and the help text too, so a whole-page search would
// pass with the figure missing from every tile, which is the shape of a
// check that tests nothing.
//
// Watched fail: see app.figureSaysWhatItCounts.
//
// Verifies: app.figureSaysWhatItCounts
func TestTheUnitSaysSpeciesAndNotBird(t *testing.T) {
	s := newTestServer(t)
	_, body := get(t, s, "/?month=all&show=all")
	i := strings.Index(body, ">American Robin")
	if i < 0 {
		t.Fatal("the robin is not on the index")
	}
	seg := body[i:]
	if j := strings.Index(seg, "</div></a>"); j > 0 {
		seg = seg[:j]
	}
	// The figure and its unit have to be in the same cell, or this asserts
	// that the words appear somewhere near a bird's name.
	unit := regexp.MustCompile(`<b>1 in [\d,]+</b>\s*([a-z ]*observations)`).FindStringSubmatch(seg)
	if unit == nil {
		t.Fatalf("no \"1 in N <unit> observations\" on the robin's tile: %q", seg)
	}
	if got := strings.TrimSpace(unit[1]); got != "species observations" {
		t.Errorf("the tile counts in %q, want \"species observations\": the denominator "+
			"is species on checklists, and naming it in birds asserts the individual "+
			"count the figure deliberately does not read", got)
	}

	// And the tooltip that spells the figure out agrees with the cell. Two
	// nouns for one quantity is worse than the wrong one used consistently.
	ds := realDataset(t)
	var sp *dataset.Species
	for i := range ds.Species {
		if len(ds.Species[i].Regions) > 0 {
			sp = &ds.Species[i]
			break
		}
	}
	if sp == nil {
		t.Fatal("no species has a region")
	}
	cell := shareOf(sp, ds, options{})
	if cell == nil {
		t.Fatal("no share cell for a species with regions")
	}
	if !strings.Contains(cell.Title, "species observations") {
		t.Errorf("the tooltip reads %q, which does not count in species observations "+
			"as the cell beside it does", cell.Title)
	}
	if strings.Contains(cell.Title, "bird observations") {
		t.Errorf("the tooltip still counts in bird observations: %q", cell.Title)
	}
}

func atoiComma(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.ReplaceAll(s, ",", ""))
	if err != nil {
		t.Fatalf("not a number: %q", s)
	}
	return n
}

// No page BirdView serves may publish a personal address, in any of the
// forms that reach a reader (product.noPersonalAddress).
//
// "birdview at ajmani dot net" was in the header for the project's whole
// life. The obfuscation is the tell: it was written that way because a
// plain mailto on a public page is a harvested mailbox, which is an
// argument against publishing the address rather than for spelling it
// oddly. Feedback belongs on a tracker, and the owner's personal mail is
// not the project's contact point.
//
// The spaced-out form is why this matches on the DOMAIN rather than on an
// `@`: "ajmani dot net" contains no at-sign and a check for one would have
// passed over the thing it exists to catch.
//
// Watched fail: putting the old sentence back in the header reports it on
// every page that renders the header.
//
// Verifies: app.noContactAddressPublished
func TestNoPersonalAddressIsPublished(t *testing.T) {
	s := newTestServer(t)
	pages := []string{"/?month=all&show=all", "/species/greblu", "/species/amerob", "/added", "/docs/"}
	guides := regexp.MustCompile(`href="(/docs/[^"#]+)"`).FindAllStringSubmatch(mustGet(t, s, "/docs/"), -1)
	if len(guides) < 4 {
		t.Fatalf("the docs index lists only %d guides; it is not listing the set", len(guides))
	}
	for _, m := range guides {
		pages = append(pages, m[1])
	}

	// Both the plain form and the spelled-out obfuscation.
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`),
		regexp.MustCompile(`(?i)\b[a-z0-9]+\s+(?:at|AT)\s+[a-z0-9]+\s+dot\s+[a-z]{2,}\b`),
		regexp.MustCompile(`(?i)mailto:`),
	}
	for _, p := range pages {
		body := mustGet(t, s, p)
		// The User-Agent constants are a different thing and are not served;
		// if one ever leaks onto a page, this catches it too.
		for _, re := range patterns {
			if m := re.FindString(body); m != "" {
				t.Errorf("%s publishes a contact address %q; feedback goes to the "+
					"issue tracker, and a personal mailbox on a public page is "+
					"harvested within the week", p, m)
			}
		}
	}

	// The requirements are no longer served (decisions.requirementsNotServed), but they are published
	// with the repository, and this check covered them while they were served.
	// Read the same files from the checkout so that coverage is not lost.
	// The same files the server used to serve, now spread through the nested
	// layout. Provenance records and transcriptions under requirements/imported/<origin>/<pkg>/
	// were never served, and are left out so the scope does not silently grow.
	var docs []string
	for _, pattern := range []string{"*.md", "goals/*.md", "requirements/*.md",
		"requirements/local/product/*.md", "requirements/local/tech/*.md"} {
		m, err := filepath.Glob(filepath.Join("..", "..", "river", pattern))
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, m...)
	}
	if len(docs) < 15 {
		t.Fatalf("found %d requirement documents under river/; the layout has changed and the check would prove nothing", len(docs))
	}
	for _, path := range docs {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, re := range patterns {
			if m := re.Find(body); m != nil {
				t.Errorf("%s publishes a contact address %q; the requirements are public "+
					"with the repository", filepath.ToSlash(path), m)
			}
		}
	}
}

// TestUndrawnSpeciesNamesItselfAt404 asserts that a URL for a bird the
// derivation classified and rejected says which bird and why, rather than
// answering `404 page not found`.
//
// What each verdict must carry is different, and the differences are the
// point:
//
//   - `historical` turns entirely on WHEN. Passenger Pigeon satisfies every
//     test for recurrence -- 89 episodes across 52 years -- and the only fact
//     that reconciles that with not drawing it is that the records stop in
//     1902. A page asserting "historical" without the date states a verdict
//     and withholds its evidence.
//   - `vagrant` turns on the bar, which is read from the derivation rather
//     than written into the page, so the two cannot drift apart.
//   - `absent` must print NO counts. The zeros in those columns mean "not
//     measured", and a page rendering "0 episodes across 0 years" would turn
//     an absence of measurement into a measurement of absence.
//
// And the status code is asserted three ways -- 404, not 200, not 410 -- so
// that a change to any one of them is caught. 200 would tell caches an
// address serving no bird is fine; 410 would claim a permanence that a scope
// regenerated from live data does not have (decisions.speciesUrlOutlivesSpecies).
//
// Verifies: decisions.speciesUrlOutlivesSpecies, app.outOfScopeExplained
func TestUndrawnSpeciesNamesItselfAt404(t *testing.T) {
	s := newTestServer(t)

	for _, tc := range []struct {
		id      string
		want    []string
		absent  []string
		verdict string
	}{{
		id:      "paspig",
		verdict: "historical",
		want: []string{"Passenger Pigeon", "Ectopistes migratorius", "historical",
			// The evidence, and the date that is the whole of the verdict.
			"89 episodes", "52 years", "145 records", "18 May 1902",
			// The region the verdict came from, as a name and not a GADM id.
			"Ontario"},
		absent: []string{"CAN.9_1"},
	}, {
		id:      "sedwar1",
		verdict: "vagrant",
		want: []string{"Sedge Warbler", "Acrocephalus schoenobaenus", "vagrant",
			"2 episodes", "2 years", "4 records", "Alaska",
			// The bar it did not clear, derived from the thresholds rather
			// than spelled out here.
			fmt.Sprintf("%d episodes across %d years", status.MinEpisodes, status.MinYears)},
	}, {
		id:      "lillov1",
		verdict: "absent",
		want:    []string{"Lilian&#39;s Lovebird", "Agapornis lilianae", "absent"},
		// Nothing that reads as a count, in any of the forms the other two
		// verdicts render one.
		absent: []string{"0 episodes", "episodes across", "records.", "Recorded in"},
	}} {
		t.Run(tc.id, func(t *testing.T) {
			code, body := get(t, s, "/species/"+tc.id)
			if code != http.StatusNotFound {
				t.Errorf("status %d, want %d: the address serves no bird, and "+
					"200 would tell every cache otherwise", code, http.StatusNotFound)
			}
			if code == http.StatusGone {
				t.Errorf("status 410 claims the bird is permanently gone; scope is "+
					"re-derived from live data and %s can come back (decisions.speciesUrlOutlivesSpecies)", tc.id)
			}
			if !strings.Contains(body, "BirdView does not draw this bird") {
				t.Fatalf("no verdict on the page; body:\n%s", body)
			}
			for _, w := range tc.want {
				if !strings.Contains(body, w) {
					t.Errorf("page does not say %q", w)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(body, a) {
					t.Errorf("page says %q, which it has no measurement for", a)
				}
			}
		})
	}

	// An id that matches no species at all keeps the terse answer. The named
	// page is for a bird BirdView knows of and chose not to draw, and
	// inventing one to apologize for would be worse than saying nothing.
	code, body := get(t, s, "/species/nosuchbird")
	if code != http.StatusNotFound {
		t.Errorf("unknown id: status %d, want 404", code)
	}
	if strings.Contains(body, "BirdView does not draw this bird") {
		t.Errorf("unknown id gets the named page; it names no bird, so the page "+
			"would be an explanation of nothing:\n%s", body)
	}
}

// TestNoIDIsBothDrawnAndNot asserts over the real dataset that the drawn and
// rejected sets do not share an id.
//
// Over the real data and not the fixture, because the claim is about 1,411
// ids produced by one AviList join, and a fixture asserts it over whichever
// handful the fixture holds. The two sets are built the same way -- eBird
// code, scientific-name slug if there is none -- so nothing structural stops
// a collision; what prevents it is that AviList gives each species one row.
// That is a property of an input file, which is exactly the kind of thing
// that changes under you.
//
// A collision is not cosmetic. The server reads byID first, so the drawn bird
// would win and the rejected one would be unreachable -- but reverse the
// lookup order, which is an implementation detail nothing pins, and a live
// species page becomes an epitaph.
//
// Verifies: app.outOfScopeExplained
func TestNoIDIsBothDrawnAndNot(t *testing.T) {
	ds := realDataset(t)
	if len(ds.Undrawn) == 0 {
		t.Fatal("the dataset carries no rejected species, so this check tests nothing; " +
			"re-run birdview-ingest")
	}
	drawn := make(map[string]string, len(ds.Species))
	for _, sp := range ds.Species {
		drawn[sp.ID] = sp.ScientificName
	}
	for _, u := range ds.Undrawn {
		if other, clash := drawn[u.ID]; clash {
			t.Errorf("id %q is both %s (drawn) and %s (not drawn)", u.ID, other, u.ScientificName)
		}
		if u.ID == "" || u.ScientificName == "" || u.Status == "" {
			t.Errorf("%+v: a rejected species needs an id, a name, and a verdict "+
				"before it can explain itself", u)
		}
		if u.Name(dataset.LocaleWorld) == "" {
			t.Errorf("%s has no English name, so its page would apologize for a binomial",
				u.ScientificName)
		}
	}
	t.Logf("%d drawn, %d classified and not drawn, no shared id",
		len(ds.Species), len(ds.Undrawn))
}

// TestAbsentSpeciesCarryNoEvidence asserts over the real dataset that the
// ingest withheld the counts for every `absent` species, and kept them for
// every other verdict.
//
// Both halves. The first is the honesty rule of product.undrawnSpeciesAnswer; the second is what
// stops it being satisfied by an ingest that emits no evidence at all, which
// would pass a check written only one way round.
//
// Verifies: app.outOfScopeExplained
func TestAbsentSpeciesCarryNoEvidence(t *testing.T) {
	ds := realDataset(t)
	seen := map[string]int{}
	for _, u := range ds.Undrawn {
		seen[u.Status]++
		switch u.Status {
		case "absent":
			if u.Measured() || u.Episodes != 0 || u.Years != 0 || u.Records != 0 || u.LastSeen != "" {
				t.Errorf("%s is absent but carries evidence %+v; those columns mean "+
					"NOT MEASURED, and publishing them makes an absence of "+
					"measurement look like a measurement of absence", u.ScientificName, u)
			}
		default:
			if !u.Measured() {
				t.Errorf("%s is %s but names no region, so the page can state the "+
					"verdict and not show it", u.ScientificName, u.Status)
			}
			if u.Episodes == 0 {
				t.Errorf("%s is %s with zero episodes, which no measured verdict is",
					u.ScientificName, u.Status)
			}
		}
	}
	for _, want := range []string{"vagrant", "historical", "absent"} {
		if seen[want] == 0 {
			t.Errorf("no %s species in the dataset, so that branch is unchecked", want)
		}
	}
	t.Logf("rejected: %v", seen)
}

// TestCommonestIsTheLargestLandShare asserts product.shareOfRecords's central claim over the
// real dataset: the region a species page names is the land region where the
// bird really is the biggest share of what gets recorded.
//
// Nothing asserted this before, which is how decisions.seaShareDiffers shipped. Every other
// test of the share renders `commonestOf` straight back out of the fixture,
// so the claim had only ever been checked against a value the test itself
// supplied -- and a value the fixture provides is a value no fixture test
// can falsify. It has to run over the compiled dataset or it proves nothing.
//
// Every region, land and sea (decisions.honestSeaDenominator). A sea's denominator is now every
// bird record on open water inside its box, measured the same way a land
// region's is, so the ranking spans both -- and 45 species peak at sea,
// including the albatross whose "commonest in Maine" started all this. Not counties, which the
// ranking leaves out (decisions.countyListingRule): a county is inside a state, and naming one of thousands
// would rarely tell a reader where the bird is common.
//
// Verifies: decisions.seaShareDiffers, decisions.honestSeaDenominator, app.commonestIsLargestShare
func TestCommonestIsTheLargestShare(t *testing.T) {
	ds := realDataset(t)
	var checked, skipped int
	for i := range ds.Species {
		sp := &ds.Species[i]
		c := sp.Commonest
		if c == nil || c.Records == 0 || c.RegionRecords == 0 {
			skipped++
			continue
		}
		checked++
		claimed := float64(c.Records) / float64(c.RegionRecords)
		for j, id := range sp.Regions {
			total, ok := ds.RegionTotals[id]
			if !ok || total == 0 || j >= len(sp.RegionCounts) {
				continue // no denominator, so not in the ranking
			}
			if strings.Count(id, ".") > 1 {
				continue // a county: inside a state, and out of the ranking
			}
			if got := float64(sp.RegionCounts[j]) / float64(total); got > claimed {
				t.Errorf("%s: page says commonest in %s (1 in %d), but %s is 1 in %d",
					sp.ScientificName, c.Region, c.RegionRecords/c.Records,
					id, total/sp.RegionCounts[j])
			}
		}
	}
	if checked < len(ds.Species)/2 {
		t.Fatalf("only %d of %d species carry a commonest region; the check is "+
			"passing over most of the dataset", checked, len(ds.Species))
	}
	t.Logf("%d species checked, %d with no commonest region", checked, skipped)
}

// TestShareRangesOverOneSetOfRegions asserts the structural guard decisions.seaShareDiffers
// installed and decisions.honestSeaDenominator kept: shareIn will not take a numerator from a region
// it has no denominator for.
//
// The numerator and the denominator used to be two separate loops with two
// separate conditions, and that is how they came to range over different
// sets -- sea records over land records, for every pelagic. decisions.honestSeaDenominator gave the
// seas an honest denominator, so the symptom is gone; the guard is not, and
// must not be, because what went wrong was the structure and not the data.
// Asserting the invariant rather than today's region list keeps the mismatch
// unrepresentable.
//
// Also asserts the direction decisions.honestSeaDenominator reversed: every region now HAS a total,
// seas included. Both halves, so a regression in either direction shows.
//
// Verifies: decisions.seaShareDiffers, decisions.honestSeaDenominator, app.commonestIsLargestShare
func TestShareRangesOverOneSetOfRegions(t *testing.T) {
	ds := realDataset(t)
	for _, id := range append(region.LandIDs(), region.MarineIDs()...) {
		if _, ok := ds.RegionTotals[id]; !ok {
			t.Errorf("%s has no record total, so a reader selecting it is told nothing; "+
				"every region BirdView offers must have a denominator (decisions.honestSeaDenominator)", id)
		}
	}

	// A species with records in both kinds, so a numerator that wrongly
	// skipped one would show.
	var sp *dataset.Species
	for i := range ds.Species {
		var land, sea bool
		for _, id := range ds.Species[i].Regions {
			if rg, ok := region.Get(id); ok && rg.Kind == region.Marine {
				sea = true
			} else {
				land = true
			}
		}
		if land && sea {
			sp = &ds.Species[i]
			break
		}
	}
	if sp == nil {
		t.Fatal("no species has records both on land and at sea; the check has nothing to catch")
	}

	// Everything selected: the numerator is every region that has a total,
	// which is now all of them.
	num, den := shareIn(sp, ds, options{})
	var wantNum int64
	for j, id := range sp.Regions {
		if _, ok := ds.RegionTotals[id]; ok {
			wantNum += sp.RegionCounts[j]
		}
	}
	for j, id := range sp.BelowRegions {
		if _, ok := ds.RegionTotals[id]; ok {
			wantNum += sp.BelowCounts[j]
		}
	}
	if num != wantNum {
		t.Errorf("%s: numerator %d, want %d", sp.ScientificName, num, wantNum)
	}
	if den == 0 {
		t.Fatalf("%s: no denominator at all", sp.ScientificName)
	}

	// The invariant itself, exercised directly: a region withheld from the
	// totals contributes to neither side.
	partial := make(map[string]int64, len(ds.RegionTotals))
	for id, n := range ds.RegionTotals {
		partial[id] = n
	}
	var withheld string
	for _, id := range sp.Regions {
		if rg, ok := region.Get(id); ok && rg.Kind == region.Marine {
			withheld = id
			delete(partial, id)
			break
		}
	}
	n2, d2 := shareIn(sp, &dataset.Dataset{RegionTotals: partial,
		RegionMonthlyTotals: ds.RegionMonthlyTotals}, options{})
	if n2 >= num {
		t.Errorf("%s: dropping %s from the totals left the numerator at %d (was %d); "+
			"a region with no denominator must leave the numerator too",
			sp.ScientificName, withheld, n2, num)
	}
	if d2 >= den {
		t.Errorf("%s: dropping %s left the denominator at %d (was %d)",
			sp.ScientificName, withheld, d2, den)
	}
}

// TestShareStatesZeroRatherThanDashing asserts that a bird with no records in
// the regions on screen says so with a number, and that having no denominator
// at all is a different message naming the selection.
//
// The em-dash this replaced lost the half of the answer that carries the
// weight. "0 in 1,225,176,035 bird records across every land region" and "0
// in 900" are different findings, and only the stated denominator tells them
// apart -- a dash says neither, and cannot even be told from a figure that
// failed to render.
//
// Verifies: app.commonestIsLargestShare
func TestShareStatesZeroRatherThanDashing(t *testing.T) {
	s := newTestServer(t)

	// The fixture heron is in no region at all, so it has nothing in any
	// selection and is the zero case on every view.
	_, body := get(t, s, "/?month=all&show=all")
	if strings.Contains(body, "&mdash;</span></div>") {
		t.Error("a share cell still renders a bare em-dash; absence is stated as a number")
	}
	if !regexp.MustCompile(`<b>0 in [\d,]+</b>`).MatchString(body) {
		t.Fatalf("no tile reads \"0 in N\"; the fixture heron is in no region and must")
	}

	// The denominator is the point, so it has to be the real one and not a
	// zero or a placeholder.
	m := regexp.MustCompile(`<b>0 in ([\d,]+)</b>`).FindStringSubmatch(body)
	if n, err := strconv.Atoi(strings.ReplaceAll(m[1], ",", "")); err != nil || n <= 0 {
		t.Errorf("zero share quotes a denominator of %q; it must say how hard anyone "+
			"looked before concluding the bird was absent", m[1])
	}

	// Seas now carry an honest denominator (decisions.honestSeaDenominator), so selecting one
	// yields a figure like anywhere else rather than an explanation. The
	// explaining branch survives for a region added ahead of its data, and
	// is exercised by TestShareRangesOverOneSetOfRegions.
	seas := make([]string, 0, 5)
	for _, id := range region.MarineIDs() {
		if rg, ok := region.Get(id); ok {
			seas = append(seas, "region="+rg.Slug())
		}
	}
	_, body = get(t, s, "/?month=all&show=all&"+strings.Join(seas, "&"))
	if !regexp.MustCompile(`<b>[01] in [\d,]+</b>`).MatchString(body) {
		t.Error("selecting the seas yields no figure; they have had a denominator since decisions.honestSeaDenominator")
	}
}

// TestCommonestRoundTripsThroughTheIndex asserts that the detail page's peak
// region and the index's share are the same arithmetic: select the region the
// detail page names, and the index must print the figure the detail page
// claimed.
//
// This is the check that would have caught the bug the owner reported. The
// two numbers came from different tables with different denominators and
// different membership rules, so `/species/yenalb2` could say "commonest in
// Maine" while `?region=NorthAtlantic` said something that looked like a
// flat contradiction -- and nothing compared them, because each was tested
// against its own source.
//
// Over the real dataset, and over every species rather than a sample: the
// failure was not in the logic of either page but in the pairing, and a
// pairing is only wrong for the species where the two tables disagree.
//
// Verifies: decisions.honestSeaDenominator, app.peakAndShareOneCalculation
func TestCommonestRoundTripsThroughTheIndex(t *testing.T) {
	ds := realDataset(t)
	var checked, atSea int
	for i := range ds.Species {
		sp := &ds.Species[i]
		c := sp.Commonest
		if c == nil || c.OneIn() == 0 {
			continue
		}
		checked++
		if rg, ok := region.Get(c.Region); ok && rg.Kind == region.Marine {
			atSea++
		}

		// The peak must be a region the bird is actually listed in. The old
		// figure could name one the reader would not find in the filter:
		// Maine holds 12 albatross records in 14 million, below the
		// presence bar, so the page named a place the index did not offer.
		if !slices.Contains(sp.Regions, c.Region) {
			t.Errorf("%s peaks in %s, which is not among the regions it is listed in",
				sp.ScientificName, c.Region)
			continue
		}

		// Select exactly that region on the index and read the share back.
		cell := shareOf(sp, ds, options{
			HasRegions: true, Regions: map[string]bool{c.Region: true}})
		if cell == nil {
			t.Errorf("%s: the index gives no share for %s, which its own page calls its peak",
				sp.ScientificName, c.Region)
			continue
		}
		want := "1 in " + comma(int64(c.OneIn()))
		if cell.Ratio != want {
			t.Errorf("%s in %s: detail page says %q, index says %q",
				sp.ScientificName, c.Region, want, cell.Ratio)
		}
	}
	if checked < len(ds.Species)/2 {
		t.Fatalf("only %d of %d species carry a peak; the check is passing over the dataset",
			checked, len(ds.Species))
	}
	if atSea == 0 {
		t.Error("no species peaks at sea, so the case decisions.honestSeaDenominator exists for is unexercised")
	}

	// The row's label, pinned. It has been three things -- "Commonest in",
	// then "Commonest land region" while the seas had no honest denominator
	// (decisions.seaShareDiffers), now "Top region" -- and nothing asserted any of them, so
	// each rename was unverified. The superseded forms are rejected as well
	// as the current one required: a stale qualifier is how "Commonest land
	// region" would have survived decisions.honestSeaDenominator giving the seas a denominator.
	// amerob, not greblu: the fixture heron is deliberately in no region and
	// carries no peak, so its page has no such row to label.
	_, page := get(t, newTestServer(t), "/species/amerob")
	if !strings.Contains(page, "Top region") {
		t.Error("the detail page does not label the peak row \"Top region\"")
	}
	for _, stale := range []string{"Commonest in", "Commonest land region", "Commonest region"} {
		if strings.Contains(page, stale) {
			t.Errorf("the detail page still says %q", stale)
		}
	}
	t.Logf("%d species round-tripped, %d of them peaking at sea", checked, atSea)
}

// TestMissingTotalsDoNotClaimTheBirdIsAbsent pins the distinction between the
// two empty answers, which read alike and mean opposite things.
//
//   - "0 in 1,225,176,035" is a finding about the BIRD: it was not recorded
//     in the regions on screen, and the denominator says how hard anyone
//     looked before concluding that.
//   - "No data for these regions yet" is a gap in BIRDVIEW: the region's own
//     record total is missing, so there is nothing to divide by.
//
// The second must never be worded as the first. A region with no total is
// skipped on BOTH sides of the ratio, so the numerator comes back zero too --
// and that zero is an artifact of the skip, not a count. Buller's Shearwater
// has 39,143 records in the North Pacific and would be reported as having
// none if that sea's total went missing, which is what the marine regions
// did for months.
//
// Verifies: decisions.honestSeaDenominator, app.commonestIsLargestShare
func TestMissingTotalsDoNotClaimTheBirdIsAbsent(t *testing.T) {
	ds := realDataset(t)
	var sp *dataset.Species
	var id string
	var really int64
	for i := range ds.Species {
		for j, r := range ds.Species[i].Regions {
			if ds.Species[i].RegionCounts[j] > 1000 {
				sp, id, really = &ds.Species[i], r, ds.Species[i].RegionCounts[j]
				break
			}
		}
		if sp != nil {
			break
		}
	}
	if sp == nil {
		t.Fatal("no species has a region with over a thousand records")
	}

	// Withhold that region's total, as the seas were withheld.
	cell := shareOf(sp, &dataset.Dataset{RegionTotals: map[string]int64{}}, options{
		HasRegions: true, Regions: map[string]bool{id: true}})
	if cell == nil {
		t.Fatal("a missing total renders nothing at all")
	}
	if cell.Ratio != "" {
		t.Errorf("a missing total produced a ratio of %q, dividing by a denominator "+
			"BirdView does not have", cell.Ratio)
	}
	for _, wrong := range []string{"No records", "no records", "0 in", "not recorded", "absent"} {
		if strings.Contains(cell.Note+" "+cell.Title, wrong) {
			t.Errorf("a missing total is reported as %q, which says %q — but %s has %d "+
				"records in %s. That is a gap in BirdView's data stated as a fact about "+
				"the bird", cell.Note, wrong, sp.ScientificName, really, id)
		}
	}
	if cell.Note == "" {
		t.Error("a missing total explains nothing")
	}
	// And the word the owner found unintuitive is gone from the short label.
	if strings.Contains(cell.Note, "share") {
		t.Errorf("the label still reads %q; \"share\" is jargon on a one-line cell, and "+
			"the tooltips that do use it define it in the same sentence", cell.Note)
	}
}

// TestInterfaceNeverSaysShare asserts the vocabulary rule of product.shareOfRecords: the word
// is the right technical term and belongs in the spec, and a reader meeting
// a one-line cell has nowhere to learn it.
//
// Over the app's own pages AND the guides under /docs, because a guide is
// where a confused reader goes next and finding the jargon there teaches
// nothing. The normative documents under river/ are exempt: they define the
// term, and `presentation.share` is the subject this requirement is filed
// under.
//
// That exemption deliberately does not follow app.noContactAddressPublished's precedent, where
// exempting the spec was found to be the wrong fix. An address published
// anywhere is harm wherever it appears; a defined term inside the document
// that defines it is not the same thing.
//
// Matches the NOUN, not the verb. "Bookmark it, share it", "need not share
// a habitat" and "one shared scale" are ordinary English in a different
// sense and are correct where they stand; the metric always appears as
// "share of" or behind a determiner, which is what this looks for.
//
// Verifies: app.commonestIsLargestShare
func TestInterfaceNeverSaysShare(t *testing.T) {
	s := newTestServer(t)
	pages := []string{
		"/?month=all&show=all", "/?month=all&show=all&region=USA.2_1", "/?month=all&show=all&by=mass",
		"/species/greblu", "/species/amerob", "/species/thimur",
		"/added", "/docs/",
	}
	for _, m := range regexp.MustCompile(`href="(/docs/[^"#]+)"`).
		FindAllStringSubmatch(mustGet(t, s, "/docs/"), -1) {
		pages = append(pages, m[1])
	}
	if len(pages) < 11 {
		t.Fatalf("only %d pages to check; /docs/ is not listing its guides", len(pages))
	}

	noun := regexp.MustCompile(`(?i)\b(?:a|the|its|what|every|no|this|marine)\s+shares?\b|\bshares?\s+of\b`)
	var checked int
	for _, p := range pages {
		body := mustGet(t, s, p)
		checked++
		for _, m := range noun.FindAllString(body, -1) {
			t.Errorf("%s says %q; the interface explains the number instead of naming it (product.shareOfRecords)",
				p, strings.Join(strings.Fields(m), " "))
		}
	}
	if checked < 11 {
		t.Fatalf("only %d pages fetched", checked)
	}
}

// TestResponsesCompressWhenAsked asserts tech.compressedResponses, which exists for one reason:
// the index inlines an SVG per species and is megabytes of markup, and egress
// is the only axis of a serverless deployment that costs real money.
//
// Verifies: app.responsesCompress
func TestResponsesCompressWhenAsked(t *testing.T) {
	s := newTestServer(t)
	fetch := func(path string, gzipOK bool) (*http.Response, []byte) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if gzipOK {
			req.Header.Set("Accept-Encoding", "gzip")
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		res := w.Result()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return res, body
	}

	for _, path := range []string{"/?month=all&show=all", "/species/greblu", "/static/styles.css", "/docs/data"} {
		plainRes, plain := fetch(path, false)
		gzRes, packed := fetch(path, true)

		// Vary on BOTH, or a cache that stored the uncompressed reply would
		// go on serving it to clients that asked for gzip -- and worse, the
		// reverse, handing a gzip stream to a client that cannot read one.
		for _, res := range []*http.Response{plainRes, gzRes} {
			if v := res.Header.Get("Vary"); !strings.Contains(v, "Accept-Encoding") {
				t.Errorf("%s: Vary is %q, missing Accept-Encoding", path, v)
			}
		}
		if enc := plainRes.Header.Get("Content-Encoding"); enc != "" {
			t.Errorf("%s: compressed for a client that did not ask (%q)", path, enc)
		}
		if enc := gzRes.Header.Get("Content-Encoding"); enc != "gzip" {
			t.Errorf("%s: Content-Encoding %q, want gzip", path, enc)
			continue
		}
		// Content-Length describing the uncompressed body would make the
		// response unreadable; it must be gone, not merely wrong.
		if cl := gzRes.Header.Get("Content-Length"); cl != "" && cl != strconv.Itoa(len(packed)) {
			t.Errorf("%s: Content-Length %s against %d bytes sent", path, cl, len(packed))
		}

		zr, err := gzip.NewReader(bytes.NewReader(packed))
		if err != nil {
			t.Errorf("%s: body is not a gzip stream: %v", path, err)
			continue
		}
		got, err := io.ReadAll(zr)
		if err != nil {
			t.Errorf("%s: truncated gzip stream: %v", path, err)
			continue
		}
		if !bytes.Equal(got, plain) {
			t.Errorf("%s: decompressed body differs from the plain one (%d vs %d bytes)",
				path, len(got), len(plain))
		}
		// Logged, not asserted at a figure read off a run. The floor is loose
		// on purpose: what must not regress is that compression happens at
		// all, and markup this repetitive cannot fail to halve.
		saved := 100 - 100*float64(len(packed))/float64(len(plain))
		if saved < 50 {
			t.Errorf("%s: only %.0f%% saved (%d -> %d); markup this repetitive should "+
				"compress far better, so something is not being compressed",
				path, saved, len(plain), len(packed))
		}
		t.Logf("%-20s %8d -> %7d bytes, %.0f%% saved", path, len(plain), len(packed), saved)
	}

	// A status code set before the body must survive the wrapper, and the
	// body must still be readable: product.undrawnSpeciesAnswer's page is a 404 WITH content, which
	// is exactly the shape a careless wrapper turns into an empty reply.
	res, packed := fetch("/species/paspig", true)
	if res.StatusCode != http.StatusNotFound {
		t.Errorf("undrawn species: status %d through the compressor, want 404", res.StatusCode)
	}
	// The header, asserted BEFORE the body. A handler that calls WriteHeader
	// itself commits the header map before the first Write, so a compressor
	// that labels from Write sends a gzip body with no Content-Encoding and
	// the browser renders binary. Reading the body with gzip.NewReader does
	// not catch that -- the stream is valid, it is simply unannounced -- so
	// checking the body first would pass over exactly this bug. It did.
	if enc := res.Header.Get("Content-Encoding"); enc != "gzip" {
		t.Errorf("the 404 page is compressed but labeled %q; a browser would "+
			"render the gzip stream as binary", enc)
	}
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatalf("404 body is not a gzip stream: %v", err)
	}
	body, _ := io.ReadAll(zr)
	if !strings.Contains(string(body), "Passenger Pigeon") {
		t.Error("the 404 page lost its body through the compressor")
	}

	// A status that may carry no body must not carry a gzip header either.
	plainRes, _ := fetch("/?month=all&show=all", false)
	if plainRes.Header.Get("Content-Encoding") != "" {
		t.Error("an unasked-for response is labeled compressed")
	}
}

// TestFrequencyOrdersAndBandsByDecade asserts product.orderByFrequency over the real dataset:
// Frequency is a fourth ordering, commonest first, in tiers of powers of ten.
//
// Verifies: decisions.frequencyMetric, app.frequencyTiers
func TestFrequencyOrdersAndBandsByDecade(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	heads := func(query string) []string {
		t.Helper()
		_, body := get(t, srv, query)
		var out []string
		for _, m := range regexp.MustCompile(`(?s)<h3 class="tierhd"[^>]*>(.*?)</h3>`).FindAllStringSubmatch(body, -1) {
			txt := regexp.MustCompile(`<[^>]+>`).ReplaceAllString(m[1], " ")
			out = append(out, strings.Join(strings.Fields(html.UnescapeString(txt)), " "))
		}
		return out
	}

	got := heads("/?month=all&show=all&by=frequency")
	if len(got) < 5 {
		t.Fatalf("only %d sections; frequency spans 7.5 decades and should band into "+
			"about nine: %v", len(got), got)
	}
	// Every tier edge is a power of ten, and the tiers ascend. Checked by
	// reading the headers rather than the internals, because a reader who
	// cannot see the boundary in the header gets no benefit from it.
	edge := regexp.MustCompile(`1 in (\d[\d,]*) – 1 in (\d[\d,]*)`)
	var prev int64
	var banded int
	for _, h := range got {
		m := edge.FindStringSubmatch(h)
		if m == nil {
			continue
		}
		banded++
		lo := mustComma(t, m[1])
		hi := mustComma(t, m[2])
		if !isPowerOfTen(lo) {
			t.Errorf("tier starts at 1 in %s, which is not a power of ten: %q", m[1], h)
		}
		if !isPowerOfTen(hi + 1) {
			t.Errorf("tier ends at 1 in %s, which is not one below a power of ten: %q", m[2], h)
		}
		if lo <= prev {
			t.Errorf("tier starting at %d does not follow one starting at %d", lo, prev)
		}
		prev = lo
	}
	if banded < 5 {
		t.Fatalf("only %d banded tiers parsed from %v", banded, got)
	}

	// Membership, not just labels. The header is written by one function and
	// the banding done by another, so a tier can be labeled "1 in 1,000 -
	// 1 in 9,999" while holding whatever the sectioning rule actually put
	// there. Replacing the decade rule with a proportional one left every
	// label a tidy power of ten and only the tier COUNT gave it away.
	//
	// So: recompute each species' frequency here, independently, and check
	// that the birds in a tier are exactly the birds whose frequency falls
	// in the band the header claims.
	want := map[string]int{}
	for i := range ds.Species {
		sp := &ds.Species[i]
		if sp.Exotic != "" {
			continue // off the home page (product.escapedBirdsListed), so in no tier
		}
		num, den := shareIn(sp, ds, options{})
		if num == 0 || den == 0 {
			continue
		}
		n := den / num
		lo := int64(1)
		for lo*10 <= n {
			lo *= 10
		}
		want[fmt.Sprintf("1 in %s – 1 in %s", comma(lo), comma(lo*10-1))]++
	}
	counts := regexp.MustCompile(`(1 in [\d,]+ – 1 in [\d,]+) (\d+) birds?`)
	var verified int
	for _, h := range got {
		m := counts.FindStringSubmatch(h)
		if m == nil {
			continue
		}
		verified++
		n, _ := strconv.Atoi(m[2])
		if want[m[1]] != n {
			t.Errorf("tier %q holds %d species; %d have a frequency in that band",
				m[1], n, want[m[1]])
		}
	}
	if verified < 5 {
		t.Fatalf("only %d tiers had their membership checked", verified)
	}

	// The birds with no ratio are kept, in ONE final section. They each had
	// a section of their own in the first version: Decade(+Inf) is +Inf and
	// Inf >= Inf, so every one of them started a new band. With Marine Regions
	// every NA species may have at least one record nationally, so verify on the
	// fixture server (where the heron has 0 records) when national has none.
	var noRatio int
	for _, h := range got {
		if strings.Contains(h, "No records in the regions selected") {
			noRatio++
		}
	}
	if noRatio > 1 {
		t.Errorf("%d sections for the birds with no records; want at most one", noRatio)
	}
	if noRatio == 0 {
		fix := newTestServer(t)
		_, body := get(t, fix, "/?month=all&show=all&by=frequency")
		var fixNoRatio int
		for _, m := range regexp.MustCompile(`(?s)<h3 class="tierhd"[^>]*>(.*?)</h3>`).FindAllStringSubmatch(body, -1) {
			if strings.Contains(html.UnescapeString(m[1]), "No records in the regions selected") {
				fixNoRatio++
			}
		}
		if fixNoRatio != 1 {
			t.Errorf("fixture server rendered %d zero-record sections, want 1", fixNoRatio)
		}
	}

	// 100x halves the tier count, and the same control under a size metric
	// still means percent.
	if wide := heads("/?month=all&show=all&by=frequency&step=100"); len(wide) >= len(got) {
		t.Errorf("100x gave %d sections against 10x's %d; it should be coarser",
			len(wide), len(got))
	}

	// THE property the whole design is for: a tier edge is the same number
	// under every filter. A data-anchored band would start at whichever bird
	// is commonest in the selection, and "1 in 1,000 – 9,999" would denote
	// one set nationally and another in Alaska.
	ak := heads("/?month=all&show=all&by=frequency&region=USA.2_1")
	national := map[string]bool{}
	for _, h := range got {
		if m := edge.FindStringSubmatch(h); m != nil {
			national[m[0]] = true
		}
	}
	var checked int
	for _, h := range ak {
		m := edge.FindStringSubmatch(h)
		if m == nil {
			continue
		}
		checked++
		if !national[m[0]] {
			t.Errorf("Alaska has a tier %q that does not appear nationally; tier edges "+
				"must not move with the filter", m[0])
		}
	}
	if checked == 0 {
		t.Fatal("no banded tier under the Alaska filter; the check compared nothing")
	}
	t.Logf("%d tiers nationally, %d under Alaska, all edges shared", banded, checked)
}

func isPowerOfTen(n int64) bool {
	for n > 1 {
		if n%10 != 0 {
			return false
		}
		n /= 10
	}
	return n == 1
}

func mustComma(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(strings.ReplaceAll(s, ",", ""), 10, 64)
	if err != nil {
		t.Fatalf("parsing %q: %v", s, err)
	}
	return n
}

// TestFrequencyTiersAreNotNamed holds product.shareOfRecords's refusal in place: the metric is
// not a rarity tag, and a named tier is that threshold with a label on it.
//
// Cheap to write, and the thing most likely to be added later by someone
// trying to be helpful.
//
// Verifies: app.frequencyTiers
func TestFrequencyTiersAreNotNamed(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	_, body := get(t, srv, "/?month=all&show=all&by=frequency")
	heads := regexp.MustCompile(`(?s)<h3 class="tierhd"[^>]*>(.*?)</h3>`).FindAllString(body, -1)
	if len(heads) == 0 {
		t.Fatal("no section headers")
	}
	joined := strings.ToLower(strings.Join(heads, " "))
	for _, word := range []string{"common", "scarce", "rare", "abundant", "uncommon", "everyday"} {
		if strings.Contains(joined, word) {
			t.Errorf("a tier header says %q; product.shareOfRecords keeps this a number and not a rarity "+
				"tag, and a named band is the threshold it refuses", word)
		}
	}
}

// TestSharedNamesAreDisclosed asserts product.namesRecordsFiledUnder over the real dataset: where one
// occurrence name covers two species BirdView draws, both say so, and the
// disclosure reaches the index as well as the detail page.
//
// On the index too, because that is where the misreading happens. The bug
// that prompted this was visible as a ranking — a Caribbean mangrove
// resident sitting 51st most-recorded in North America — and a note on a
// page nobody opened would not have caught it.
//
// Verifies: decisions.sharedCountShownOnBoth, app.sharedCountDisclosed
func TestSharedNamesAreDisclosed(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	if len(taxonomy.SharedNames) == 0 {
		t.Fatal("no shared names declared; this check has nothing to assert")
	}

	for _, sn := range taxonomy.SharedNames {
		for _, sci := range sn.Covers {
			id := srv.idOf[sci]
			if id == "" {
				t.Errorf("%s is declared as sharing %s but is not drawn", sci, sn.Source)
				continue
			}
			other := sn.Covers[0]
			if other == sci {
				other = sn.Covers[1]
			}

			// The detail page names the source binomial and the other bird.
			_, body := get(t, srv, "/species/"+id)
			for _, want := range []string{"Recorded as", sn.Source, "covering two species"} {
				if !strings.Contains(body, want) {
					t.Errorf("/species/%s (%s) does not say %q", id, sci, want)
				}
			}
			if !strings.Contains(body, other) {
				t.Errorf("/species/%s does not name the species it shares with (%s)", id, other)
			}

			// And the index tile carries the seam, with the other bird's
			// common name in reach of a reader who never opens the page.
			_, idx := get(t, srv, "/?month=all&show=all")
			i := strings.Index(idx, id)
			if i < 0 {
				t.Errorf("%s is not on the index at all", id)
				continue
			}
			// The marker is one of the tile's notes, which come last, under
			// the drawing (product.tileContents).
			cell := tileNotes(tileOf(t, idx, id))
			if !strings.Contains(cell, `class="seam"`) {
				t.Errorf("the index tile for %s (%s) carries no shared-count marker", id, sci)
			}
			if !strings.Contains(cell, "Shared with") {
				t.Errorf("the marker on %s's tile does not say what it is shared with", id)
			}
		}
	}

	// A withheld species is NOT reported as a naming disagreement. The two
	// are indistinguishable in the data and opposite in meaning: telling a
	// reader eBird calls the Spotted Owl something else would send them
	// after a name that does not exist.
	for sci := range taxonomy.WithheldByEBird {
		common := sci
		id := srv.idOf[sci]
		if id == "" {
			continue // out of scope is fine; several are declared exceptions
		}
		_, body := get(t, srv, "/species/"+id)
		if !strings.Contains(body, "withheld by eBird") {
			t.Errorf("/species/%s (%s) does not say eBird withholds it", id, common)
		}
		if strings.Contains(body, "covering two species") {
			t.Errorf("/species/%s (%s) is withheld, not shared, but is reported as shared",
				id, common)
		}
	}

	// An ordinary species carries neither, or the disclosure means nothing.
	_, plain := get(t, srv, "/species/amerob")
	for _, unwanted := range []string{"Recorded as", "covering two species", "withheld by eBird"} {
		if strings.Contains(plain, unwanted) {
			t.Errorf("American Robin's page says %q; its records are its own", unwanted)
		}
	}
}

// TestTheDetailPageSaysEverythingTheTileSays asserts product.tileOpensDetail's superset rule
// on the one field that broke it: the frequency figure.
//
// product.tileOpensDetail has always described the detail view as a larger version of the
// tile "plus" three additions. That was read as permission to add to the
// detail page rather than as a floor under it, so when product.shareOfRecords's figure went
// onto every tile it never reached the detail page at all. A reader saw
// `1 in 23,393 species observations (all regions)` on the Northern Yellow
// Warbler's tile, opened the bird, and found `Top region -- 1 in 2,986
// there`: a different number, in the same unit, for a scope they had not
// asked about.
//
// It runs under two scopes because the figure follows the region filter.
// Carrying the figure but not the selection would be the worse bug of the
// two -- a number that silently changes what it ranges over between one
// page and the next, with nothing on either page revealing the swap.
//
// Watched fail: see app.detailSaysWhatTileSays.
//
// Verifies: app.detailSaysWhatTileSays
func TestTheDetailPageSaysEverythingTheTileSays(t *testing.T) {
	s, err := newServer(realDataset(t), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	norm := func(h string) string {
		return strings.Join(strings.Fields(stripTags(h)), " ")
	}
	tile := regexp.MustCompile(`(?s)id="s-([a-z0-9]+)".*?<div class="share">(.*?)</div>`)
	span := regexp.MustCompile(`(?s)<span[^>]*>(.*?)</span>`)

	seen := map[string]string{}
	// min is per scope: unfiltered is the whole dataset, Alaska a large
	// subset of it. A single floor would have to be the smaller of the two
	// and would stop guarding the bigger case.
	for _, scope := range []struct {
		query, want string
		min         int
	}{
		{"", "(all regions)", 1000},
		{"&region=USA.2_1", "in Alaska", 300},
	} {
		_, index := get(t, s, "/?month=all&show=all"+scope.query)
		tiles := tile.FindAllStringSubmatch(index, -1)
		// A parse that silently matched nothing would make every assertion
		// below vacuous, which is the shape this project keeps paying for.
		if len(tiles) < scope.min {
			t.Fatalf("%q: parsed %d tiles off the index, want at least %d",
				scope.query, len(tiles), scope.min)
		}
		checked := 0
		for i, m := range tiles {
			if i%40 != 0 {
				continue
			}
			id := m[1]
			// Each span in the cell is its own statement -- the figure, then
			// any caveats, which sit in the tile's notes under the drawing
			// (product.tileContents) -- and the detail page may set them apart, so
			// each is looked for on its own rather than as one run of text.
			var statements []string
			for _, sm := range span.FindAllStringSubmatch(m[2]+tileNotes(tileOf(t, index, id)), -1) {
				if st := norm(sm[1]); st != "" {
					statements = append(statements, st)
				}
			}
			if len(statements) == 0 {
				t.Errorf("%s: tile carries no figure at all", id)
				continue
			}
			_, page := get(t, s, "/species/"+id+strings.Replace(scope.query, "&", "?", 1))
			body := norm(page)
			for _, figure := range statements {
				// Case aside: a tile's note starts a sentence ("Withheld by
				// eBird in Arizona"), and the page's row continues its label
				// ("Recorded as withheld by eBird in Arizona"). The words are
				// the same; capitalization is not information.
				if !strings.Contains(strings.ToLower(body), strings.ToLower(figure)) {
					t.Errorf("%s%s: the tile says %q and the detail page does not. "+
						"product.tileOpensDetail makes the detail view a superset of the tile: a reader "+
						"who opens a bird to learn more must not find less",
						id, scope.query, figure)
				}
			}
			// And it is reported under the scope the reader selected, not
			// quietly swapped for a different one. The figure is the first
			// statement; the caveats after it name no scope.
			figure := statements[0]
			if !strings.Contains(figure, scope.want) {
				t.Errorf("%s: tile figure %q does not name the scope %q",
					id, figure, scope.want)
			}
			if i == 0 {
				seen[scope.query] = figure
			}
			checked++
		}
		if checked < 10 {
			t.Fatalf("%q: checked only %d species", scope.query, checked)
		}
	}
	// The two scopes must actually differ, or both halves above could be
	// satisfied by a page ignoring the filter entirely.
	if seen[""] == seen["?region=USA.2_1"] {
		t.Errorf("the same bird reads %q unfiltered and in Alaska; the figure "+
			"is not following the region selection on either page", seen[""])
	}
}

// TestEveryNameDisagreementIsOnThePage asserts product.namesRecordsFiledUnder over all four kinds,
// in both directions: every species whose name the occurrence data disputes
// says so, and no species that nobody disputes says anything.
//
// Only two of the four were implemented. A shared name and an eBird
// suppression reached the page; an alias and a lump did not, though product.namesRecordsFiledUnder
// has named the alias case since it was written -- "the page names the
// alias so a reader can find the bird in the source". A visitor who knows
// the Hairy Woodpecker as Dryobates villosus and finds a page headed
// Leuconotopicus villosus could not tell a taxonomic update from a mistake.
//
// The second direction is what stops this passing by putting the row on
// every page. 27 species of 1,083 are in one of these tables, and the other
// 1,056 must stay silent: a disclosure that fires everywhere says nothing
// and trains a reader to skip it.
//
// Watched fail: see app.disputedNamesShown.
//
// Verifies: app.disputedNamesShown
func TestEveryNameDisagreementIsOnThePage(t *testing.T) {
	ds := realDataset(t)
	s, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	// What each affected species' page must name, keyed by AviList binomial.
	want := map[string][]string{}
	for aviList, old := range taxonomy.AviListRenamedFrom {
		want[aviList] = append(want[aviList], old)
	}
	for _, c := range taxonomy.CountedAs {
		want[c.Species] = append(want[c.Species], c.Published)
	}
	for _, sn := range taxonomy.SharedNames {
		for _, covered := range sn.Covers {
			want[covered] = append(want[covered], sn.Source)
		}
	}
	for aviList := range taxonomy.DomesticForms {
		want[aviList] = append(want[aviList], "domestic and feral")
	}
	for aviList := range taxonomy.WithheldByEBird {
		want[aviList] = append(want[aviList], "withheld by eBird")
	}
	// Withheld in particular regions or seasons (decisions.ebirdSilenceNotAbsence): read off the
	// dataset, because whether a listing applies is decided against the
	// records at build time, not by the list alone.
	for i := range ds.Species {
		sp := &ds.Species[i]
		if taxonomy.WithheldByEBird[sp.ScientificName] || len(sp.RegionWithheld) == 0 {
			continue
		}
		want[sp.ScientificName] = append(want[sp.ScientificName], "withheld by eBird in")
	}
	if len(want) < 25 {
		t.Fatalf("only %d species to check; the tables are nearly empty and this "+
			"check asserts almost nothing", len(want))
	}

	id := map[string]string{}
	for i := range ds.Species {
		id[ds.Species[i].ScientificName] = ds.Species[i].ID
	}
	row := regexp.MustCompile(`(?s)<th>Recorded as</th>.*?</tr>(?:\s*<tr class="[^"]*cont">.*?</tr>)*`)

	checked := 0
	for aviList, musts := range want {
		sid, drawn := id[aviList]
		if !drawn {
			// In a table but not drawn -- a withheld Hawaiian endemic that
			// did not make scope. Nothing to assert about a page that does
			// not exist.
			continue
		}
		_, page := get(t, s, "/species/"+sid)
		seam := row.FindString(page)
		if seam == "" {
			t.Errorf("%s (%s): the occurrence data disputes this name and the page is "+
				"silent; product.namesRecordsFiledUnder requires it to say which name the records were filed under",
				aviList, sid)
			continue
		}
		for _, must := range musts {
			if !strings.Contains(stripTags(seam), must) {
				t.Errorf("%s (%s): the disclosure does not mention %q. It reads: %s",
					aviList, sid, must, strings.Join(strings.Fields(stripTags(seam)), " "))
			}
		}
		checked++
	}
	if checked < 20 {
		t.Fatalf("checked only %d species", checked)
	}

	// And the other direction: a bird nobody disputes says nothing. Sampled,
	// because rendering all 1,056 is a second of nothing useful.
	quiet := 0
	for i := range ds.Species {
		sp := &ds.Species[i]
		if _, disputed := want[sp.ScientificName]; disputed || i%37 != 0 {
			continue
		}
		_, page := get(t, s, "/species/"+sp.ID)
		if row.MatchString(page) {
			t.Errorf("%s (%s) is in none of the naming tables and still carries a "+
				"\"Recorded as\" row; a disclosure that fires on every page says nothing",
				sp.ScientificName, sp.ID)
		}
		quiet++
	}
	if quiet < 15 {
		t.Fatalf("checked only %d undisputed species", quiet)
	}
}

// TestResponsesCarryAValidator asserts tech.cacheLifetimeStated: every response says how long
// it may be reused and gives a cache something to check it against.
//
// BirdView sent no Cache-Control, no ETag, and no Last-Modified at all,
// which does not mean "do not cache". It means the browser may apply its
// own heuristic and has nothing to revalidate against when it does, so a
// reader who reloads after a rebuild can be served the old page with no
// way to tell and no way to force it. That cost a review round on a page
// that was correct on the server.
//
// Watched fail: see app.honestRevalidation.
//
// Verifies: app.honestRevalidation
func TestResponsesCarryAValidator(t *testing.T) {
	s, err := newServer(realDataset(t), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	paths := []string{"/?month=all&show=all", "/species/yelwar1", "/species/haiwoo", "/?month=all&show=all&region=USA.2_1",
		"/static/styles.css"}

	tags := map[string]string{}
	for _, p := range paths {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		if w.Code != 200 {
			t.Fatalf("%s: %d", p, w.Code)
		}
		et := w.Header().Get("ETag")
		if et == "" {
			t.Errorf("%s: no ETag, so a cache has nothing to revalidate against "+
				"and must either refetch everything or guess", p)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Errorf("%s: Cache-Control is %q, want \"no-cache\" — store it, but ask "+
				"before reusing it", p, cc)
		}
		for q, seen := range tags {
			if seen == et {
				t.Errorf("%s and %s share the ETag %s; a cache would serve one for "+
					"the other", p, q, et)
			}
		}
		tags[p] = et
	}

	// A validator is only worth sending if it actually saves the body.
	for _, p := range paths {
		r := httptest.NewRequest("GET", p, nil)
		r.Header.Set("If-None-Match", tags[p])
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != http.StatusNotModified {
			t.Errorf("%s: revalidating with its own ETag returned %d, not 304; the "+
				"ETag costs a header and saves nothing", p, w.Code)
		}
		if w.Body.Len() != 0 {
			t.Errorf("%s: 304 carried %d bytes of body", p, w.Body.Len())
		}
	}

	// The ETag is computed from the build rather than from the body, which
	// is sound only if a page is a pure function of what the build covers.
	// Asserted, not assumed: a clock anywhere in the render path would make
	// every cached page wrong in a way nothing else here would catch.
	for _, p := range paths {
		var first string
		for i := 0; i < 3; i++ {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
			if i == 0 {
				first = w.Body.String()
				continue
			}
			if w.Body.String() != first {
				t.Errorf("%s renders differently on run %d with nothing changed; the "+
					"ETag is a fingerprint of the build and would now be a lie", p, i)
			}
		}
	}

	// And it moves when the build does. Without this the whole scheme could
	// be satisfied by a constant.
	ds2 := realDataset(t)
	ds2.Species[0].Mass.Value += 1
	s2, err := newServer(ds2, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	w := httptest.NewRecorder()
	s2.ServeHTTP(w, httptest.NewRequest("GET", "/?month=all&show=all", nil))
	if w.Header().Get("ETag") == tags["/?month=all&show=all"] {
		t.Errorf("the index keeps ETag %s after the dataset changed; every reader "+
			"with a cached copy would keep it", tags["/?month=all&show=all"])
	}

	// And it moves when the Go build revision changes even if static assets and
	// dataset bytes are identical, so a Go-only fix cannot be served 304 stale.
	sRev, err := newServer(realDataset(t), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	sRev.revision = "aaaaaaaaaaaa"
	w1 := httptest.NewRecorder()
	sRev.ServeHTTP(w1, httptest.NewRequest("GET", "/?month=all&show=all", nil))
	sRev.revision = "bbbbbbbbbbbb"
	w2 := httptest.NewRecorder()
	sRev.ServeHTTP(w2, httptest.NewRequest("GET", "/?month=all&show=all", nil))
	if w1.Header().Get("ETag") == w2.Header().Get("ETag") {
		t.Errorf("the index keeps ETag %s across build revisions aaaaaaaaaaaa and bbbbbbbbbbbb; "+
			"a Go-only deploy would serve stale 304 responses", w1.Header().Get("ETag"))
	}
}

// TestTheNameDisclosureExplainsItselfAndLinksSomewhereUseful asserts the two
// things a reader needs from a `Recorded as` row beyond the bare fact: that
// the difference between the two names is legible, and that the link under
// it lands on the section explaining it.
//
// Both were wrong. Every row linked to "how common a bird is", the section
// about the frequency figure, rather than to the one about name
// disagreements -- the label said "how names are joined" and the anchor
// went elsewhere. And the rename text read "AviList moved this species to
// Pica nuttallii and eBird has not followed, so BirdView looks the records
// up under Pica nuttalli", which for a one-letter difference looks like the
// same name printed twice, and says "moved" about a species whose genus did
// not change.
//
// Watched fail: see app.nameDisclosureLegible.
//
// Verifies: app.nameDisclosureLegible
func TestTheNameDisclosureExplainsItselfAndLinksSomewhereUseful(t *testing.T) {
	s, err := newServer(realDataset(t), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	// The anchor the rows point at must exist in the page they point into.
	_, docs := get(t, s, "/docs/data")
	const anchor = "when-the-sources-disagree-about-a-name"
	if !strings.Contains(docs, `id="`+anchor+`"`) {
		t.Fatalf("/docs/data has no #%s to land on", anchor)
	}

	id := map[string]string{}
	for i := range s.ds.Species {
		id[s.ds.Species[i].ScientificName] = s.ds.Species[i].ID
	}
	row := regexp.MustCompile(`(?s)<th>Recorded as</th>.*?</tr>`)
	checked := 0
	for aviList, old := range taxonomy.AviListRenamedFrom {
		sid, drawn := id[aviList]
		if !drawn {
			continue
		}
		_, page := get(t, s, "/species/"+sid)
		seam := stripTags(row.FindString(page))
		if seam == "" {
			t.Errorf("%s: no disclosure", aviList)
			continue
		}
		if !strings.Contains(page, "/docs/data#"+anchor) {
			t.Errorf("%s: the row links somewhere other than #%s; its own label says "+
				"\"how names are joined\"", aviList, anchor)
		}
		// eBird's name in full, because that is the actionable half: it is
		// what a reader types back into eBird to check. AviList's is the
		// page heading, so the row names only the part that differs, which
		// the genus/epithet assertions below cover.
		if !strings.Contains(seam, old) {
			t.Errorf("%s: the disclosure never gives eBird's name %q in full, so a "+
				"reader cannot go and look the bird up", aviList, old)
		}
		oldGenus, oldEp, _ := strings.Cut(old, " ")
		newGenus, newEp, _ := strings.Cut(aviList, " ")
		switch {
		case oldGenus == newGenus:
			// Nothing moved, so the text must not say it did, and it has to
			// put the two epithets where they can be compared.
			if strings.Contains(seam, "moved") {
				t.Errorf("%s: same genus (%s) and the text says \"moved\": %s",
					aviList, newGenus, strings.Join(strings.Fields(seam), " "))
			}
			if !strings.Contains(seam, "epithet") {
				t.Errorf("%s: differs from %s only in the epithet (%s against %s) and the "+
					"text never says so, which reads as the same name printed twice",
					aviList, old, newEp, oldEp)
			}
		default:
			if !strings.Contains(seam, "genus") {
				t.Errorf("%s: a genus move from %s and the text does not say so",
					aviList, oldGenus)
			}
		}
		// It says eBird, which is the only claim true of all seven.
		if !strings.Contains(seam, "eBird") {
			t.Errorf("%s: the disclosure does not say whose name it is", aviList)
		}
		checked++
	}
	if checked < 5 {
		t.Fatalf("checked only %d renamed species", checked)
	}

	// A boundary disagreement names BOTH databases, and does not call
	// itself a lump unless it is one. Two of the three are splits eBird
	// has not adopted and only Saxicola is a lump in the taxonomic sense,
	// so one sentence covering all three named the wrong event for two.
	for _, c := range taxonomy.CountedAs {
		sid, drawn := id[c.Species]
		if !drawn {
			continue
		}
		_, page := get(t, s, "/species/"+sid)
		seam := strings.Join(strings.Fields(stripTags(row.FindString(page))), " ")
		for _, src := range []string{"eBird", "iNaturalist"} {
			if !strings.Contains(seam, src) {
				t.Errorf("%s: the disclosure does not say what %s holds, so a reader "+
					"cannot tell which database disagrees with which: %s",
					c.Species, src, seam)
			}
		}
		isLump := c.Species == "Saxicola maurus"
		if strings.Contains(seam, "lump") && !isLump {
			t.Errorf("%s: calls itself a lump, but AviList SPLIT this species and eBird "+
				"did not follow — a lump is the opposite event: %s", c.Species, seam)
		}
		if strings.Contains(seam, "does not carry") && c.Published != "Saxicola stejnegeri" {
			t.Errorf("%s: says AviList does not carry %s, which it does — as a separate "+
				"species that is not this one: %s", c.Species, c.Published, seam)
		}
	}
}

// TestMonthScopeWraps asserts the label a figure carries when the months
// are narrowed, and the one case a naive renderer gets wrong.
//
// A run of three or more collapses to a range, and a range is allowed to
// cross the year end: a winter selection reads "Nov-Feb" and not
// "Jan, Feb, Nov, Dec". Winter is the selection a birder is most likely to
// make, so it is the one worth the extra code — and it is unreachable by
// any renderer that walks January to December and stops.
//
// Watched fail: see app.monthsFilterAndAbstain.
//
// Verifies: decisions.monthPresence, app.monthsFilterAndAbstain
func TestMonthScopeWraps(t *testing.T) {
	mk := func(ms ...int) options {
		o := options{HasMonths: true, Months: map[int]bool{}}
		for _, m := range ms {
			o.Months[m] = true
		}
		return o
	}
	cases := []struct {
		in   options
		want string
	}{
		// The whole year is the default scope and saying so is noise.
		{options{}, ""},
		{mk(0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11), ""},
		{mk(5, 6, 7), "Jun-Aug"},
		{mk(5), "Jun"},
		// Two is not a run: "Jun-Jul" saves one character and reads as a
		// range the reader has to check.
		{mk(5, 6), "Jun, Jul"},
		// The wrap, and the reason this function is not three lines.
		{mk(10, 11, 0, 1), "Nov-Feb"},
		{mk(11, 0), "Dec, Jan"},
		{mk(0, 1, 2, 6, 7, 8), "Jan-Mar, Jul-Sep"},
		{mk(11), "Dec"},
		{mk(0, 2, 4, 6, 8, 10), "Jan, Mar, May, Jul, Sep, Nov"},
	}
	for _, c := range cases {
		if got := monthScope(c.in); got != c.want {
			t.Errorf("monthScope(%v) = %q, want %q", selectedMonths(c.in.Months), got, c.want)
		}
	}
}

func selectedMonths(m map[int]bool) []string {
	var out []string
	for i := 0; i < month.Count; i++ {
		if m[i] {
			out = append(out, month.Abbrev[i])
		}
	}
	return out
}

// TestAllTwelveMonthsIsTheWholeYear asserts the invariant decisions.monthPresence rests on:
// selecting every month must reproduce the figure for no month selected,
// exactly, for every species.
//
// Every occurrence record carries a month — 65,504,204 checked across both
// sources, none missing — so the twelve sum to the year by construction and
// any drift means the monthly table lost records the annual one kept. That
// failure would be nearly invisible: every figure would simply read a
// little scarcer than it should, with nothing on the page to say so.
//
// It compares the rendered ratio and not the internal sums, because the
// server has two paths — one that reads RegionCounts and one that walks
// RegionMonths — and the point is that a reader cannot tell them apart.
//
// Watched fail: see app.monthsFilterAndAbstain.
//
// Verifies: decisions.monthPresence, app.monthsFilterAndAbstain
func TestAllTwelveMonthsIsTheWholeYear(t *testing.T) {
	ds := realDataset(t)
	every := options{HasMonths: true, Months: map[int]bool{}}
	for i := 0; i < month.Count; i++ {
		every.Months[i] = true
	}

	checked := 0
	for i := range ds.Species {
		sp := &ds.Species[i]
		if len(sp.Regions) == 0 {
			continue
		}
		year := shareOf(sp, ds, options{})
		twelve := shareOf(sp, ds, every)
		if year == nil || twelve == nil {
			t.Fatalf("%s: no cell", sp.ScientificName)
		}
		if year.Ratio != twelve.Ratio {
			t.Errorf("%s: the whole year reads %q and all twelve months read %q; "+
				"the monthly counts do not add up to the annual one",
				sp.ScientificName, year.Ratio, twelve.Ratio)
		}
		checked++
	}
	if checked < 1000 {
		t.Fatalf("checked only %d species", checked)
	}

	// And the sums themselves, over the denominator every tile divides by.
	var annual, monthly int64
	for id, n := range ds.RegionTotals {
		annual += n
		for _, v := range ds.RegionMonthlyTotals[id] {
			monthly += v
		}
	}
	if annual != monthly {
		t.Errorf("region totals sum to %d a year and %d over twelve months, a difference "+
			"of %d; every figure on the site divides by this", annual, monthly, annual-monthly)
	}

	// BOTH halves of the ratio must narrow, and the denominator is the half
	// that fails silently. A month-blind denominator divides June's records
	// by the whole year's birding, so every figure reads about twelve times
	// scarcer with nothing on the page to say why -- and it survives the
	// comparison above, because with all twelve selected the two agree.
	sp := &ds.Species[0]
	for i := range ds.Species {
		if len(ds.Species[i].Regions) > 20 {
			sp = &ds.Species[i]
			break
		}
	}
	var numSum, denSum int64
	for m := 0; m < month.Count; m++ {
		one := options{HasMonths: true, Months: map[int]bool{m: true}}
		num, den := shareIn(sp, ds, one)
		numSum += num
		denSum += den
		var want int64
		for id := range ds.RegionTotals {
			if strings.Count(id, ".") > 1 {
				continue // a county, whose records its state already holds (decisions.countyListingRule)
			}
			want += ds.RegionMonthlyTotals[id][m]
		}
		if den != want {
			t.Errorf("%s in %s: divided by %d, want %d — that month's birding, not "+
				"another period's", sp.ScientificName, month.Full[m], den, want)
		}
	}
	yearNum, yearDen := shareIn(sp, ds, options{})
	if numSum != yearNum || denSum != yearDen {
		t.Errorf("%s: the twelve single-month figures sum to %d/%d and the year is %d/%d",
			sp.ScientificName, numSum, denSum, yearNum, yearDen)
	}
}

// TestMonthsNarrowTheListAndTheFigureTogether asserts that months behave
// like every other filter — they decide which birds are drawn — and that
// the figure they produce is scoped to the same months.
//
// The owner asked for the first explicitly: "months should filter which
// diagrams are shown, not just record counts, as this is how all the other
// filters work." A control that silently did something else would be the
// worse surprise.
//
// Watched fail: see app.monthsFilterAndAbstain.
//
// Verifies: decisions.monthPresence, app.monthsFilterAndAbstain
func TestMonthsNarrowTheListAndTheFigureTogether(t *testing.T) {
	s := newTestServerReal(t)

	count := func(path string) int {
		_, body := get(t, s, path)
		return strings.Count(body, `class="tilewrap"`)
	}
	all := count("/?month=all&show=all")
	june := count("/?show=all&month=Jun")
	jan := count("/?show=all&month=Jan")
	if all < 1000 {
		t.Fatalf("the unfiltered index shows %d tiles", all)
	}
	if june >= all {
		t.Errorf("June shows %d of %d species; a month that admits everything is "+
			"not filtering", june, all)
	}
	if june == jan {
		t.Errorf("June and January both show %d species; the filter is not reading "+
			"which month was asked for", june)
	}
	// Every month selected is the same as none, which is what makes All a
	// toggle rather than a third state.
	months := make([]string, 0, month.Count)
	for i := 0; i < month.Count; i++ {
		months = append(months, "month="+month.Abbrev[i])
	}
	if n := count("/?show=all&" + strings.Join(months, "&")); n != all {
		t.Errorf("all twelve months show %d species and the whole year shows %d", n, all)
	}

	// The figure narrows with the list, and says which months it covers.
	_, body := get(t, s, "/?show=all&region=USA.33_1&month=Jun&month=Jul&month=Aug")
	if !strings.Contains(body, "Jun-Aug") {
		t.Error("a three-month selection does not say so on the tiles")
	}
	if strings.Contains(body, "(all regions)") {
		t.Error("the scope still reads (all regions) under a region filter")
	}
}

// newTestServerReal builds a server over the compiled dataset, or skips.
func newTestServerReal(t *testing.T) *server {
	t.Helper()
	s, err := newServer(realDataset(t), nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	return s
}

// TestAbstainedTilesSayWhy asserts that a bird the month filter declined to
// judge says so, with the reason, on its tile and on its page.
//
// Millerbird is the case decisions.monthPresence was written around: 28 records in Hawaii,
// all in five months, from a bird that lives on Nihoa the year round. Under
// a June filter it is shown, because hiding it would turn a fact about the
// survey into a statement about the bird -- and the tile has to say why it
// is there. The first wording was "shown in every month", which reads as a
// claim that the bird is present all year: the very misreading the
// abstention exists to prevent. The reason belongs on the tile, not only
// in a tooltip.
//
// Watched fail: see app.monthsFilterAndAbstain.
//
// Verifies: decisions.monthPresence, app.monthsFilterAndAbstain
func TestAbstainedTilesSayWhy(t *testing.T) {
	s := newTestServerReal(t)
	const path = "/?show=all&region=USA.12_1&month=Jun"
	_, body := get(t, s, path)

	tileOf := func(id string) string {
		i := strings.Index(body, `id="s-`+id+`"`)
		if i < 0 {
			t.Fatalf("%s: %s is not on the page", path, id)
		}
		seg := body[i:]
		if j := strings.Index(seg[1:], `class="tilewrap"`); j > 0 {
			seg = seg[:j]
		}
		return strings.Join(strings.Fields(stripTags(seg)), " ")
	}
	const marker = "too few records"

	// The abstaining bird is shown, and says why.
	if tile := tileOf("miller"); !strings.Contains(tile, marker) {
		t.Errorf("Millerbird is shown under %s without saying why; its tile reads: %s",
			path, tile)
	}
	// A bird with plenty of evidence is judged on it and carries no marker,
	// or the marker would be noise on every tile and say nothing.
	if tile := tileOf("warwhe1"); strings.Contains(tile, marker) {
		t.Errorf("Warbling White-eye, with %s, carries the too-few-records marker: %s",
			"over 140,000 Hawaii records", tile)
	}
	// And the page says it too, because anything a tile shows the detail
	// page must (product.tileOpensDetail).
	_, page := get(t, s, "/species/miller"+strings.TrimPrefix(path, "/"))
	if !strings.Contains(stripTags(page), marker) {
		t.Error("Millerbird's detail page, opened under the same filter, does not say " +
			"the month filter abstained")
	}
}

// TestWithheldMonthsAreNotJudged asserts decisions.ebirdSilenceNotAbsence on the cases that found it:
// a month eBird withholds a species is shown and explained, never read as
// a month without the bird -- and a month eBird did publish is still judged.
//
// Painted Bunting was hidden from Florida in January, the heart of its
// Florida season, because eBird publishes none of its Florida records from
// October to March. Short-eared Owl was hidden from New York in June the
// same way. The controls matter as much: a bird genuinely gone in a month
// must stay gone, or the fix has simply switched the month filter off.
//
// Watched fail: see app.withheldMonthsExplained.
//
// Verifies: decisions.ebirdSilenceNotAbsence, app.withheldMonthsExplained
func TestWithheldMonthsAreNotJudged(t *testing.T) {
	s := newTestServerReal(t)
	tile := func(path, id string) (shown bool, text string) {
		_, body := get(t, s, path)
		i := strings.Index(body, `id="s-`+id+`"`)
		if i < 0 {
			return false, ""
		}
		seg := body[i:]
		if j := strings.Index(seg[1:], `class="tilewrap"`); j > 0 {
			seg = seg[:j]
		}
		return true, strings.Join(strings.Fields(stripTags(seg)), " ")
	}

	for _, c := range []struct{ path, id, want string }{
		{"/?show=all&region=USA.10_1&month=Jan", "paibun", "Withheld by eBird in Florida (Jan)"},
		{"/?show=all&region=USA.33_1&month=Jun", "sheowl", "Withheld by eBird in New York (Jun)"},
	} {
		shown, text := tile(c.path, c.id)
		if !shown {
			t.Errorf("%s is hidden under %s, in a month eBird withholds it: missing by policy "+
				"is not absent", c.id, c.path)
			continue
		}
		if !strings.Contains(text, c.want) {
			t.Errorf("%s under %s does not say %q; its tile reads: %s", c.id, c.path, c.want, text)
		}
	}

	// Without a month filter the caveat names the whole window, and it wraps
	// the year end rather than listing six months.
	if _, text := tile("/?month=all&show=all&region=USA.10_1", "paibun"); !strings.Contains(text, "Withheld by eBird in Florida (Oct-Mar)") {
		t.Errorf("Painted Bunting in Florida, all year, reads: %s", text)
	}

	// The list is not the export. Greater Sage-Grouse is listed across the US
	// from February to May, but Wyoming's records run 302 a month inside the
	// window against 269 outside: eBird published them, and saying otherwise
	// would be false.
	if _, text := tile("/?show=all&region=USA.51_1&month=Mar", "saggro"); strings.Contains(text, "Withheld by eBird") {
		t.Errorf("Greater Sage-Grouse in Wyoming is marked withheld, but its records are in "+
			"the export: %s", text)
	}

	// Controls: birds genuinely absent in a month stay hidden.
	for _, c := range []struct{ path, id string }{
		{"/?show=all&region=USA.33_1&month=Jan", "boboli"},
		{"/?show=all&region=USA.33_1&month=Jun", "snobun"},
	} {
		if shown, _ := tile(c.path, c.id); shown {
			t.Errorf("%s is shown under %s; it is not withheld there, just gone, and the month "+
				"filter must still say so", c.id, c.path)
		}
	}

	// And the detail page says it, opened under the same filter (product.tileOpensDetail).
	_, page := get(t, s, "/species/paibun?region=USA.10_1&month=Jan")
	if !strings.Contains(stripTags(page), "withheld by eBird in Florida (Oct-Mar)") {
		t.Error("Painted Bunting's page does not list Florida's withheld months")
	}
}

// tileNotes returns the notes a tile carries last, under its drawing --
// borrowed measurements, a shared count -- or "" when it has none.
func tileNotes(tile string) string {
	if m := regexp.MustCompile(`(?s)<div class="notes">(.*?)</div>`).FindStringSubmatch(tile); m != nil {
		return m[1]
	}
	return ""
}

// tileOf returns one tile's own markup on a rendered index, from its wrapper
// to the next tile's, so an assertion about it cannot be satisfied by a
// neighbor.
func tileOf(t *testing.T, page, id string) string {
	t.Helper()
	open := `<div class="tilewrap" id="` + tileAnchor(id) + `"`
	i := strings.Index(page, open)
	if i < 0 {
		t.Fatalf("no tile for %s on the index", id)
	}
	seg := page[i:]
	if j := strings.Index(seg[len(open):], `class="tilewrap"`); j > 0 {
		seg = seg[:len(open)+j]
	}
	return seg
}

// TestSameMeasurementsAreNoted asserts product.borrowedMeasurementsSaySo over the real dataset: every
// species drawn from the same AVONET row as another drawn species says so,
// on its tile and on its page, and no other tile does.
//
// The expected groups are computed here from the provenance, independently
// of sharedRows, and Vega with American Herring Gull is named outright so a
// grouping that found nothing could not pass.
//
// Verifies: decisions.vegaGullBorrows, app.sharedMeasurementsDisclosed
func TestSameMeasurementsAreNoted(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	byRow := map[string][]*dataset.Species{}
	for i := range ds.Species {
		sp := &ds.Species[i]
		if p := sp.Segments.Bill.Prov; p.SourceTaxon != "" {
			byRow[p.Source+"|"+p.SourceTaxon] = append(byRow[p.Source+"|"+p.SourceTaxon], sp)
		}
	}
	gulls := byRow["AVONET v7, sheet AVONET1_BirdLife|Larus smithsonianus"]
	if len(gulls) != 2 {
		t.Fatalf("BirdLife's Larus smithsonianus row draws %d species, want Vega and American Herring Gull", len(gulls))
	}

	_, idx := get(t, srv, "/?month=all&show=all")
	want := 0
	for _, group := range byRow {
		if len(group) < 2 {
			continue
		}
		for _, sp := range group {
			tile := tileOf(t, idx, sp.ID)
			_, page := get(t, srv, "/species/"+sp.ID)
			row := sp.Segments.Bill.Prov
			for _, other := range group {
				if other == sp {
					continue
				}
				want++
				name := html.EscapeString(other.Name(dataset.LocaleNA))
				if !strings.Contains(tile, "Same measurements as "+name) {
					t.Errorf("the tile for %s does not say it shares measurements with %s", sp.ScientificName, name)
				}
				if !strings.Contains(page, "Same measurements as "+name) {
					t.Errorf("/species/%s does not say it shares measurements with %s", sp.ID, name)
				}
			}
			sheet := strings.TrimPrefix(row.Source, "AVONET v7, ")
			if !strings.Contains(page, row.SourceTaxon+", "+sheet) {
				t.Errorf("/species/%s does not name the shared row (%s, %s)", sp.ID, row.SourceTaxon, sheet)
			}
		}
	}
	if got := strings.Count(idx, "Same measurements as "); got != want {
		t.Errorf("the index carries %d shared-measurement notes, want %d: a tile outside every group has one",
			got, want)
	}
}

// TestSameMeasurementsNeedNoTable asserts app.sharedMeasurementsDisclosed's fourth assertion: making a
// fixture species borrow another's row is enough for both tiles to say so.
//
// Verifies: app.sharedMeasurementsDisclosed
func TestSameMeasurementsNeedNoTable(t *testing.T) {
	ds := testDataset()
	if len(ds.Species) < 3 {
		t.Fatal("the fixture needs three species: a donor, a borrower, and a bystander")
	}
	donor, borrower, bystander := &ds.Species[0], &ds.Species[1], &ds.Species[2]
	borrowed := donor.Segments.Bill.Prov
	borrowed.Kind = dataset.NearMatch
	borrower.Segments.Bill.Prov = borrowed

	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	_, idx := get(t, srv, "/?month=all&show=all")
	for _, c := range []struct{ sp, other *dataset.Species }{{donor, borrower}, {borrower, donor}} {
		name := html.EscapeString(c.other.Name(dataset.LocaleNA))
		if !strings.Contains(tileOf(t, idx, c.sp.ID), "Same measurements as "+name) {
			t.Errorf("the tile for %s does not name %s", c.sp.ScientificName, name)
		}
	}
	if strings.Contains(tileOf(t, idx, bystander.ID), "Same measurements as") {
		t.Errorf("%s shares no row, but its tile says it does", bystander.ScientificName)
	}
}

// TestRecordsBelowTheBarCount asserts app.belowBarCountsKept's third assertion over the real
// dataset: with every region selected, the figure counts every record the
// species has, listed or not. Emu is named because it is the case that
// was found, and a species with records that reads zero is the bug.
//
// Verifies: decisions.belowBarCounted, app.belowBarCountsKept
func TestRecordsBelowTheBarCount(t *testing.T) {
	ds := realDataset(t)
	var emu *dataset.Species
	below := 0
	for i := range ds.Species {
		sp := &ds.Species[i]
		if sp.ScientificName == "Dromaius novaehollandiae" {
			emu = sp
		}
		// Every record once: a county's are its state's too (decisions.countyListingRule).
		var want int64
		for i, n := range sp.RegionCounts {
			if strings.Count(sp.Regions[i], ".") <= 1 {
				want += n
			}
		}
		for i, n := range sp.BelowCounts {
			if strings.Count(sp.BelowRegions[i], ".") <= 1 {
				want += n
			}
		}
		below += len(sp.BelowRegions)
		if num, _ := shareIn(sp, ds, options{}); num != want {
			t.Errorf("%s: the figure counts %d records, want %d (listed and below the bar)",
				sp.ScientificName, num, want)
		}
	}
	if below == 0 {
		t.Fatal("no species has a region below the bar; the table was built without them")
	}
	if emu == nil {
		t.Fatal("Emu is not drawn")
	}
	if num, _ := shareIn(emu, ds, options{}); num == 0 {
		t.Error("Emu's figure is zero; its Texas records are below the bar and must still count")
	}
}

// TestExoticsAreOffTheIndexAndListed asserts app.escapedBirdsListedAndServed's second to fourth
// assertions over the real dataset: no flagged bird reaches the index or its
// family control, /excluded lists every one with its reason and a link, and
// each keeps a detail page that says why it is not on the index.
//
// Verifies: decisions.escapedBirdsOffIndex, app.escapedBirdsListedAndServed
func TestExoticsAreOffTheIndexAndListed(t *testing.T) {
	ds := realDataset(t)
	srv, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	var exotic []*dataset.Species
	famAll, famExotic := map[string]int{}, map[string]int{}
	for i := range ds.Species {
		sp := &ds.Species[i]
		famAll[sp.Family]++
		if sp.Exotic != "" {
			exotic = append(exotic, sp)
			famExotic[sp.Family]++
		}
	}
	if len(exotic) < 30 {
		t.Fatalf("only %d flagged species in the dataset; the check has too little to assert", len(exotic))
	}

	_, idx := get(t, srv, "/?month=all&show=all")
	if !strings.Contains(idx, `href="/excluded"`) {
		t.Error("the home page does not link to /excluded")
	}
	tiles := 0
	for _, sp := range exotic {
		if strings.Contains(idx, `id="`+tileAnchor(sp.ID)+`"`) {
			tiles++
			t.Errorf("%s is flagged exotic but has a tile on the home page", sp.ScientificName)
		}
	}
	// The count the page reports leaves them out too.
	shown := len(ds.Species) - len(exotic)
	if want := fmt.Sprintf("distribution of all %d birds", shown); !strings.Contains(stripTags(idx), want) {
		t.Errorf("the home page does not report %q; flagged birds are still being counted", want)
	}
	gone := 0
	for fam, n := range famExotic {
		if n == famAll[fam] {
			gone++
			if strings.Contains(idx, "family="+fam) {
				t.Errorf("family %s holds only flagged birds but is still offered", fam)
			}
		}
	}
	if gone == 0 {
		t.Error("no family is made only of flagged birds; the family check asserted nothing")
	}

	code, list := get(t, srv, "/excluded")
	if code != http.StatusOK {
		t.Fatalf("/excluded answers %d", code)
	}
	for _, sp := range exotic {
		if !strings.Contains(list, `href="/species/`+sp.ID+`"`) {
			t.Errorf("/excluded does not link %s", sp.ScientificName)
		}
		if !strings.Contains(list, html.EscapeString(sp.Exotic)) {
			t.Errorf("/excluded does not give %s's reason", sp.ScientificName)
		}
		code, page := get(t, srv, "/species/"+sp.ID)
		if code != http.StatusOK {
			t.Errorf("/species/%s answers %d; a bird off the home page keeps its page", sp.ID, code)
			continue
		}
		if !strings.Contains(page, "Not on the home page") || !strings.Contains(page, html.EscapeString(sp.Exotic)) ||
			!strings.Contains(page, `href="/excluded"`) {
			t.Errorf("/species/%s does not say it is off the home page, why, and where the list is", sp.ID)
		}
	}
	// An ordinary bird says none of it.
	if _, plain := get(t, srv, "/species/amerob"); strings.Contains(plain, "Not on the home page") {
		t.Error("American Robin's page says it is not on the home page")
	}
}

// TestReadersAreToldItIsAStickFigure pins the reader-facing term. On the
// pages a reader sees, the drawing is a stick figure, and the only
// "diagram" left is the link to the data-pipeline diagram, which product.pipelineDiagram owns.
// Visible text only: class names, template comments, and the code keep
// "diagram", by design.
//
// Verifies: app.readersToldStickFigure
func TestReadersAreToldItIsAStickFigure(t *testing.T) {
	s := newTestServer(t)
	strip := []*regexp.Regexp{
		regexp.MustCompile(`(?s)<!--.*?-->`),
		regexp.MustCompile(`(?s)<script.*?</script>`),
		regexp.MustCompile(`(?s)<style.*?</style>`),
		regexp.MustCompile(`(?s)<a href="/docs/pipeline">.*?</a>`),
		regexp.MustCompile(`<[^>]+>`),
	}
	visible := func(page string) string {
		for _, re := range strip {
			page = re.ReplaceAllString(page, " ")
		}
		return html.UnescapeString(page)
	}
	word := regexp.MustCompile(`(?i)\bdiagrams?\b`)
	for _, path := range []string{"/?month=all&show=all", "/species/amerob"} {
		text := visible(mustGet(t, s, path))
		for _, m := range word.FindAllStringIndex(text, -1) {
			lo, hi := max(0, m[0]-40), min(len(text), m[1]+40)
			t.Errorf("%s says %q to readers; the drawing is a stick figure (decisions.stickFigure)",
				path, strings.Join(strings.Fields(text[lo:hi]), " "))
		}
	}
	if !strings.Contains(visible(mustGet(t, s, "/?month=all&show=all")), "stick figure") {
		t.Error("the index never calls the drawing a stick figure")
	}
	if !strings.Contains(visible(mustGet(t, s, "/docs/using")), "stick figure") {
		t.Error("the using guide never calls the drawing a stick figure")
	}
}

// TestStaticServesAssetsOnly checks that /static/ serves the files a page
// loads and never a page template or a directory listing. The templates sit in
// the same embedded directory as the stylesheet, and a plain file server over
// it served each one's Go template source as an HTML page, plus index.html's
// source for the bare directory. Found by enumerating the server's routes for
// the web pages WCAG applies to; no link leads there, so a crawl would not.
//
// Verifies: app.staticServesAssetsOnly
func TestStaticServesAssetsOnly(t *testing.T) {
	s := newTestServer(t)
	for _, p := range []string{"/static/", "/static/next.html", "/static/detail.html",
		"/static/shared.html", "/static/docs.html", "/static/undrawn.html"} {
		if code, body := get(t, s, p); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404; it serves %.40q", p, code, body)
		}
	}
	for _, p := range []string{"/static/styles.css", "/static/favicon.svg"} {
		if code, _ := get(t, s, p); code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200; a page loads it", p, code)
		}
	}
}

// TestFoldedFigureExplained asserts the detail page says why a folded-neck bird's figure is shorter
// than the total length labeled beneath it, with that bird's own numbers, and that a bird drawn at
// full extent says nothing of the kind.
//
// Verifies: app.foldedFigureExplained
func TestFoldedFigureExplained(t *testing.T) {
	s := newTestServer(t)
	_, heron := get(t, s, "/species/greblu")
	sp := s.byID["greblu"]
	u := unitsFor(false, sp.Mass.Value)
	for _, want := range []string{
		"drawn as an S",
		u.format(sp.Segments.Neck.Value, view.ByLength) + " neck",
		"total length of " + u.format(sp.TotalLength.Value, view.ByLength),
	} {
		if !strings.Contains(heron, want) {
			t.Errorf("a heron's detail page does not say %q", want)
		}
	}
	_, crow := get(t, s, "/species/amecro")
	if strings.Contains(crow, "drawn as an S") {
		t.Error("a straight-necked bird's page explains a fold it does not have")
	}
}

// TestInnerSpanIsDerived asserts the crossbar's inner segment as product.labeledDetailDiagram
// states it: named Inner on the tile and Inner span in the table, the wingspan less two chords, always marked estimated with a
// tooltip saying it is derived and from what, and left out where twice the chord reaches the
// wingspan, where the drawing does not split the bar.
//
// Verifies: app.innerSpanDerived
func TestInnerSpanIsDerived(t *testing.T) {
	sp := findSpecies(t, "greblu")
	if sp.WingChord.Value <= 0 || 2*sp.WingChord.Value >= sp.Wingspan.Value {
		t.Fatal("the fixture's chords no longer split its wingspan; pick another bird")
	}
	inner := regexp.MustCompile(`<span class="est" title="([^"]*)"><span class="k k-wing">Inner</span> ([^<]+)</span>`)
	body := mustGet(t, newTestServer(t), "/species/greblu?units=metric")
	m := inner.FindStringSubmatch(body)
	if m == nil {
		t.Fatal("the species page's tile has no Inner marked estimated")
	}
	one := unitsFor(true, sp.Mass.Value)
	if want := one.format(sp.Wingspan.Value-2*sp.WingChord.Value, view.ByLength); m[2] != want {
		t.Errorf("the Inner reads %q, want the wingspan less two chords, %q", m[2], want)
	}
	title := html.UnescapeString(m[1])
	if !strings.Contains(title, "Derived: ") || !strings.Contains(title, "wingspan") || !strings.Contains(title, "chord") {
		t.Errorf("the Inner's tooltip is %q; it says the value is derived, from the wingspan and the chord", title)
	}
	if row, ok := metricsOf(t, body)["Inner span"]; !ok || !strings.HasSuffix(row, "|derived") {
		t.Errorf("the measurements table's Inner span row is %q, want one marked derived", row)
	}
	if home := mustGet(t, newTestServer(t), "/?units=metric"); !inner.MatchString(home) {
		t.Error("the home page's tiles carry no Inner marked estimated")
	}

	// Where the chords meet, the bar is drawn whole and there is no inner span to name.
	whole := *sp
	whole.WingChord.Value = whole.Wingspan.Value / 2
	g := view.Layout(&whole, whole.TotalLength.Value, whole.Wingspan.Value, tileBox)
	if tl := newTile(&whole, g, tileBox, one, ""); tl.InnerStr != "" {
		t.Errorf("chords meeting at the axis: the tile still names an Inner of %s", tl.InnerStr)
	}
}

// TestTileValuesNameTheirSource asserts that every value on a tile says where it came from in its
// tooltip, measured ones included: a measured value names its dataset, a near-match its donor,
// and a modeled one its model. Until 2026-11-01 only values that were not measured had one, so a
// reader could learn where an estimate came from and not where a measurement did.
//
// Verifies: app.tileValuesNameTheirSource
func TestTileValuesNameTheirSource(t *testing.T) {
	sp := findSpecies(t, "greblu")
	body := mustGet(t, newTestServer(t), "/species/greblu?units=metric")
	tile := mustMatch(t, body, `(?s)(<div class="tile big">.*?<div class="lo">)`, "the species page's tile")
	said := map[string]string{}
	for _, m := range regexp.MustCompile(`<span(?: class="(?:ml )?est")?(?: class="ml")?(?: title="([^"]*)")?[^>]*>(?:<span class="k [^"]*">)?([A-Z][a-z]+)(?:</span>)? [^<]+</span>`).FindAllStringSubmatch(tile, -1) {
		said[m[2]] = html.UnescapeString(m[1])
	}
	for name, m := range map[string]dataset.Metric{
		"Length": sp.TotalLength, "Bill": sp.Segments.Bill, "Head": sp.Segments.Head, "Neck": sp.Segments.Neck,
		"Body": sp.Segments.Body, "Tail": sp.Segments.Tail, "Wingspan": sp.Wingspan, "Chord": sp.WingChord, "Mass": sp.Mass,
	} {
		title, ok := said[name]
		switch {
		case !ok:
			t.Errorf("the tile names no %s", name)
		case title == "":
			t.Errorf("%s (%s) has no tooltip saying where it came from", name, m.Prov.Kind)
		case m.Prov.Kind == dataset.Measured && !strings.Contains(title, "Measured, from "+m.Prov.Source):
			t.Errorf("%s is measured, and its tooltip is %q; it names its source, %q", name, title, m.Prov.Source)
		}
	}
	if !slices.ContainsFunc([]dataset.Metric{sp.TotalLength, sp.Segments.Bill, sp.Segments.Tail, sp.Wingspan, sp.WingChord, sp.Mass},
		func(m dataset.Metric) bool { return m.Prov.Kind == dataset.Measured }) {
		t.Fatal("the fixture has no measured value, so this test cannot see a measured tooltip; pick another bird")
	}
	// A measurement filed under another name says so, so the claim can be checked (product.provenancePerMetric).
	filed := dataset.Provenance{Kind: dataset.Measured, Source: "AVONET v7, sheet AVONET1_BirdLife", SourceTaxon: "Charadrius nivosus"}
	if got := provenanceTip(filed, "Anarhynchus nivosus"); got != "measured, from AVONET v7, sheet AVONET1_BirdLife, filed as Charadrius nivosus" {
		t.Errorf("a measurement filed under an older name has the tooltip %q", got)
	}
	if got := provenanceTip(filed, "Charadrius nivosus"); strings.Contains(got, "filed as") {
		t.Errorf("a measurement filed under the species' own name has the tooltip %q; it repeats the name", got)
	}
	near := dataset.Provenance{Kind: dataset.NearMatch, Source: "AVONET v7", SourceTaxon: "Sturnella magna"}
	if got := provenanceTip(near, "Sturnella neglecta"); !strings.Contains(got, "Sturnella magna") || !strings.Contains(got, "AVONET v7") {
		t.Errorf("a near-match's tooltip is %q; it names the donor and the source", got)
	}
}

// definitionsFromRequirement reads product.everydayDefinitions's table, so the pages are checked against
// the requirement's own words rather than a copy of them.
func definitionsFromRequirement(t *testing.T) map[string]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "river", "requirements", "local", "product", "measurements.md"))
	if err != nil {
		t.Fatal(err)
	}
	sec := string(b)[strings.Index(string(b), "## everydayDefinitions"):]
	sec = sec[:strings.Index(sec[3:], "\n## ")+3]
	defs := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\| ([A-Z][A-Za-z, ]+) \| ([^|]+\.) \|`).FindAllStringSubmatch(sec, -1) {
		for _, name := range strings.Split(m[1], ", ") {
			defs[name] = strings.TrimSpace(m[2])
		}
	}
	if len(defs) < 10 {
		t.Fatalf("read %d definitions from product.everydayDefinitions; the table has moved or changed shape", len(defs))
	}
	return defs
}

// TestTooltipsSayWhatEachMeasures asserts product.everydayDefinitions: every measurement's tooltip on the
// species page's tile begins with its plain definition and then says where the value came from;
// each row of the measurements table begins with it too; and the guide lists every one.
//
// Verifies: app.everydayDefinitionsShown
func TestTooltipsSayWhatEachMeasures(t *testing.T) {
	defs := definitionsFromRequirement(t)
	body := mustGet(t, newTestServer(t), "/species/greblu?units=metric")
	tile := mustMatch(t, body, `(?s)(<div class="tile big">.*?<div class="lo">)`, "the species page's tile")
	titles := map[string]string{}
	for _, m := range regexp.MustCompile(`<span(?: class="(?:ml )?(?:est|ml)")? title="([^"]*)"[^>]*>(?:<span class="k [^"]*">)?([A-Z][a-z]+)(?:</span>)? [^<]+</span>`).FindAllStringSubmatch(tile, -1) {
		titles[m[2]] = html.UnescapeString(m[1])
	}
	for _, name := range []string{"Length", "Bill", "Head", "Neck", "Body", "Tail", "Wingspan", "Inner", "Chord", "Mass"} {
		title, ok := titles[name]
		switch {
		case !ok:
			t.Errorf("the tile names no %s with a tooltip", name)
		case !strings.HasPrefix(title, defs[name]+" "):
			t.Errorf("%s's tooltip is %q; it begins with its definition, %q", name, title, defs[name])
		case len(title) <= len(defs[name])+1:
			t.Errorf("%s's tooltip is only its definition; where the value came from follows it", name)
		}
	}
	label := map[string]string{"Total length": "Length", "Wing chord": "Chord", "Inner span": "Inner"}
	table := body[strings.Index(body, `<table class="prov metrics">`):]
	table = table[:strings.Index(table, "</table>")]
	rows := regexp.MustCompile(`(?s)<th>([^<]+)</th>.*?<td class="d">([^<]*)</td>`).FindAllStringSubmatch(table, -1)
	if len(rows) < 9 {
		t.Fatalf("read %d rows of the measurements table", len(rows))
	}
	for _, r := range rows {
		name := r[1]
		if n, ok := label[name]; ok {
			name = n
		}
		if d := html.UnescapeString(r[2]); !strings.HasPrefix(d, defs[name]+" ") {
			t.Errorf("the table's %s row reads %q; it begins with the definition, %q", r[1], d, defs[name])
		}
	}
	guide, err := docs.Files.ReadFile("using.md")
	if err != nil {
		t.Fatal(err)
	}
	flat := strings.Join(strings.Fields(string(guide)), " ")
	for name, d := range defs {
		if !strings.Contains(flat, d) {
			t.Errorf("the guide does not define %s as %q", name, d)
		}
	}
}

// TestFoundBirdLinksToItsPage asserts the find list's names link to their species pages, keeping
// the units and names the home page draws with, so one bird's measurements need no pin
// (product.nextView).
//
// Verifies: app.nextViewDrawsOneSet
func TestFoundBirdLinksToItsPage(t *testing.T) {
	body := mustGet(t, newTestServer(t), "/?find=crow&units=metric&names=world&month=all")
	finds := body[strings.Index(body, `<div class="finds"`):]
	finds = finds[:strings.Index(finds, "</div>")]
	if !strings.Contains(finds, `<a class="sp" href="/species/amecro?names=world&amp;units=metric">Crow American</a>`) {
		t.Errorf("the find list does not link American Crow (in the fixture's world names, Crow American) to its species page:\n%s", finds)
	}
}

// countyDataset is the test dataset with one California county, Los Angeles, which holds the
// hummingbird and not the stilt (decisions.countyListingRule), held apart as the ingest leaves it
// (decisions.countiesServedApart).
func countyDataset() (*dataset.Dataset, *dataset.Counties) {
	ds := testDataset()
	la := dataset.County{ID: "USA.5.19_1", Name: "Los Angeles", State: "USA.5_1", Total: 400000,
		Monthly: [12]int64{33337, 33333, 33333, 33333, 33333, 33333, 33333, 33333, 33333, 33333, 33333, 33333}}
	return ds, testCounties(ds, []dataset.County{la}, map[string]map[string][12]int64{
		"USA.5.19_1": {"annhum": {250, 250, 250, 250, 250, 250, 250, 250, 250, 250, 250, 250}},
	})
}

// testCounties builds the counties for a test: each county's listed species, by id, with their
// twelve monthly counts.
func testCounties(ds *dataset.Dataset, counties []dataset.County, listed map[string]map[string][12]int64) *dataset.Counties {
	c := &dataset.Counties{Counties: counties, Entries: make([][]dataset.CountyEntry, len(counties))}
	idx := map[string]int{}
	for i := range ds.Species {
		idx[ds.Species[i].ID] = i
		c.Species = append(c.Species, ds.Species[i].ScientificName)
	}
	for k, ct := range counties {
		for id, months := range listed[ct.ID] {
			e, err := dataset.NewCountyEntry(idx[id], months, false, [12]bool{})
			if err != nil {
				panic(err)
			}
			c.Entries[k] = append(c.Entries[k], e)
		}
	}
	if err := c.Index(); err != nil {
		panic(err)
	}
	return c
}

// TestCountyIsARegion asserts a county works as a region by its GADM code (product.regionAndMonthFilter,
// decisions.countyListingRule): it lists only the birds listed there, names itself with its state's
// code, gives each bird its own share of the county's records, and is never counted twice, neither
// in "every region" nor alongside its own state.
//
// Verifies: app.countyListingApplied
func TestCountyIsARegion(t *testing.T) {
	countiesOn(t)
	s, err := newServer(countyDataset())
	if err != nil {
		t.Fatal(err)
	}
	p := nextAt(s, "/?show=all&month=all&region=USA.5.19_1")
	if !hasTile(p, "annhum") || hasTile(p, "blasti") {
		t.Errorf("Los Angeles draws %v; want the hummingbird and not the stilt, which is only statewide", tileIDs(p))
	}
	if !strings.Contains(p.Title, "Los Angeles, CA") {
		t.Errorf("the heading reads %q; a county is named with its state's code", p.Title)
	}
	share := func(path string) string {
		_, body := get(t, s, path)
		seg := tileOf(t, body, "annhum")
		m := regexp.MustCompile(`<b>1 in ([\d,]+)</b>`).FindStringSubmatch(seg)
		if m == nil {
			t.Fatalf("%s: no share on the hummingbird's tile", path)
		}
		return m[1]
	}
	if got := share("/?show=all&month=all&region=USA.5.19_1"); got != "133" {
		t.Errorf("the hummingbird in Los Angeles is 1 in %s; want 1 in 133, 3,000 of 400,000", got)
	}
	plain, err := newServer(testDataset(), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(t, plain, "/?show=all&month=all")
	want := regexp.MustCompile(`<b>1 in ([\d,]+)</b>`).FindStringSubmatch(tileOf(t, body, "annhum"))[1]
	if got := share("/?show=all&month=all"); got != want {
		t.Errorf("across every region the hummingbird is 1 in %s with the county and 1 in %s without; a county must not count twice", got, want)
	}
	if got, alone := share("/?show=all&month=all&region=USA.5_1&region=USA.5.19_1"), share("/?show=all&month=all&region=USA.5_1"); got != alone {
		t.Errorf("California with Los Angeles gives 1 in %s, California alone 1 in %s; the county is inside its state", got, alone)
	}
}

// TestCountiesInSeveralStatesByAddress asserts decisions.countiesServedApart's third point: the County
// setting offers one state's counties, but an address naming counties in two states is answered,
// listing the birds either county lists and dividing by both counties' records.
//
// Verifies: app.countyListingApplied
func TestCountiesInSeveralStatesByAddress(t *testing.T) {
	countiesOn(t)
	ds, cs := countyDataset()
	philadelphia := dataset.County{ID: "USA.39.51_1", Name: "Philadelphia", State: "USA.39_1", Total: 200000,
		Monthly: [12]int64{0: 200000}}
	cs = testCounties(ds, append(cs.Counties, philadelphia), map[string]map[string][12]int64{
		"USA.5.19_1":  {"annhum": {0: 3000}},
		"USA.39.51_1": {"amecro": {0: 600}},
	})
	s, err := newServer(ds, cs)
	if err != nil {
		t.Fatal(err)
	}
	const both = "/?show=all&month=all&region=USA.5.19_1&region=USA.39.51_1"
	p := nextAt(s, both)
	if !hasTile(p, "annhum") || !hasTile(p, "amecro") || hasTile(p, "blasti") || hasTile(p, "amerob") {
		t.Errorf("Los Angeles and Philadelphia draw %v; want the hummingbird and the crow, each listed in one", tileIDs(p))
	}
	_, body := get(t, s, both)
	for id, want := range map[string]string{"annhum": "200", "amecro": "1,000"} {
		m := regexp.MustCompile(`<b>1 in ([\d,]+)</b>`).FindStringSubmatch(tileOf(t, body, id))
		if m == nil || m[1] != want {
			t.Errorf("%s across both counties reads %v; want 1 in %s, of the two counties' 600,000 records", id, m, want)
		}
	}
}

// TestSpeciesPageCountsCounties asserts decisions.countiesServedApart's second point: with counties served,
// a bird's page names each state with how many of its counties list the bird out of how many it
// has, and a state without counties as before; without them the row is unchanged.
//
// Verifies: app.countyListingApplied
func TestSpeciesPageCountsCounties(t *testing.T) {
	plain, err := newServer(countyDataset())
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(t, plain, "/species/annhum")
	if !strings.Contains(body, `>California</a>`) || !strings.Contains(body, `>Oregon</a>`) || strings.Contains(body, `class="regfrac"`) {
		t.Errorf("without -counties the hummingbird's regions do not list California and Oregon without county fractions")
	}
	countiesOn(t)
	ds, cs := countyDataset()
	cs = testCounties(ds, append(cs.Counties, dataset.County{ID: "USA.5.37_1", Name: "San Diego", State: "USA.5_1",
		Total: 300000, Monthly: [12]int64{0: 300000}}), map[string]map[string][12]int64{
		"USA.5.19_1": {"annhum": {0: 3000}}})
	s, err := newServer(ds, cs)
	if err != nil {
		t.Fatal(err)
	}
	_, body = get(t, s, "/species/annhum")
	if !strings.Contains(body, `>California <span class="regfrac">1/2</span></a>`) || !strings.Contains(body, `>Oregon</a>`) {
		t.Errorf("with counties the hummingbird's regions do not show California 1/2 and Oregon inline in .regchip")
	}
}

// countiesOn serves counties for one test, as the server's -counties flag does.
func countiesOn(t *testing.T) {
	t.Helper()
	old := countiesEnabled
	countiesEnabled = true
	t.Cleanup(func() { countiesEnabled = old })
}

// TestCountiesOffByDefault asserts decisions.countiesBehindFlag: without -counties the server serves no county, though
// the dataset carries them. A county's code resolves to nothing, there is no County setting, and
// every figure is what it was without county data, so no county is counted alongside its state.
//
// Verifies: app.countyListingApplied
func TestCountiesOffByDefault(t *testing.T) {
	if countiesEnabled {
		t.Fatal("counties are served by default; they are behind -counties until every supported region has them")
	}
	s, err := newServer(countyDataset())
	if err != nil {
		t.Fatal(err)
	}
	plain, err := newServer(testDataset(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := nextAt(s, "/?show=all&month=all&region=USA.5.19_1"); len(p.Tiles) != len(nextAt(plain, "/?show=all&month=all").Tiles) {
		t.Errorf("a county's address narrows the birds to %d without -counties; it should resolve to nothing", len(p.Tiles))
	}
	for _, c := range nextAt(s, "/?region=USA.5_1").Controls {
		if c.Label == "County" {
			t.Error("a County setting appears without -counties")
		}
	}
	if _, body := get(t, s, "/places.json"); strings.Contains(body, "USA.5.19_1") {
		t.Error("/places.json serves counties without -counties")
	}
	for _, path := range []string{"/?show=all&month=all", "/?show=all&month=all&region=USA.5_1"} {
		_, a := get(t, s, path)
		_, b := get(t, plain, path)
		re := regexp.MustCompile(`<b>1 in ([\d,]+)</b>`)
		if x, y := re.FindStringSubmatch(tileOf(t, a, "annhum")), re.FindStringSubmatch(tileOf(t, b, "annhum")); x == nil || y == nil || x[1] != y[1] {
			t.Errorf("%s: the hummingbird reads %v with county data and %v without; without -counties they must agree", path, x, y)
		}
	}
}

// TestPlaceAndMonthsAreNotJoinedByAComma asserts product.shareOfRecords's punctuation: a county, named
// with its state's code, takes its months in parentheses, not after another comma, and a list of
// counties is separated by semicolons while a list of states keeps its commas.
//
// Verifies: app.countyListingApplied
func TestPlaceAndMonthsAreNotJoinedByAComma(t *testing.T) {
	countiesOn(t)
	ds := testDataset()
	// June figures for the county, so a June share has something to divide by.
	c := testCounties(ds, []dataset.County{{ID: "USA.5.19_1", Name: "Los Angeles", State: "USA.5_1",
		Total: 40000, Monthly: [12]int64{5: 40000}}}, map[string]map[string][12]int64{
		"USA.5.19_1": {"annhum": {5: 300}}})
	s, err := newServer(ds, c)
	if err != nil {
		t.Fatal(err)
	}
	_, body := get(t, s, "/?pin=annhum&show=pinned&region=USA.5.19_1&month=Jun")
	tile := html.UnescapeString(stripTags(body))
	if !strings.Contains(tile, "in Los Angeles, CA (Jun)") || strings.Contains(tile, "CA, Jun") {
		t.Error("the hummingbird's share line does not read \"in Los Angeles, CA (Jun)\"; the month goes in parentheses after the county")
	}
	if got := nextList([]string{"Bronx, NY", "Kings, NY", "New York, NY", "Queens, NY", "Richmond, NY"}); got != "Bronx, NY; Kings, NY; New York, NY; or 2 more" {
		t.Errorf("five counties list as %q; items with commas are separated by semicolons", got)
	}
	if got := nextList([]string{"Bronx, NY", "Kings, NY"}); got != "Bronx, NY or Kings, NY" {
		t.Errorf("two counties list as %q", got)
	}
	if got := nextList([]string{"California", "Oregon", "Washington"}); got != "California, Oregon, or Washington" {
		t.Errorf("three states list as %q; a list without commas in its items keeps them", got)
	}
}

// TestExtinctAndUnmeasuredPages asserts app.extinctAndUnmeasuredMarked: drawn extinct,
// possibly-extinct, and extinct-in-the-wild birds carry their label in tile notes (without adding a
// second badge) and in the detail view's Status row; undrawn extinct and unmeasured species answer
// 404 without occurrence counts; and an unregioned dataset defaults / to Length order.
//
// Verifies: app.extinctAndUnmeasuredMarked.
func TestExtinctAndUnmeasuredPages(t *testing.T) {
	ds := testDataset()
	ds.RegionTotals = nil
	ds.RegionMonthlyTotals = nil
	for i := range ds.Species {
		ds.Species[i].Regions = nil
		ds.Species[i].RegionCounts = nil
		ds.Species[i].RegionMonths = nil
		ds.Species[i].Commonest = nil
	}
	ds.Species[0].Extinct = "extinct"
	ds.Species[1].Extinct = "possibly-extinct"
	ds.Species[2].Extinct = "extinct-in-the-wild"
	ds.Undrawn = append(ds.Undrawn,
		dataset.Undrawn{
			ID:             "dodo1",
			Names:          map[dataset.Locale]string{dataset.LocaleNA: "Dodo", dataset.LocaleWorld: "Dodo"},
			ScientificName: "Raphus cucullatus",
			Status:         "extinct",
			Extinct:        "extinct",
		},
		dataset.Undrawn{
			ID:             "unmeas1",
			Names:          map[dataset.Locale]string{dataset.LocaleNA: "Unmeasured Bird", dataset.LocaleWorld: "Unmeasured Bird"},
			ScientificName: "Avis ignota",
			Status:         "unmeasured",
			Extinct:        "possibly-extinct",
		},
	)
	s, err := newServer(ds, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Empty RegionTotals defaults Order by to Length and orders tiles shortest first.
	p := nextAt(s, "/")
	for i := 1; i < len(p.Tiles); i++ {
		if p.Tiles[i-1].S.TotalLength.Value > p.Tiles[i].S.TotalLength.Value {
			t.Fatalf("unregioned default tiles not sorted ascending by length: tile %d (%s %.1f) > tile %d (%s %.1f)",
				i-1, p.Tiles[i-1].S.ID, p.Tiles[i-1].S.TotalLength.Value, i, p.Tiles[i].S.ID, p.Tiles[i].S.TotalLength.Value)
		}
	}
	_, home := get(t, s, "/")
	if !strings.Contains(home, "<b>Order by</b> length ↑") {
		t.Errorf("unregioned home page summary does not default to \"Order by length ↑\"")
	}
	if !strings.Contains(home, "No data for these regions yet") {
		t.Errorf("unregioned home page tiles do not show \"No data for these regions yet\"")
	}
	// Drawn extinct, possibly-extinct, and extinct-in-the-wild marks in tile notes, with only one badge.
	for i, want := range []string{"Extinct", "Possibly extinct", "Extinct in the wild"} {
		tileHTML := tileOf(t, home, ds.Species[i].ID)
		if !strings.Contains(tileHTML, `class="seam"`) || !strings.Contains(tileHTML, want) {
			t.Errorf("tile %s missing %q in .notes: %s", ds.Species[i].ID, want, tileHTML)
		}
		if n := strings.Count(tileHTML, `class="badge"`); n != 1 {
			t.Errorf("tile %s has %d .badge elements; product.tileContents allows 1", ds.Species[i].ID, n)
		}
	}
	// Drawn detail page includes Status row alongside Category table.
	_, det := get(t, s, "/species/"+ds.Species[0].ID)
	if !strings.Contains(det, "<th>Status</th>") || !strings.Contains(det, "Extinct") || !strings.Contains(det, "AviList v2025b") {
		t.Errorf("detail page for drawn extinct bird lacks Status row: %s", det)
	}

	// Undrawn extinct and unmeasured pages at 404 with zero fabricated counts.
	for _, tc := range []struct {
		id     string
		want   []string
		absent []string
	}{
		{
			id:     "dodo1",
			want:   []string{"Dodo", "Raphus cucullatus", `class="badge st-extinct">extinct`, "AVONET"},
			absent: []string{"0 episodes", "Recorded in", "diagram"},
		},
		{
			id:     "unmeas1",
			want:   []string{"Unmeasured Bird", "Avis ignota", `class="badge st-unmeasured">unmeasured`, "possibly extinct", "AVONET"},
			absent: []string{"0 episodes", "Recorded in", "diagram"},
		},
	} {
		t.Run(tc.id, func(t *testing.T) {
			code, body := get(t, s, "/species/"+tc.id)
			if code != http.StatusNotFound {
				t.Errorf("GET /species/%s = %d, want 404", tc.id, code)
			}
			for _, w := range tc.want {
				if !strings.Contains(body, w) {
					t.Errorf("missing %q on /species/%s:\n%s", w, tc.id, body)
				}
			}
			for _, a := range tc.absent {
				if strings.Contains(strings.ToLower(body), strings.ToLower(a)) {
					t.Errorf("unexpected %q on /species/%s", a, tc.id)
				}
			}
		})
	}
}

// TestSpeciesPageRegionListAndEBirdMap asserts decisions.speciesPageRegionListAndMap
// (#22): species pages render full-name non-wrapping region chips grouped by
// zone, keep subdivision/county fractions attached inside each chip, explain
// the threshold and fraction clearly, and link to eBird's interactive range map.
func TestSpeciesPageRegionListAndEBirdMap(t *testing.T) {
	ds := realDataset(t)
	s, err := newServer(ds, nil)
	if err != nil {
		t.Fatalf("newServer: %v", err)
	}
	code, body := get(t, s, "/species/amerob")
	if code != http.StatusOK {
		t.Fatalf("GET /species/amerob = %d, want 200", code)
	}
	for _, want := range []string{
		`class="rangemap"`,
		`class="rm-hit"`,
		`class="regdet"`,
		`class="reglist"`,
		`class="regzone"`,
		`class="regchip" href="/?region=USA.33_1"`,
		`New York`,
		`at least 1 in 1,000,000`,
		`href="https://ebird.org/map/amerob"`,
		`eBird range map`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/species/amerob missing %q", want)
		}
	}
	// Under -counties, the fraction sits inside .regchip alongside its parent region.
	countiesOn(t)
	cds, cs := countyDataset()
	cs = testCounties(cds, append(cs.Counties, dataset.County{ID: "USA.5.37_1", Name: "San Diego", State: "USA.5_1",
		Total: 300000, Monthly: [12]int64{0: 300000}}), map[string]map[string][12]int64{
		"USA.5.19_1": {"annhum": {0: 3000}}})
	csrv, err := newServer(cds, cs)
	if err != nil {
		t.Fatalf("newServer with counties: %v", err)
	}
	_, cbody := get(t, csrv, "/species/annhum")
	if !strings.Contains(cbody, `class="regfrac">1/2</span>`) || !strings.Contains(cbody, `fractions (e.g. 51/51) show how many counties`) {
		t.Errorf("county species page missing inline .regfrac or fraction explanation")
	}
}
