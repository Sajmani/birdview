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
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"birdview/internal/dataset"
	"birdview/internal/month"
)

// fixNextClock sets /next's clock to a day in m for the rest of the test.
func fixNextClock(t *testing.T, m time.Month) {
	t.Helper()
	old := nextClock
	nextClock = func() time.Time { return time.Date(2026, m, 15, 12, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { nextClock = old })
}

func nextAt(s *server, target string) nextData {
	return s.nextPage(httptest.NewRequest(http.MethodGet, target, nil))
}

func tileIDs(p nextData) []string {
	var out []string
	for _, t := range p.Tiles {
		out = append(out, t.S.ID)
	}
	return out
}

// TestNextLandingIsThisMonthByFrequency checks / with no filter: every
// bird, of every month, or the months the address names, most often
// recorded first.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextLandingIsThisMonthByFrequency(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	old := nextCap
	nextCap = 5000 // every bird drawn, so every admitted bird can be looked for
	t.Cleanup(func() { nextCap = old })
	for _, c := range []struct {
		target string
		months []int
	}{
		{"/", nil},
		{"/?month=Oct", []int{9}},
		{"/?month=May", []int{4}},
		{"/?month=May&month=Jun", []int{4, 5}},
		{"/?month=all", nil},
	} {
		opt := nextOptions(httptest.NewRequest(http.MethodGet, "/", nil))
		opt.HasMonths = c.months != nil
		opt.Months = map[int]bool{}
		for _, m := range c.months {
			opt.Months[m] = true
		}
		want, _ := s.filterSpecies(opt)
		p := nextAt(s, c.target)
		if p.Count != len(want) {
			t.Errorf("%s: %d birds, the month filter admits %d", c.target, p.Count, len(want))
		}
		got := map[string]bool{}
		for _, id := range tileIDs(p) {
			got[id] = true
		}
		for _, sp := range want {
			if !got[sp.ID] {
				t.Errorf("%s: %s is admitted but not shown", c.target, sp.ID)
				break
			}
		}
		prev := math.Inf(1)
		for _, tl := range p.Tiles {
			num, den := shareIn(tl.S, s.ds, opt)
			f := 0.0
			if den > 0 {
				f = float64(num) / float64(den)
			}
			if f > prev+1e-15 {
				t.Errorf("%s: %s (%.6f) follows a bird at %.6f; want most often recorded first", c.target, tl.S.ID, f, prev)
				break
			}
			prev = f
		}
	}
	if a, b := nextAt(s, "/?month=Oct").Count, nextAt(s, "/").Count; a >= b {
		t.Errorf("month=Oct shows %d birds and / %d; the month does not narrow", a, b)
	}
	if a, b := nextAt(s, "/").Count, nextAt(s, "/?month=all").Count; a != b {
		t.Errorf("/ shows %d birds and month=all %d; want every month by default", a, b)
	}
	for _, c := range nextAt(s, "/").Controls {
		if c.Label == "Show" {
			t.Error("the count line still has a Show setting")
		}
	}
	if c := nextAt(s, "/").Controls; len(c) < 2 || c[0].Label != "Birds" || c[1].Label != "Order by" || !strings.HasPrefix(c[1].Value, "frequency") {
		t.Errorf("the count line starts with %v; want Birds, then Order by frequency", c[:2])
	}
}

// TestNextDrawsOneScale checks that every bird / shows is drawn at the
// same pixels per millimeter, the longest bird's, whatever the order.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextDrawsOneScale(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	for _, target := range []string{"/", "/?by=frequency", "/?family=Ardeidae&family=Trochilidae", "/?month=all&by=mass"} {
		p := nextAt(s, target)
		if len(p.Tiles) < 2 {
			t.Fatalf("%s: %d birds; too few to compare", target, len(p.Tiles))
		}
		var longest *dataset.Species
		for _, tl := range p.Tiles {
			if longest == nil || tl.S.TotalLength.Value > longest.TotalLength.Value {
				longest = tl.S
			}
		}
		want := p.Tiles[0].Geom.PxPerMm
		for _, tl := range p.Tiles {
			if math.Abs(tl.Geom.PxPerMm-want) > 1e-9 {
				t.Errorf("%s: %s is drawn at %.5f px/mm, %s at %.5f", target, tl.S.ID, tl.Geom.PxPerMm, p.Tiles[0].S.ID, want)
				break
			}
		}
		for _, tl := range p.Tiles {
			if tl.S == longest && tl.Geom.TotalHeight() > tileBox.H+1e-6 {
				t.Errorf("%s: the longest bird, %s, overflows its tile", target, longest.ID)
			}
		}
	}
}

// TestNextOrders checks the order: sizes smallest first, frequency most
// often recorded first.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextOrders(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	p := nextAt(s, "/?by=mass&family=Parulidae")
	for i := 1; i < len(p.Tiles); i++ {
		if p.Tiles[i].S.Mass.Value < p.Tiles[i-1].S.Mass.Value {
			t.Errorf("by mass: %s after %s", p.Tiles[i].S.ID, p.Tiles[i-1].S.ID)
		}
	}
	opt := nextOptions(httptest.NewRequest(http.MethodGet, "/?month=Oct", nil))
	p = nextAt(s, "/?by=frequency&month=Oct")
	prev := math.Inf(1)
	for _, tl := range p.Tiles {
		num, den := shareIn(tl.S, s.ds, opt)
		f := float64(num) / float64(den)
		if f > prev {
			t.Errorf("by frequency: %s (%.5f) after a bird at %.5f", tl.S.ID, f, prev)
		}
		prev = f
	}
}

// TestNextFiltersCombineAndEmptyIsAll checks that filters narrow together,
// that a filter or a family asks for every bird of that kind, and that an
// emptied filter means all rather than none.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextFiltersCombineAndEmptyIsAll(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	herons := nextAt(s, "/?family=Ardeidae")
	if len(herons.Tiles) < 5 {
		t.Fatalf("family=Ardeidae shows %d birds, want every heron", len(herons.Tiles))
	}
	fl := nextAt(s, "/?family=Ardeidae&region=USA.10_1")
	me := nextAt(s, "/?family=Ardeidae&region=USA.20_1")
	if len(fl.Tiles) == 0 || len(me.Tiles) >= len(herons.Tiles) {
		t.Errorf("herons: %d everywhere, %d in Florida, %d in Maine; region does not narrow",
			len(herons.Tiles), len(fl.Tiles), len(me.Tiles))
	}
	for _, tl := range fl.Tiles {
		if tl.S.Family != "Ardeidae" {
			t.Errorf("family=Ardeidae&region=USA.10_1 shows %s, of %s", tl.S.ID, tl.S.Family)
		}
	}
	if got, want := len(nextAt(s, "/?family=").Tiles), len(nextAt(s, "/").Tiles); got != want {
		t.Errorf("/?family= shows %d birds, / %d; an empty filter must mean all", got, want)
	}
	if got := len(nextAt(s, "/?region=&month=").Tiles); got == 0 {
		t.Error("/?region=&month= shows nothing; an empty filter must mean all")
	}
}

// follow requests target from s and returns where its redirect leads,
// fragment dropped, or target itself when it does not redirect.
func follow(t *testing.T, s *server, target string) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
	if w.Code/100 != 3 {
		return target
	}
	loc, _, _ := strings.Cut(w.Header().Get("Location"), "#")
	return loc
}

func hasTile(p nextData, id string) bool {
	for _, tl := range p.Tiles {
		if tl.S.ID == id {
			return true
		}
	}
	return false
}

// at is nextAt for an address that may carry a fragment, which a browser
// keeps to itself.
func at(s *server, target string) nextData {
	target, _, _ = strings.Cut(target, "#")
	return nextAt(s, target)
}

func pinOf(p nextData, id string) (template.URL, bool, bool) {
	for _, tl := range p.Tiles {
		if tl.S.ID == id {
			return tl.PinURL, tl.Pinned, true
		}
	}
	return "", false, false
}

// TestNextPins checks the pins: every drawn bird has one; pinning a bird
// the settings do not choose draws it, pinned, with the settings kept and
// the find box emptied; pinning a bird already drawn marks it pinned; and
// unpinning either returns the address it came from. Nothing excludes a bird.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextPins(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	start := "/?family=Ardeidae"
	before := nextAt(s, start)
	for _, tl := range before.Tiles {
		if tl.PinURL == "" || tl.Pinned {
			t.Fatalf("%s: pin %q, pinned %t; every drawn bird has an unpinned pin", tl.S.ID, tl.PinURL, tl.Pinned)
		}
	}
	m := nextAt(s, start+"&find=sharp-shinned").Matches
	if len(m) != 1 || m[0].ID != "shshaw" || m[0].Pinned {
		t.Fatalf("find=sharp-shinned lists %+v, want Sharp-shinned Hawk unpinned", m)
	}
	pinned := follow(t, s, string(m[0].URL))
	if u, _ := url.Parse(pinned); u.Query().Get("find") != "sharp-shinned" || len(u.Query()["find"]) != 1 || u.Query().Get("family") != "Ardeidae" {
		t.Errorf("pinning went to %s: want the family kept and the find box's text kept once", pinned)
	}
	if again := nextAt(s, pinned); len(again.Matches) != 1 || !again.Matches[0].Pinned || string(again.CloseURL) != "/?family=Ardeidae&pin=shshaw" {
		t.Errorf("after pinning from the list, it lists %+v and its × goes to %s; want the hawk pinned, and × to the page without find",
			again.Matches, again.CloseURL)
	}
	withHawk := nextAt(s, pinned)
	unpin, on, drawn := pinOf(withHawk, "shshaw")
	if !drawn || !on || withHawk.Count != before.Count+1 {
		t.Fatalf("after pinning, %d birds (was %d), hawk drawn %t pinned %t", withHawk.Count, before.Count, drawn, on)
	}
	if back := string(unpin); back != start+"&find=sharp-shinned" {
		t.Errorf("unpinning the hawk goes to %s, want %s with the text kept", unpin, start+"&find=sharp-shinned")
	}
	if m := nextAt(s, pinned).Matches; len(m) != 1 || !m[0].Pinned {
		t.Errorf("a pinned bird found again is %+v; want it shown pinned", m)
	}

	// A bird already drawn is pinned in place, and unpinned back.
	heron := before.Tiles[0]
	p := at(s, string(heron.PinURL))
	unpin, on, drawn = pinOf(p, heron.S.ID)
	if !drawn || !on || p.Count != before.Count {
		t.Errorf("pinning %s: drawn %t, pinned %t, %d birds (was %d)", heron.S.ID, drawn, on, p.Count, before.Count)
	}
	if back, _, _ := strings.Cut(string(unpin), "#"); back != start {
		t.Errorf("unpinning %s goes to %s, want %s", heron.S.ID, unpin, start)
	}
	if strings.Contains(string(heron.PinURL), "exclude") {
		t.Errorf("a pin links to %s; nothing excludes a bird", heron.PinURL)
	}
}

// TestNextFindCountsThenLists checks the find box without JavaScript: it
// says how many birds match, and lists them only when there are
// nextFindLimit or fewer.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextFindCountsThenLists(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	for _, q := range []string{"hawk", "sharp", "warbler", "zzzz", "d hawk"} {
		want := 0
		for i := range s.ds.Species {
			if searchMatches(s.search[s.ds.Species[i].ID], q) {
				want++
			}
		}
		p := nextAt(s, "/?find="+url.QueryEscape(q))
		if p.Found != want {
			t.Errorf("find=%q: %d found, the matcher finds %d", q, p.Found, want)
		}
		if listed := len(p.Matches); (want <= nextFindLimit && listed != want) || (want > nextFindLimit && listed != 0) {
			t.Errorf("find=%q: %d listed of %d found; list all at %d or fewer, none above", q, listed, want, nextFindLimit)
		}
	}
}

//go:embed testdata/next_find_probe.js
var nextFindProbe string

// TestNextFindInTheBrowser types into /'s find box in headless Chrome
// and checks that, for each query, the script says what the server's page
// says for the same find=, builds the same Filter list link, and lists the
// same birds with the same links.
//
// Verifies: app.nextViewDrawsOneSet, app.textFilterNarrowsMainList
func TestNextFindInTheBrowser(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); the find box was not tested in a browser")
	}
	s := newTestServer(t)
	old := nextFindLimit
	nextFindLimit = 2 // the fixture is small; "a" must be over the limit
	t.Cleanup(func() { nextFindLimit = old })
	qs := []string{"crow", "AMECRO", "a", "hummingbird", "zzzz", "Corvus brachy"}
	js, _ := json.Marshal(qs)
	ts := httptest.NewServer(instrument(s, nextFindProbe, nil))
	defer ts.Close()
	// Include units=metric (alphabetically after "q") so Filter list checks URLSearchParams.sort().
	start := "/?month=all&pin=annhum&units=metric"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--user-data-dir="+t.TempDir(), "--virtual-time-budget=5000",
		"--dump-dom", ts.URL+start+"#queries="+url.QueryEscape(string(js))).Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := dataAttr("data-probe").FindSubmatch(out)
	if m == nil {
		t.Fatal("no result from the probe; it did not run")
	}
	var res struct {
		Typed []struct {
			Q      string   `json:"q"`
			Found  string   `json:"found"`
			Close  string   `json:"close"`
			Filter string   `json:"filter"`
			Items  []string `json:"items"`
			Texts  []string `json:"texts"`
		} `json:"typed"`
		TilePin string `json:"tilePin"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	if len(res.Typed) != len(qs) {
		t.Fatalf("the probe typed %d of %d queries", len(res.Typed), len(qs))
	}
	lists := 0
	tags := regexp.MustCompile(`<[^>]*>`)
	filterRe := regexp.MustCompile(`<a class="btn findfilter" href="([^"]*)"`)
	for _, r := range res.Typed {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, start+"&find="+url.QueryEscape(r.Q), nil))
		body := w.Body.String()
		fm := regexp.MustCompile(`<p class="found">([^<]*(?:<[^>]*>[^<]*)*?)</p>`).FindStringSubmatch(body)
		if fm == nil {
			t.Fatalf("the server's page for find=%q has no count", r.Q)
		}
		closer := regexp.MustCompile(`^<a class="findclose" href="([^"]*)"[^>]*>&times;</a>`)
		cm := closer.FindStringSubmatch(fm[1])
		if cm == nil {
			t.Fatalf("the server's list for find=%q has no × first", r.Q)
		}
		if want := html.UnescapeString(tags.ReplaceAllString(closer.ReplaceAllString(fm[1], ""), "")); r.Found != want {
			t.Errorf("typing %q: the script says %q, the server %q", r.Q, r.Found, want)
		}
		if want := html.UnescapeString(cm[1]); r.Close != want || want != start {
			t.Errorf("typing %q: the script's × goes to %q, the server's to %q; want %s", r.Q, r.Close, want, start)
		}
		var wantFilter string
		if flm := filterRe.FindStringSubmatch(fm[1]); flm != nil {
			wantFilter = html.UnescapeString(flm[1])
		}
		if r.Filter != wantFilter {
			t.Errorf("typing %q: the script's Filter list goes to %q, the server's %q", r.Q, r.Filter, wantFilter)
		}
		var want []string
		finds := body[strings.Index(body, `<div class="finds"`):]
		finds = finds[:strings.Index(finds, "</div>")]
		for _, li := range regexp.MustCompile(`(?s)<li>(.*?)</li>`).FindAllStringSubmatch(finds, -1) {
			for _, l := range regexp.MustCompile(`<a class="([^"]*)" href="([^"]*)"`).FindAllStringSubmatch(li[1], -1) {
				want = append(want, l[1]+" "+html.UnescapeString(l[2]))
			}
		}
		if !slices.Equal(r.Items, want) {
			t.Errorf("typing %q: the script lists %v, the server %v", r.Q, r.Items, want)
		}
		var texts []string
		for _, li := range regexp.MustCompile(`(?s)<li>(.*?)</li>`).FindAllStringSubmatch(finds, -1) {
			texts = append(texts, strings.Join(strings.Fields(html.UnescapeString(regexp.MustCompile(`<[^>]+>`).ReplaceAllString(li[1], ""))), " "))
		}
		if !slices.Equal(r.Texts, texts) {
			t.Errorf("typing %q: the script's list reads %q, the server's %q", r.Q, r.Texts, texts)
		}
		if len(want) > 0 {
			lists++
		}
	}
	if !strings.Contains(res.Typed[2].Found, "or type more to list here.") || res.Typed[2].Filter == "" {
		t.Errorf("typing \"a\" found %q (filter=%q); the check needs a query over the limit with Filter list", res.Typed[2].Found, res.Typed[2].Filter)
	}
	if res.Typed[4].Filter != "" {
		t.Errorf("typing \"zzzz\" offered Filter list %q; want none on 0 matches", res.Typed[4].Filter)
	}
	if lists < 3 {
		t.Errorf("only %d queries listed birds; the check proves little", lists)
	}
	if u, err := url.Parse(res.TilePin); err != nil || u.Query().Get("find") != "crow" || u.Query().Get("month") != "all" || u.Query().Get("units") != "metric" {
		t.Errorf("a tile's pin clicked with \"crow\" in the box goes to %q; want the text kept with the settings", res.TilePin)
	}
}

// TestNextToggle checks the count line's choosing rule: from all, choosing
// one selects only it; choosing more adds them; choosing a selected one
// removes it; removing the last returns to all.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextToggle(t *testing.T) {
	q := func(s string) url.Values { v, _ := url.ParseQuery(s); return v }
	for _, c := range []struct{ from, v, want string }{
		{"", "USA.10_1", "/?region=USA.10_1"},
		{"region=USA.10_1", "USA.20_1", "/?region=USA.10_1&region=USA.20_1"},
		{"region=USA.10_1&region=USA.20_1", "USA.10_1", "/?region=USA.20_1"},
		{"region=USA.20_1", "USA.20_1", "/"},
		{"region=", "USA.20_1", "/?region=USA.20_1"},
		{"region=USA.10_1&find=hawk&show=50&by=mass", "USA.10_1", "/?by=mass&find=hawk&show=50"},
		{"pin=blujay&show=pinned", "USA.10_1", "/?pin=blujay&region=USA.10_1&show=pinned"},
	} {
		if got := string(nextToggle(q(c.from), "region", c.v)); got != c.want {
			t.Errorf("toggling %s from %q = %s, want %s", c.v, c.from, got, c.want)
		}
	}
}

// TestNextShowAll checks the Show setting, the one show= parameter: by
// default the first nextCap of the order and a link that shows them all
// (show=all), in the same order; a set within the cap draws every bird with
// no link; show=<n> draws n and is kept across a filter but not Reset; the
// Show setting's First choice is a box in a form that sends every other
// setting, beside All with the count the settings match and Pinned only
// with the count pinned, the chosen one marked; an address naming the
// default, a blank, or nonsense redirects to one without show; and the count
// line is two rows, what is drawn with Show, Clear pins, and Reset, then the
// settings.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextShowAll(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	p := nextAt(s, "/")
	if p.Count <= nextCap {
		t.Fatalf("/ has %d birds; the check needs more than %d", p.Count, nextCap)
	}
	if len(p.Tiles) != nextCap || string(p.MoreURL) != "/?show=all" || p.Hidden != p.Count-nextCap ||
		p.Show != "first" || p.Cap != "100" {
		t.Errorf("/ draws %d of %d, hides %d, show %q %q, more link %q",
			len(p.Tiles), p.Count, p.Hidden, p.Show, p.Cap, p.MoreURL)
	}
	all := nextAt(s, string(p.MoreURL))
	if len(all.Tiles) != p.Count || all.MoreURL != "" || all.Show != "all" {
		t.Errorf("%s draws %d of %d, show %q", p.MoreURL, len(all.Tiles), p.Count, all.Show)
	}
	for i := range p.Tiles {
		if p.Tiles[i].S != all.Tiles[i].S {
			t.Errorf("Show all reorders: %s at %d, was %s", all.Tiles[i].S.ID, i, p.Tiles[i].S.ID)
			break
		}
	}

	// show=50: fifty drawn, the box says so, kept by a filter, not Reset.
	c := nextAt(s, "/?by=mass&show=50")
	if len(c.Tiles) != 50 || c.First != 50 || c.Hidden != c.Count-50 || c.Cap != "50" ||
		string(c.MoreURL) != "/?by=mass&show=all" {
		t.Errorf("show=50: %d drawn, first %d, hidden %d of %d, box %q, more %s",
			len(c.Tiles), c.First, c.Hidden, c.Count, c.Cap, c.MoreURL)
	}
	if got := string(nextToggle(url.Values{"show": {"all"}, "by": {"mass"}}, "region", "USA.10_1")); got != "/?by=mass&region=USA.10_1&show=all" {
		t.Errorf("a filter from show=all goes to %s; how many are shown is kept", got)
	}
	if string(c.ShowPinnedURL) != "/?by=mass&show=pinned" || string(c.ShowAllURL) != "/?by=mass&show=all" || string(c.ResetURL) != "/" {
		t.Errorf("show=50: Pinned only %s, All %s, Reset %s", c.ShowPinnedURL, c.ShowAllURL, c.ResetURL)
	}

	// The Show choices, in view under the heading: First [box], All (N),
	// Pinned (k), and Clear pins; First is a form with the other settings, the
	// chosen one marked.
	_, body := get(t, s, "/?by=mass&show=50&find=jay&pin=amecro&pin=annhum")
	row := regexp.MustCompile(`(?s)<div class="showrow">(.*?)\n</div>`).FindStringSubmatch(body)
	if row == nil {
		t.Fatal("the page has no Show row")
	}
	form := regexp.MustCompile(`(?s)<form class="showfirst btn on" action="/" method="get">(.*?)</form>`).FindStringSubmatch(row[1])
	if form == nil {
		t.Fatal("the Show row has no First form, marked chosen")
	}
	var sent []string
	for _, m := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(form[1], -1) {
		sent = append(sent, m[1]+"="+m[2])
	}
	if !slices.Equal(sent, []string{"by=mass", "find=jay", "pin=amecro", "pin=annhum"}) {
		t.Errorf("the First form sends %v; want every parameter but show", sent)
	}
	if !strings.Contains(form[1], ">First</button>\n    <input class=\"cap\" type=\"number\" name=\"show\"") || !strings.Contains(form[1], `value="50"`) {
		t.Errorf("the First form does not read First [50]:\n%s", form[1])
	}
	pp := nextAt(s, "/?by=mass&show=50&find=jay&pin=amecro&pin=annhum")
	allBtn, pinBtn := ">All ("+strconv.Itoa(pp.Matching)+")</a>", ">Pinned (2)</a>"
	if f, i, j, k := strings.Index(row[1], "<form"), strings.Index(row[1], allBtn), strings.Index(row[1], pinBtn), strings.Index(row[1], ">Clear pins</a>"); f < 0 || i < f || j < i || k < j {
		t.Errorf("the Show row does not read First, All (%d), Pinned (2), Clear pins, in that order:\n%s", pp.Matching, row[1])
	}
	if strings.Contains(body, `data-ctl="Show"`) || strings.Contains(body, `class="btn compare"`) {
		t.Error("Show is still a closed setting, or the pinned list still has its own Compare")
	}
	// The order of the page, top to bottom.
	var at []int
	marks := []string{"</header>", `<h2 class="settitle">`, `<div class="showrow">`, ">Clear pins</a>", `<div class="pinned"`,
		`<form class="search"`, `<div class="count">`, `data-ctl="Order by"`, `data-ctl="Names"`, ">Reset</a>",
		`<nav class="hist"`, `<span class="shown">Mass distribution of all `, `<div class="tiles">`}
	for _, m := range marks {
		at = append(at, strings.Index(body, m))
	}
	for i := range marks {
		if at[i] < 0 || i > 0 && at[i] < at[i-1] {
			t.Fatalf("the page does not run in order: %q at %d, after %q at %d", marks[i], at[i], marks[max(i-1, 0)], at[max(i-1, 0)])
		}
	}
	if n := strings.Count(body, `<div class="countrow">`); n != 1 {
		t.Errorf("the count line has %d rows, want 1", n)
	}
	if strings.Contains(body, ">Show all</a>\n") && strings.Index(body, ">Show all</a>") < strings.Index(body, `<div class="tiles">`) {
		t.Error("the count line still has its own Show all; it is a Show choice now")
	}
	// The sentence under the histogram leads with the chosen order, and says what the histogram
	// counts, which is every bird the settings match whatever is drawn, and then what is drawn
	// (Sameer, 2026-11-02).
	for target, want := range map[string]string{
		"/?show=all": "Frequency distribution of all %d birds",
		"/?by=length&show=pinned&pin=amecro&pin=annhum": "Length distribution of %d pinned birds",
		"/?by=tail&rev=1":                    "Tail length distribution of all %d birds, showing the first 100",
		"/?by=length&pin=annhum&pin=grbher3": "Length distribution of all %d birds, showing the first 100, plus 1 pin",
	} {
		p := nextAt(s, target)
		if w := fmt.Sprintf(want, p.Count); !strings.Contains(mustGet(t, s, target), `<span class="shown">`+w+`</span>`) {
			t.Errorf("%s does not say %q", target, w)
		}
	}

	if p := nextAt(s, "/?by=tail&rev=1"); len(p.Tiles) >= p.Count {
		t.Errorf("the tails draw %d of %d birds; the fixture cannot show the histogram counting birds not drawn", len(p.Tiles), p.Count)
	} else {
		n := 0
		for _, tr := range p.Tiers {
			n += tr.Count
		}
		if n != p.Count {
			t.Errorf("the histogram's tiers count %d birds, and the sentence says all %d", n, p.Count)
		}
	}

	for from, to := range map[string]string{
		"/?show=100&by=mass": "/?by=mass", "/?by=mass&show=": "/?by=mass",
		"/?show=zero": "/", "/?show=0": "/", "/?show=-3": "/",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, from, nil))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != to {
			t.Errorf("GET %s = %d to %q, want 303 to %s", from, w.Code, w.Header().Get("Location"), to)
		}
	}
	for _, ok := range []string{"/?show=50", "/?show=all", "/?show=pinned"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, ok, nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", ok, w.Code)
		}
	}
	if p := nextAt(s, "/?family=Ardeidae"); p.MoreURL != "" || len(p.Tiles) != p.Count {
		t.Errorf("the herons, %d birds, draw %d and offer Show all %q", p.Count, len(p.Tiles), p.MoreURL)
	}
}

// TestNextOrderReverses checks the Order by setting: the chosen order links
// to its reverse and back, the others link to themselves in their usual
// direction, and a reversed order runs the other way.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextOrderReverses(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	choices := func(target string) map[string]nextChoice {
		out := map[string]nextChoice{}
		for _, c := range controlNamed(t, nextAt(s, target), "Order by").Groups[0].Choices {
			out[strings.Fields(c.Label)[0]] = c
		}
		return out
	}
	c := choices("/?by=mass&family=Anatidae")
	if !c["Mass"].On || string(c["Mass"].URL) != "/?by=mass&family=Anatidae&rev=1" {
		t.Errorf("chosen Mass links to %s, want its reverse", c["Mass"].URL)
	}
	if string(c["Length"].URL) != "/?by=length&family=Anatidae" {
		t.Errorf("Length links to %s", c["Length"].URL)
	}
	c = choices("/?by=mass&family=Anatidae&rev=1")
	if string(c["Mass"].URL) != "/?by=mass&family=Anatidae" || string(c["Length"].URL) != "/?by=length&family=Anatidae" {
		t.Errorf("reversed: Mass links to %s and Length to %s; want back, and Length unreversed", c["Mass"].URL, c["Length"].URL)
	}
	up, down := nextAt(s, "/?by=mass&family=Anatidae"), nextAt(s, "/?by=mass&family=Anatidae&rev=1")
	if len(up.Tiles) < 5 || len(up.Tiles) != len(down.Tiles) {
		t.Fatalf("%d and %d ducks", len(up.Tiles), len(down.Tiles))
	}
	for i := 1; i < len(down.Tiles); i++ {
		if down.Tiles[i].S.Mass.Value > down.Tiles[i-1].S.Mass.Value {
			t.Errorf("reversed mass: %s after %s", down.Tiles[i].S.ID, down.Tiles[i-1].S.ID)
		}
	}
	if up.Tiles[0].S == down.Tiles[0].S {
		t.Errorf("%s leads both directions", up.Tiles[0].S.ID)
	}
	fwd, rev := nextAt(s, "/?family=Anatidae"), nextAt(s, "/?family=Anatidae&rev=1")
	if fwd.Tiles[0].S != rev.Tiles[len(rev.Tiles)-1].S {
		t.Errorf("the most recorded duck, %s, is not at the end of the reversed order", fwd.Tiles[0].S.ID)
	}
	if v := controlNamed(t, nextAt(s, "/?rev=1"), "Order by").Value; v != "frequency \u2191" {
		t.Errorf("reversed frequency reads %q", v)
	}
}

// TestNextWithoutAMonthIsNotStored checks that every home page, the default
// for every month included, is cached as any page is, and that month=now,
// Now without JavaScript, redirects to the clock's month with every other
// setting kept, and is neither stored nor revalidated.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextWithoutAMonthIsNotStored(t *testing.T) {
	s := newTestServer(t)
	s.build = "test-build"
	fixNextClock(t, time.October)
	for _, target := range []string{"/", "/?region=USA.10_1", "/?month=", "/?month=Oct", "/?month=Oct&region=USA.10_1"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d", target, w.Code)
		}
		if cc, etag := w.Header().Get("Cache-Control"), w.Header().Get("ETag"); cc == "no-store" || etag == "" {
			t.Errorf("%s: Cache-Control %q, ETag %q; want it cacheable", target, cc, etag)
		}
	}
	for target, want := range map[string]string{
		"/?month=now":                         "/?month=Oct",
		"/?by=mass&month=now&region=USA.10_1": "/?by=mass&month=Oct&region=USA.10_1",
		"/?month=May&month=now&pin=amecro":    "/?month=Oct&pin=amecro",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, target, nil))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != want {
			t.Errorf("GET %s = %d to %q; want 303 to %s", target, w.Code, w.Header().Get("Location"), want)
		}
		if cc, etag := w.Header().Get("Cache-Control"), w.Header().Get("ETag"); cc != "no-store" || etag != "" {
			t.Errorf("%s: Cache-Control %q, ETag %q; want no-store and no validator", target, cc, etag)
		}
	}
}

// TestNextControlsOpenOneAtATime checks that every setting on the count line
// is a <details> sharing one name, which is what makes the browser close the
// others when one opens, and that Reset is there and goes to the landing set.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextControlsOpenOneAtATime(t *testing.T) {
	s := newTestServer(t)
	_, body := get(t, s, "/?region=USA.10_1")
	n := strings.Count(body, `<details class="ctl"`)
	named := len(regexp.MustCompile(`<details class="ctl" name="ctl"[ >]`).FindAllString(body, -1))
	if n < 8 || named != n {
		t.Errorf("%d of %d count-line settings share the name ctl; want all, and at least 8", named, n)
	}
	if !strings.Contains(body, `<a class="reset" href="/"`) || !strings.Contains(body, ">Reset</a>") {
		t.Error("no Reset control linking to /")
	}
}

// TestNextAddedPastTheFirstIsDrawn checks that a bird pinned from past the
// first nextCap is drawn in its place in the order, with gap rows where
// unpinned birds are left out before, between, and after pinned birds, and
// none once Show all is chosen.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextAddedPastTheFirstIsDrawn(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	before := nextAt(s, "/")
	all := nextAt(s, "/?show=all")
	last := all.Tiles[len(all.Tiles)-1].S // the least recorded: far past the first
	if hasTile(before, last.ID) {
		t.Fatalf("%s is drawn already; the check needs a bird past the first %d", last.ID, nextCap)
	}
	m := nextAt(s, "/?find="+url.QueryEscape(last.ScientificName)).Matches
	if len(m) != 1 || m[0].Pinned {
		t.Fatalf("finding %s, a bird not drawn, lists %+v; want it unpinned", last.ScientificName, m)
	}
	after := nextAt(s, follow(t, s, string(m[0].URL)))
	if !hasTile(after, last.ID) {
		t.Errorf("after adding %s from past the first %d, it is not drawn", last.ID, nextCap)
	}
	// It was the very last of the hidden birds, so one fewer is hidden, all
	// of them sit in one gap before it, and none sit after it.
	if after.AddedPast != 1 || after.First != nextCap || after.Hidden != before.Hidden-1 {
		t.Errorf("after adding: first %d, added past it %d, hidden %d (was %d)", after.First, after.AddedPast, after.Hidden, before.Hidden)
	}
	if _, body := get(t, s, follow(t, s, string(m[0].URL))); !strings.Contains(body, "all "+strconv.Itoa(after.Count)+" birds, showing the first "+strconv.Itoa(nextCap)+", plus 1 pin</span>") {
		t.Errorf("the count line does not say \"plus 1 pin\" after all %d birds and the first %d", after.Count, nextCap)
	}
	if _, body := get(t, s, "/?show=2&month=all&pin="+last.ID+"&pin="+all.Tiles[len(all.Tiles)-2].S.ID); !strings.Contains(body, " birds, showing the first 2, plus 2 pins</span>") {
		t.Error("with two pins past the cap, the count line does not say \"plus 2 pins\"")
	}
	if len(after.Tiles) != len(before.Tiles)+1 {
		t.Errorf("after adding one bird, %d drawn (was %d)", len(after.Tiles), len(before.Tiles))
	}
	// The items end with one gap holding every hidden bird, then (its own
	// tier's heading, when it starts a tier, and) its tile.
	n := len(after.Items)
	gapAt := n - 2
	if after.Items[gapAt].Tier != nil {
		gapAt--
	}
	if after.Items[n-1].Tile == nil || after.Items[gapAt].Hidden != after.Hidden {
		t.Errorf("pinning the last bird leaves items ending %+v; want a gap of %d then its tile",
			after.Items[n-3:], after.Hidden)
	}

	// Two birds mid-order by length: gaps sit before the shorter, between the
	// two, and after the longer, summing to Hidden, each linking to Show all.
	two := "/?by=length&pin=fuwduc&pin=amecro"
	p := nextAt(s, two)
	_, body := get(t, s, two)
	tokens := regexp.MustCompile(`id="(s-[a-z0-9]+)"|<p class="gap">([0-9]+) birds? hidden — <a href="([^"]+)"(?: rel="nofollow")?>Show all</a></p>`).
		FindAllStringSubmatch(body, -1)
	if len(tokens) != nextCap+5 {
		t.Fatalf("%s has %d tiles and gaps, want %d tiles and 3 gaps", two, len(tokens), nextCap+2)
	}
	tail := tokens[nextCap:]
	if tail[0][2] == "" || tail[1][1] != "s-amecro" || tail[2][2] == "" || tail[3][1] != "s-fuwduc" || tail[4][2] == "" {
		t.Fatalf("after the first %d, got %v; want gap, amecro, gap, fuwduc, gap", nextCap, tail)
	}
	sum := 0
	for _, g := range []int{0, 2, 4} {
		n, _ := strconv.Atoi(tail[g][2])
		if n <= 0 || html.UnescapeString(tail[g][3]) != string(p.MoreURL) {
			t.Errorf("gap %d: %q birds, link %q (want %s)", g, tail[g][2], tail[g][3], p.MoreURL)
		}
		sum += n
	}
	if sum != p.Hidden {
		t.Errorf("the three gaps hide %d birds, Hidden says %d", sum, p.Hidden)
	}
	if _, allBody := get(t, s, string(p.MoreURL)); strings.Contains(allBody, `class="gap"`) {
		t.Error("Show all still draws a gap row")
	}

	// A gap of one bird reads "1 bird hidden", and a gap after the last pin
	// reads "birds hidden".
	small := newTestServer(t)
	_, sbody := get(t, small, "/?month=all&by=mass&pin=amecro&show=2")
	if !strings.Contains(sbody, `<p class="gap">1 bird hidden — `) || !strings.Contains(sbody, `<p class="gap">2 birds hidden — `) {
		t.Errorf("with 1 hidden before amecro and 2 after, the gaps do not say so:\n%s", sbody)
	}
}

// TestNextShowPinned checks show=pinned: it empties the set the settings
// choose, so only pinned birds are drawn; pinning and unpinning then work on
// those alone; Show all matching birds brings the settings' birds back with
// the pinned ones; show=all is the default; and choosing a filter leaves the
// pinned-only view.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextShowPinned(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	start := nextAt(s, "/?by=mass&show=all")
	if string(start.ShowPinnedURL) != "/?by=mass&show=pinned" {
		t.Errorf("Pinned only links to %s, want the order kept", start.ShowPinnedURL)
	}
	if a, b := nextAt(s, "/?by=mass&show=all").Count, nextAt(s, "/?by=mass").Count; a != b {
		t.Errorf("show=all draws from %d birds, the default from %d; they match the same birds", a, b)
	}
	empty := nextAt(s, string(start.ShowPinnedURL))
	if empty.Matching != start.Matching || empty.Matching < 500 {
		t.Errorf("under Pinned only, All offers %d birds; the settings match %d", empty.Matching, start.Matching)
	}
	if !empty.PinnedOnly || len(empty.Tiles) != 0 || empty.Count != 0 || empty.Title != "Showing pinned birds" {
		t.Errorf("pinned only: %d drawn of %d, title %q", len(empty.Tiles), empty.Count, empty.Title)
	}
	two := "/?by=mass&pin=amecro&pin=annhum&show=pinned"
	p := nextAt(s, two)
	if got := tileIDs(p); !slices.Equal(got, []string{"annhum", "amecro"}) {
		t.Errorf("pinned only, with two pinned, draws %v, want annhum and amecro by mass", got)
	}
	if back := follow(t, s, two+"&bird=amecro"); back != "/?by=mass&pin=annhum&show=pinned" {
		t.Errorf("removing one of two goes to %s", back)
	}
	undo := nextAt(s, string(p.ShowFirstURL))
	if undo.PinnedOnly || !hasTile(undo, "amecro") || !hasTile(undo, "annhum") || undo.Count < 500 {
		t.Errorf("Show all matching birds (%s): pinned only %t, %d birds", p.ShowFirstURL, undo.PinnedOnly, undo.Count)
	}
}

// TestNextHereAndNow checks the Region setting's Here and the Month
// setting's Now. Here's address, filled with a region, is the page with only
// that region chosen and every other parameter kept, Pinned only included;
// the page carries here.js and the boundary file to find the region with.
// Now is the second month choice, after All, which is chosen when no month
// is named; Now links to month=now and is never itself chosen.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextHereAndNow(t *testing.T) {
	s := newTestServer(t)
	fixNextClock(t, time.October)
	p := nextAt(s, "/?by=mass&region=USA.5_1&show=pinned&month=May")
	var region, mon *nextControl
	for i := range p.Controls {
		switch p.Controls[i].Label {
		case "Place":
			region = &p.Controls[i]
		case "Month":
			mon = &p.Controls[i]
		}
	}
	if region == nil || mon == nil {
		t.Fatal("no Place or Month setting")
	}
	if got := strings.Replace(region.HereURL, hereSlot, "USA.10_1", 1); got != "/?by=mass&month=May&region=USA.10_1&show=pinned" {
		t.Errorf("Here, filled with Florida, is %s", got)
	}
	if region.Boundaries != s.boundaryURL {
		t.Errorf("Here looks regions up in %q, want %q", region.Boundaries, s.boundaryURL)
	}
	_, body := get(t, s, "/")
	if !strings.Contains(body, `class="btn here act"`) || !strings.Contains(body, `class="herestatus"`) ||
		!strings.Contains(body, string(s.hereJS)[:200]) {
		t.Error("/ has no Here button, status, or here.js")
	}
	// All and Now beside each other, a rule, and the twelve months, which wrap under themselves.
	if len(mon.Groups) != 1 || !mon.Leads || mon.Groups[0].OneLine || mon.AllURL != "" ||
		mon.Groups[0].Lead == nil || mon.Groups[0].Also == nil {
		t.Fatalf("the Month setting is %+v; want All and Now leading one line whose months wrap", mon)
	}
	ch := append([]nextChoice{*mon.Groups[0].Lead, *mon.Groups[0].Also}, mon.Groups[0].Choices...)
	var labels []string
	for _, c := range ch {
		labels = append(labels, c.Label)
	}
	if want := append([]string{"All", "Now"}, month.Abbrev[:]...); !slices.Equal(labels, want) {
		t.Errorf("the month choices are %v, want %v", labels, want)
	}
	if now := ch[1]; now.On || !now.Now || string(now.URL) != "/?by=mass&month=now&region=USA.5_1&show=pinned" {
		t.Errorf("with May named, Now is %+v; want it off and marked, linking to month=now", now)
	}
	if all := ch[0]; all.On || string(all.URL) != "/?by=mass&region=USA.5_1&show=pinned" {
		t.Errorf("with May named, All is %+v; want it off, linking to no month", all)
	}
	monthChoices := func(p nextData) []nextChoice {
		g := controlNamed(t, p, "Month").Groups[0]
		return append([]nextChoice{*g.Lead, *g.Also}, g.Choices...)
	}
	for _, target := range []string{"/", "/?month=all"} {
		if ch := monthChoices(nextAt(s, target)); !ch[0].On || ch[1].On || ch[11].On {
			t.Errorf("%s: All %t, Now %t, Oct %t; want only All chosen", target, ch[0].On, ch[1].On, ch[11].On)
		}
	}
	// Now is a way to choose the current month, not a state: with October
	// chosen, October is on and Now is not, and the summary is the month.
	op := nextAt(s, "/?month=Oct")
	if ch := monthChoices(op); ch[1].On || !ch[11].On || controlNamed(t, op, "Month").Value != "Oct" {
		t.Errorf("with month=Oct: Now %t, Oct %t, summary %q; want only Oct, reading Oct", ch[1].On, ch[11].On, controlNamed(t, op, "Month").Value)
	}
	if _, body := get(t, s, "/"); strings.Count(body, " data-now>") != 1 || strings.Contains(body, "(now)") {
		t.Error(`/ does not mark exactly one link data-now for here.js, or still says "(now)"`)
	}
}

//go:embed testdata/next_stay_probe.js
var nextStayProbe string

// TestNextSettingStaysOpen checks, in headless Chrome, that a setting stays
// open across the page its choice loads: the probe opens Month and chooses
// May, and on the page that loads, Month is open and nothing else is; the
// same page loaded again, after no choice, opens nothing. The pages load in
// frames, which share the session's storage, since headless Chrome does not
// finish a dump across navigations.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextSettingStaysOpen(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); staying open was not tested in a browser")
	}
	s := newTestServer(t)
	ts := httptest.NewServer(instrument(s, nextStayProbe, nil))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--user-data-dir="+t.TempDir(), "--virtual-time-budget=8000",
		"--dump-dom", ts.URL+"/?by=mass").Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := dataAttr("data-probe").FindSubmatch(out)
	if m == nil {
		t.Fatal("no result from the probe; it did not finish")
	}
	var res struct {
		Chosen  string   `json:"chosen"`
		Open    []string `json:"open"`
		URL     string   `json:"url"`
		Reload  []string `json:"reload"`
		Visited int      `json:"visited"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	if res.URL != "/?by=mass&month=May" || !slices.Equal(res.Open, []string{"Month"}) {
		t.Errorf("after choosing %s, the page is %s with %v open; want /?by=mass&month=May with Month open", res.Chosen, res.URL, res.Open)
	}
	if len(res.Reload) != 0 {
		t.Errorf("a plain reload opened %v; want nothing", res.Reload)
	}
}

// TestNextFamilyBadges checks that the Family setting draws each family as
// its badge does on the tiles: its color, its name, and its description.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextFamilyBadges(t *testing.T) {
	s := newTestServer(t)
	var fam *nextControl
	p := nextAt(s, "/")
	for i := range p.Controls {
		if p.Controls[i].Label == "Family" {
			fam = &p.Controls[i]
		}
	}
	if fam == nil {
		t.Fatal("no Family setting")
	}
	n := 0
	for _, g := range fam.Groups {
		for _, c := range g.Choices {
			n++
			var want familyOption
			for _, f := range s.fams {
				if f.Name == c.Label {
					want = f
				}
			}
			if c.Color != want.Color || c.TextColor != want.TextColor || c.Title != want.Common || want.Common == "" {
				t.Errorf("family %s: color %q on %q, description %q; want %q on %q, %q",
					c.Label, c.TextColor, c.Color, c.Title, want.TextColor, want.Color, want.Common)
			}
		}
	}
	if n != len(s.fams) {
		t.Errorf("the Family setting offers %d families of %d", n, len(s.fams))
	}
	_, body := get(t, s, "/")
	f := s.fams[0]
	if !strings.Contains(body, `<a class="chip" href="/?family=`+f.Name+`"`) ||
		!strings.Contains(body, f.Name+`<em>`+html.EscapeString(f.Common)+`</em></a>`) {
		t.Errorf("%s is not drawn as a badge with its description", f.Name)
	}
}

// TestNextResetKeepsPins checks Reset and Clear pins: Reset returns every
// setting to its default and keeps the pins, in their order; Clear pins
// drops the pins and keeps every setting, and appears only when something
// is pinned.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextResetKeepsPins(t *testing.T) {
	s := newTestServer(t)
	p := nextAt(s, "/?by=mass&region=USA.10_1&month=May&pin=annhum&pin=amecro&show=pinned&rev=1")
	if string(p.ResetURL) != "/?pin=annhum&pin=amecro" {
		t.Errorf("Reset links to %s, want the defaults with both pins, in order", p.ResetURL)
	}
	if string(p.ClearPinsURL) != "/?by=mass&month=May&region=USA.10_1&rev=1" {
		t.Errorf("Clear pins links to %s, want every setting kept and no pins", p.ClearPinsURL)
	}
	if p := nextAt(s, "/?by=mass"); p.ClearPinsURL != "" || string(p.ResetURL) != "/" {
		t.Errorf("with nothing pinned: Clear pins %q, Reset %q; want no Clear pins and Reset to /", p.ClearPinsURL, p.ResetURL)
	}
	_, body := get(t, s, "/?pin=amecro")
	clear, names, reset := strings.Index(body, ">Clear pins</a>"), strings.Index(body, `data-ctl="Names"`), strings.Index(body, ">Reset</a>")
	if clear < 0 || reset < 0 || clear > names || reset < names {
		t.Errorf("Clear pins at %d, Names at %d, Reset at %d; want Clear pins with Show, before the settings, and Reset after them", clear, names, reset)
	}
}

// TestNextPinnedList checks the list of pinned birds above the find box: one
// entry per pinned bird, in active Order by display order (deduplicated at
// first occurrence, matching Pinned group tiles and Overlay;
// decisions.overlayDisplayOrderLabelsAndTopPins), its numbered pill linking to
// its tile and its pin unpinning it; and that no pin link jumps the page to a tile.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextPinnedList(t *testing.T) {
	s := newTestServer(t)
	pinnedAnchors := func(p nextData) []string {
		var anchors []string
		for _, e := range p.Pinned {
			anchors = append(anchors, e.Anchor)
		}
		return anchors
	}
	p := nextAt(s, "/?by=mass&month=all&pin=annhum&pin=amecro&pin=nosuchbird")
	names := pinnedAnchors(p)
	// Into the Pinned group, in active Order by order (annhum < amecro by mass).
	if !slices.Equal(names, []string{"p-annhum", "p-amecro"}) {
		t.Fatalf("the pinned list links to %v, want [p-annhum p-amecro]", names)
	}
	if p.Pinned[0].Label != "1" || p.Pinned[1].Label != "2" || p.Pinned[0].ColorIdx != 0 || p.Pinned[1].ColorIdx != 1 {
		t.Errorf("pinned badges = %+v, want (1,c0) and (2,c1)", p.Pinned)
	}
	if string(p.Pinned[0].URL) != "/?by=mass&month=all&pin=amecro&pin=nosuchbird" {
		t.Errorf("the first entry's pin goes to %s, want the page without that pin", p.Pinned[0].URL)
	}
	// Reversing Order by reverses the pinned list while keeping each bird's URL-pin color slot.
	rev := nextAt(s, "/?by=mass&rev=1&month=all&pin=annhum&pin=amecro")
	if got := pinnedAnchors(rev); !slices.Equal(got, []string{"p-amecro", "p-annhum"}) {
		t.Errorf("reversed mass pinned list is %v, want [p-amecro p-annhum]", got)
	}
	if rev.Pinned[0].Label != "1" || rev.Pinned[0].ColorIdx != 1 || rev.Pinned[1].Label != "2" || rev.Pinned[1].ColorIdx != 0 {
		t.Errorf("reversed pinned badges = %+v, want (1,c1) and (2,c0)", rev.Pinned)
	}
	// Duplicate pin parameters deduplicate at first occurrence (color slots 0,1,2).
	dup := nextAt(s, "/?by=mass&month=all&pin=thimur&pin=annhum&pin=thimur&pin=amecro")
	if got := pinnedAnchors(dup); !slices.Equal(got, []string{"p-annhum", "p-amecro", "p-thimur"}) {
		t.Errorf("duplicate pins by mass produced %v, want [p-annhum p-amecro p-thimur]", got)
	}
	unpinned := 0
	for _, tl := range p.Tiles {
		if !tl.Pinned {
			unpinned++
		}
		if strings.Contains(string(tl.PinURL), "#") {
			t.Errorf("%s's pin goes to %s, which jumps the page", tl.S.ID, tl.PinURL)
		}
	}
	if unpinned == 0 {
		t.Error("no unpinned bird is drawn, so no pin that pins was checked")
	}
	_, body := get(t, s, "/?pin=amecro")
	if !strings.Contains(body, `<div class="pinned" role="region" aria-label="Pinned birds">`) {
		t.Error("with a bird pinned, the page draws no pinned list")
	}
	if !strings.Contains(body, `<a class="btn pinname" href="#p-amecro"`) || !strings.Contains(body, `id="p-amecro"`) {
		t.Error("the pinned list's name does not link to the bird's tile in the Pinned group")
	}
	if p := nextAt(s, "/"); len(p.Pinned) != 0 {
		t.Errorf("with nothing pinned, the list has %d entries", len(p.Pinned))
	}
	if _, body := get(t, s, "/"); strings.Contains(body, `class="pinned"`) {
		t.Error("with nothing pinned, the page still draws the pinned list")
	}
}

// TestNextHeading checks the heading above the Show choices: what is drawn,
// in words, naming every chosen setting.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextHeading(t *testing.T) {
	s := newTestServer(t)
	for target, want := range map[string]string{
		"/":                           "Showing birds in every month",
		"/?show=pinned":               "Showing pinned birds",
		"/?region=USA.33_1&month=Oct": "Showing birds in New York in October",
		"/?family=Corvidae&habitat=Forest&habitat=Woodland&niche=Granivore&niche=Frugivore&month=May&month=Jun": "Showing birds in May or June · Family: Corvidae · Habitat: Woods · Diet: Eats seeds or Eats fruit",
	} {
		if got := nextAt(s, target).Title; got != want {
			t.Errorf("%s: the heading reads %q, want %q", target, got, want)
		}
	}
	if !strings.Contains(mustGet(t, s, "/?region=USA.33_1"), `<h2 class="settitle">Showing birds in New York in every month</h2>`) {
		t.Error("the page does not draw the heading")
	}
}

//go:embed testdata/next_pin_probe.js
var nextPinProbe string

// TestNextPinKeepsPlace checks, in headless Chrome, that pinning a bird
// leaves the page where it was: the probe scrolls down, clicks a tile's pin
// with the navigation cancelled, and loads its address in a frame, which
// shares the session's storage; the frame opens scrolled to the same place.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextPinKeepsPlace(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); keeping place was not tested in a browser")
	}
	s := newTestServer(t)
	ts := httptest.NewServer(instrument(s, nextPinProbe, nil))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--user-data-dir="+t.TempDir(), "--window-size=800,600", "--virtual-time-budget=8000",
		"--dump-dom", ts.URL+"/?month=all").Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := dataAttr("data-probe").FindSubmatch(out)
	if m == nil {
		t.Fatal("no result from the probe; it did not finish")
	}
	var res struct {
		Href   string `json:"href"`
		Before int    `json:"before"`
		After  int    `json:"after"`
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	if res.Before < 100 || res.After != res.Before || strings.Contains(res.Href, "#") {
		t.Errorf("pinned at scroll %d by %s; the new page opened at %d", res.Before, res.Href, res.After)
	}
}

//go:embed testdata/next_tile_probe.js
var nextTileProbe string

// TestNextTileCornerAndRows checks, in headless Chrome at a laptop's width
// and a phone's, that every tile's pin stands in its top-right corner with
// the common name truncating short of it, and its eBird link in the
// lower-right corner, foot on the bottom line's, top below the rule, the
// scientific name short of it (product.tileContents, decisions.tileMeasurementLines); that no tile is
// wider than its box or draws its bird off center, as long names once made
// them (#4); and that the drawings in a row start level, though some tiles
// carry notes the others lack. The page is October's birds by length, whose
// first tiles include ones with notes and ones stretched to a taller
// neighbor in their row, with the two longest names pinned.
//
// Verifies: app.nextViewDrawsOneSet, app.ebirdLinkOnTilesAndPages.
func TestNextTileCornerAndRows(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); the tiles' corners and rows were not measured in a browser")
	}
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	// The two longest names are pinned onto the page, so a name that could
	// run under the links is measured at the narrowest phone. Chrome will not
	// open a window that narrow, so the phone's page is framed phoneWidth
	// wide, as in TestPagesFitAPhone.
	const page = "/?by=length&pin=migwar&pin=gnlthr"
	inner := instrument(s, nextTileProbe, nil)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__phone" {
			framed := page
			if u := r.URL.Query().Get("u"); u != "" {
				framed = u
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html><body style="margin:0">`+
				`<iframe id="f" src="%s" style="border:0;width:%dpx;height:800px"></iframe>`+
				`<script>setInterval(function () {`+
				`var d = document.getElementById('f').contentDocument;`+
				`var v = d && d.documentElement.getAttribute('data-probe');`+
				`if (v) document.documentElement.setAttribute('data-probe', v);`+
				`}, 100);</script></body></html>`, html.EscapeString(framed), phoneWidth)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	defer ts.Close()
	// The phone again in metric, whose lines are the widest (decisions.measurementLinesWrapOnPhones), with the
	// largest birds first, whose wing lines are longest.
	for _, size := range []string{"laptop", "phone", "phone in metric"} {
		target := ts.URL + page
		switch size {
		case "phone":
			target = ts.URL + "/__phone"
		case "phone in metric":
			target = ts.URL + "/__phone?u=" + url.QueryEscape("/?by=wingspan&rev=1&units=metric&pin=migwar&pin=gnlthr")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
			"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
			"--disable-component-update", "--disable-sync", "--disable-extensions",
			"--user-data-dir="+t.TempDir(), "--window-size=1280,800", "--virtual-time-budget=8000",
			"--dump-dom", target).Output()
		cancel()
		if err != nil {
			t.Fatalf("chrome at %s: %v", size, err)
		}
		m := dataAttr("data-probe").FindSubmatch(out)
		if m == nil {
			t.Fatalf("at %s: no result from the probe; it did not finish", size)
		}
		var res struct {
			Tiles      int      `json:"tiles"`
			Notes      int      `json:"notes"`
			EBirds     int      `json:"ebirds"`
			Rows       int      `json:"rows"`
			Long       int      `json:"long"`
			Mass       int      `json:"mass"`
			OffFoot    []string `json:"offfoot"`
			Corner     []string `json:"corner"`
			Uncentered []string `json:"uncentered"`
			Ragged     []string `json:"ragged"`
		}
		if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
			t.Fatalf("reading the probe: %v", err)
		}
		if res.Tiles < 50 || res.Notes == 0 || res.EBirds < res.Tiles*9/10 {
			t.Fatalf("at %s: %d tiles measured, %d with notes, %d with an eBird link; the check needs all three",
				size, res.Tiles, res.Notes, res.EBirds)
		}
		if res.Long != 2 {
			t.Fatalf("at %s: %d of the 2 long-named birds pinned for the check were measured", size, res.Long)
		}
		if size == "laptop" && res.Rows == 0 {
			t.Fatalf("at %s: no row holds two tiles, so drawings were never compared across a row", size)
		}
		if res.Mass < res.Tiles*9/10 {
			t.Errorf("at %s: %d of %d tiles have a mass label to measure", size, res.Mass, res.Tiles)
		}
		if len(res.OffFoot) > 0 {
			t.Errorf("at %s, %d mass labels' baselines are not on the cube's foot: %v", size, len(res.OffFoot), res.OffFoot)
		}
		if len(res.Corner) > 0 {
			t.Errorf("at %s, %d problems in the tiles' corners: %v", size, len(res.Corner), res.Corner)
		}
		if len(res.Uncentered) > 0 {
			t.Errorf("at %s, %d of %d tiles are wider than their box or draw off center (#4): %v", size, len(res.Uncentered), res.Tiles, res.Uncentered)
		}
		if len(res.Ragged) > 0 {
			t.Errorf("at %s, %d drawings are not level with their row: %v", size, len(res.Ragged), res.Ragged)
		}
	}
}

//go:embed testdata/next_first_probe.js
var nextFirstProbe string

// TestNextFirstCommitsOnClick checks, in headless Chrome, that the Show
// setting's First choice is sent by clicking it, as the other choices are,
// not only by Enter: clicking the First button or the choice's edge sends the
// typed count, and clicking into the box does not. Without the script, First
// is still a submit button.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextFirstCommitsOnClick(t *testing.T) {
	s := newTestServer(t)
	if body := mustGet(t, s, "/"); !strings.Contains(body, `<button type="submit" title="Show the first this many birds">First</button>`) {
		t.Error("First is not a submit button")
	}
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); First was not clicked in a browser")
	}
	ts := httptest.NewServer(instrument(s, nextFirstProbe, nil))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--user-data-dir="+t.TempDir(), "--window-size=1280,800", "--virtual-time-budget=5000",
		"--dump-dom", ts.URL+"/?by=mass").Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := dataAttr("data-probe").FindSubmatch(out)
	if m == nil {
		t.Fatal("no result from the probe; it did not finish")
	}
	var res struct {
		Box, Button, Edge int
		EdgeHit           bool
		Sent              []string
	}
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	if !res.EdgeHit {
		t.Fatal("the probe's edge click landed on something other than the First choice")
	}
	if res.Box != 0 || res.Button != 1 || res.Edge != 1 || !slices.Equal(res.Sent, []string{"7", "7"}) {
		t.Errorf("clicks sent: box %d, First %d, edge %d, counts %v; want only First and the edge, each sending 7",
			res.Box, res.Button, res.Edge, res.Sent)
	}
}

// TestNextWelcomeLine checks the home page's header: one line saying what
// BirdView draws, with Click a bird and How to read a drawing, and no key
// line ("Drawn to scale", "Solid is measured"); then Try, with no "New here?", whose
// five comparisons each pin six real birds and show only them, by length,
// whose open-country hunters draw only open-country birds that hunt animals, whose
// herons and ducks draw only those two families in every month, and
// whose birds around you now is /#here-and-now with its status naming the
// Region setting.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextWelcomeLine(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	body := mustGet(t, s, "/")
	sub := regexp.MustCompile(`(?s)<p class="sub">(.*?)</p>`).FindStringSubmatch(body)
	if sub == nil || !strings.Contains(sub[1], "Click a bird for its numbers and sources.") ||
		!strings.Contains(sub[1], `birds as <a href="/docs/using">stick figures</a> to scale`) {
		t.Errorf("the header's line does not link stick figures to the guide and say Click a bird: %v", sub)
	}
	for _, gone := range []string{`class="key"`, "Drawn to scale", "Solid is measured", "How to read a drawing"} {
		if strings.Contains(body, gone) {
			t.Errorf("the home page still says %q", gone)
		}
	}
	w := regexp.MustCompile(`(?s)<p class="welcome">Try(.*?)</p>`).FindStringSubmatch(body)
	if w == nil {
		t.Fatal("the home page has no welcome line beginning Try")
	}
	if strings.Contains(body, "New here") {
		t.Error(`the welcome line still begins "New here?"; Try is enough`)
	}
	if !strings.Contains(w[1], `<a href="/#here-and-now">the birds around you now</a>`) ||
		!strings.Contains(w[1], `data-where="Place"`) || !strings.Contains(w[1], `data-template="/?month=__MONTH__&amp;region=__REGION__"`) ||
		!strings.Contains(w[1], `<a href="/docs/using#some-things-to-try">more ideas</a>`) {
		t.Errorf("the welcome line lacks the birds around you now, its status, or more ideas:\n%s", w[1])
	}
	// From an address with settings changed, the link keeps them, and its
	// template replaces the region and sets the month to Now, the browser's.
	if p := nextAt(s, "/?by=mass&month=May&region=USA.10_1&pin=amecro&show=pinned&find=crow"); string(p.HereNowURL) != "/?by=mass&find=crow&month=May&pin=amecro&region=USA.10_1&show=pinned#here-and-now" ||
		p.HereNowTemplate != "/?by=mass&find=crow&month=__MONTH__&pin=amecro&region=__REGION__" {
		t.Errorf("from a changed address, the birds around you now is %s with template %s; want every setting kept, then the region replaced and the month Now",
			p.HereNowURL, p.HereNowTemplate)
	}
	links := regexp.MustCompile(`<a href="([^"]+)"(?: rel="nofollow")?>([^<]+)</a>`).FindAllStringSubmatch(w[1], -1)
	sizes := 0
	for _, l := range links {
		href, text := html.UnescapeString(l[1]), l[2]
		switch {
		case strings.HasSuffix(text, " birds"):
			sizes++
			u, _ := url.Parse(href)
			pins := u.Query()["pin"]
			p := nextAt(s, href)
			if len(pins) != 6 || u.Query().Get("show") != "pinned" || u.Query().Get("by") != "length" ||
				len(p.Pinned) != 6 || len(p.Tiles) != 6 {
				t.Errorf("%s (%s): %d pins, %d known, %d drawn; want six real birds shown alone by length",
					text, href, len(pins), len(p.Pinned), len(p.Tiles))
			}
		case text == "herons and ducks":
			p := nextAt(s, href)
			if len(p.Tiles) < 20 {
				t.Errorf("herons and ducks draw %d birds", len(p.Tiles))
			}
			for _, tl := range p.Tiles {
				if f := tl.S.Family; f != "Ardeidae" && f != "Anatidae" {
					t.Errorf("herons and ducks draw %s, of %s", tl.S.ID, f)
				}
			}
			if !strings.Contains(href, "month=all") {
				t.Errorf("herons and ducks is %s; want every month", href)
			}
		case text == "open-country hunters":
			p := nextAt(s, href)
			if len(p.Tiles) < 10 {
				t.Errorf("the open-country hunters draw %d birds", len(p.Tiles))
			}
			has := func(as []dataset.Assignment, v string) bool {
				return slices.ContainsFunc(as, func(a dataset.Assignment) bool { return a.Value == v })
			}
			for _, tl := range p.Tiles {
				open := slices.ContainsFunc(tl.S.Habitats, func(a dataset.Assignment) bool {
					return slices.Contains([]string{"Grassland", "Shrubland", "Desert", "Rock"}, a.Value)
				})
				if !open || !has(tl.S.Niches, "Vertivore") {
					t.Errorf("the open-country hunters draw %s, of habitats %v and niches %v", tl.S.ID, tl.S.Habitats, tl.S.Niches)
				}
			}
		case text == "four shorebirds":
			u, _ := url.Parse(href)
			pins := u.Query()["pin"]
			p := nextAt(s, href)
			var legendIDs []string
			if p.Overlay != nil {
				for _, b := range p.Overlay.Legend {
					legendIDs = append(legendIDs, b.ID)
				}
			}
			wantPins := []string{"leasan", "baisan", "whrsan", "sander"}
			wantLegend := []string{"leasan", "sander", "whrsan", "baisan"}
			if u.Query().Get("show") != "overlay" || u.Query().Get("by") != "wingspan" ||
				u.Query().Get("hspread") != "" || u.Query().Get("vspread") != "1" ||
				!slices.Equal(pins, wantPins) || p.Overlay == nil || !slices.Equal(legendIDs, wantLegend) {
				t.Errorf("four shorebirds (%s): show=%q by=%q hspread=%q vspread=%q pins=%v legend=%v; want overlay wingspan-ordered %v (legend %v) with vspread=1",
					href, u.Query().Get("show"), u.Query().Get("by"), u.Query().Get("hspread"), u.Query().Get("vspread"), pins, legendIDs, wantPins, wantLegend)
			}
		}
	}
	if !strings.Contains(w[1], ">open-country hunters</a>") {
		t.Error("the welcome line does not offer the open-country hunters")
	}
	if !strings.Contains(w[1], ">four shorebirds</a>") {
		t.Error("the welcome line does not offer the four shorebirds overlay")
	}
	if sizes != 5 {
		t.Errorf("the welcome line compares %d sizes of birds, want 5 (tiny, small, medium, large, huge)", sizes)
	}
}

// TestNextKeepsEveryParameter audits every transition on the home page: from
// an address setting every parameter, each link changes only the setting it
// belongs to and keeps every other parameter, show=pinned and the find box's
// text included. A setting's choice may change its own key (Order by, its
// key and rev); a pin, the pins; Show, show. The transitions meant to drop
// something drop exactly that: Reset keeps only the pins, Clear pins drops
// them and Pinned only, ×  drops the find box's text, and the birds around
// you now replaces the region, sets the month to Now, and leaves Pinned only.
// A tile's species page carries only the units and names.
//
// Verifies: app.nextViewDrawsOneSet
// Verifies: app.nextViewDrawsOneSet, app.textFilterNarrowsMainList
func TestNextKeepsEveryParameter(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	const every = "/?by=mass&freq=10000&family=Corvidae&find=jay&habitat=Forest&month=May&names=world&niche=Omnivore&pin=amecro&pin=blujay&q=crow&region=USA.33_1&rev=1&units=metric"
	// From Pinned only and from a count, so that no broken link can pass
	// for one that changes the same keys on purpose.
	for _, c := range []struct {
		from               string
		clearPins, hereNow []string
	}{
		{every + "&show=pinned", []string{"pin", "show"}, []string{"month", "region", "show"}},
		{every + "&show=50", []string{"pin"}, []string{"month", "region"}},
	} {
		from, clearPins, hereNow := c.from, c.clearPins, c.hereNow
		orig, _ := url.ParseQuery(strings.TrimPrefix(from, "/?"))
		p := nextAt(s, from)
		if len(p.Tiles) == 0 {
			t.Fatal("the audit page draws nothing; its links prove little")
		}
		if p.ClearQueryURL == "" || p.FilterURL == "" {
			t.Fatalf("expected ClearQueryURL and FilterURL on %s, got %q / %q", from, p.ClearQueryURL, p.FilterURL)
		}
		body := mustGet(t, s, from)
		diff := func(q url.Values) []string {
			var changed []string
			keys := map[string]bool{}
			for k := range orig {
				keys[k] = true
			}
			for k := range q {
				keys[k] = true
			}
			for k := range keys {
				if !slices.Equal(orig[k], q[k]) {
					changed = append(changed, k)
				}
			}
			slices.Sort(changed)
			return changed
		}
		special := map[string][]string{
			string(p.ResetURL):      {"by", "family", "find", "freq", "habitat", "month", "names", "niche", "q", "region", "rev", "show", "units"},
			string(p.ClearPinsURL):  clearPins,
			string(p.CloseURL):      {"find"},
			string(p.ClearQueryURL): {"q"},
			string(p.FilterURL):     {"find", "q"},
		}
		// Birds fills in Family, Habitat, and Diet together, and keeps everything else
		// (product.birdPresets).
		birdsLinks := controlNamed(t, p, "Birds")
		special[string(birdsLinks.AllURL)] = []string{"family", "habitat", "niche"}
		for _, ch := range birdsLinks.Groups[0].Choices {
			special[string(ch.URL)] = []string{"family", "habitat", "niche"}
		}
		// The welcome line's examples are fixed starting points, not
		// transitions; its birds around you now is checked here.
		welcome := regexp.MustCompile(`(?s)<p class="welcome">.*?</p>`).FindString(body)
		if strings.Contains(welcome, html.EscapeString(string(p.HereNowURL))) == false {
			t.Errorf("the welcome line does not link to %s", p.HereNowURL)
		}
		if u, _ := url.Parse(string(p.HereNowURL)); u.Fragment != "here-and-now" || len(diff(u.Query())) != 0 {
			t.Errorf("the birds around you now links to %s; want this address with #here-and-now", p.HereNowURL)
		}
		checked := 0
		for _, m := range regexp.MustCompile(`href="(/(?:\?[^"]*)?)"`).FindAllStringSubmatch(strings.Replace(body, welcome, "", 1), -1) {
			href, frag, _ := strings.Cut(html.UnescapeString(m[1]), "#")
			m = []string{m[0], href, frag}
			u, _ := url.Parse(href)
			q := u.Query()
			changed := diff(q)
			checked++
			if want, ok := special[href]; ok {
				if !slices.Equal(changed, want) {
					t.Errorf("%s changes %v, want exactly %v", href, changed, want)
				}
				continue
			}
			// The find box's text is no setting's: only ×, Filter list, and Reset drop it.
			if slices.Contains(changed, "find") {
				t.Errorf("%s drops the find box's text; only ×, Filter list, and Reset may", href)
				continue
			}
			if slices.Contains(changed, "q") {
				t.Errorf("%s drops or changes q; only the filter chip's ×, Filter list, and Reset may", href)
				continue
			}
			switch {
			case len(changed) == 0:
			case len(changed) == 1:
			case len(changed) == 2 && changed[0] == "by" && changed[1] == "rev":
			case len(changed) == 2 && changed[0] == "family" && changed[1] == "genus":
			default:
				t.Errorf("%s changes %v; a control may change only its own setting", href, changed)
			}
		}
		if checked < 100 {
			t.Errorf("only %d links audited", checked)
		}
		// The forms send every parameter but their own.
		forms := 0
		for _, f := range regexp.MustCompile(`(?s)<form class="([^"]+)" action="/" method="get"[^>]*>(.*?)</form>`).FindAllStringSubmatch(body, -1) {
			forms++
			q := url.Values{}
			for _, h := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(f[2], -1) {
				q.Add(h[1], html.UnescapeString(h[2]))
			}
			if strings.HasPrefix(f[1], "search") {
				q["q"] = orig["q"]
				q["find"] = orig["find"]
			} else if strings.HasPrefix(f[1], "placesearch") {
				q["place"] = orig["place"]
			} else {
				q["show"] = orig["show"]
			}
			if c := diff(q); len(c) != 0 {
				t.Errorf("the %s form loses %v", f[1], c)
			}
		}
		if forms != 3 {
			t.Errorf("audited %d forms, want 3 (showfirst, search, placesearch)", forms)
		}
		// The templates the browser fills in.
		here := controlNamed(t, p, "Place").HereURL
		hq, _ := url.ParseQuery(strings.TrimPrefix(strings.Replace(here, hereSlot, "CA", 1), "/?"))
		if c := diff(hq); !slices.Equal(c, []string{"region"}) {
			t.Errorf("Here changes %v, want only the region", c)
		}
		nq, _ := url.ParseQuery(strings.TrimPrefix(strings.Replace(p.HereNowTemplate, hereSlot, "CA", 1), "/?"))
		if c := diff(nq); !slices.Equal(c, hereNow) {
			t.Errorf("the birds around you now changes %v, want the region, the month, and leaving Pinned only", c)
		}
		// A species page carries only its units and names; Back returns by
		// history (TestSpeciesBackUsesHistory).
		tl := p.Tiles[0]
		if want := "/species/" + tl.S.ID + "?names=world&units=metric"; string(tl.DetailURL) != want {
			t.Errorf("%s's species page is %s, want %s", tl.S.ID, tl.DetailURL, want)
		}
	}
	// The reported bug: a month from Pinned only stays Pinned only.
	if got := string(nextToggle(url.Values{"by": {"length"}, "pin": {"blujay"}, "show": {"pinned"}}, "month", "Nov")); got != "/?by=length&month=Nov&pin=blujay&show=pinned" {
		t.Errorf("choosing Nov from Pinned only goes to %s", got)
	}
}

// TestNextShortValues checks what each setting's summary says, kept short:
// the order as its name and an arrow, months by their three letters, all
// for every region, imperial or metric, and North Amer or world.
//
// Verifies: app.nextViewDrawsOneSet
func TestNextShortValues(t *testing.T) {
	s := newTestServer(t)
	fixNextClock(t, time.October)
	values := func(target string) map[string]string {
		out := map[string]string{}
		for _, c := range nextAt(s, target).Controls {
			out[c.Label] = c.Value
		}
		return out
	}
	for target, want := range map[string]map[string]string{
		"/":           {"Order by": "frequency \u2193", "Month": "all", "Place": "all", "Units": "imperial", "Names": "North Amer"},
		"/?month=Oct": {"Month": "Oct"},
		"/?by=length&month=May&month=Jun&units=metric&names=world": {"Order by": "length \u2191", "Month": "May or Jun", "Units": "metric", "Names": "world"},
		"/?by=mass&rev=1": {"Order by": "mass \u2193"},
	} {
		got := values(target)
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s: %s reads %q, want %q", target, k, got[k], v)
			}
		}
	}
	// Units' choices carry the names its summary reads.
	for _, c := range nextAt(s, "/").Controls {
		if c.Label != "Units" {
			continue
		}
		var labels []string
		for _, ch := range c.Groups[0].Choices {
			labels = append(labels, ch.Label)
		}
		if !slices.Equal(labels, []string{"Imperial", "Metric"}) {
			t.Errorf("Units offers %v, want Imperial and Metric, as its summary reads", labels)
		}
	}
}

//go:embed testdata/detail_back_probe.js
var detailBackProbe string

// TestSpeciesBackUsesHistory checks Back on a species page in headless
// Chrome: reached from the home page, it goes back by the browser's history,
// so the home page returns as it was; opened from a shared link, it follows
// its link to the home page in the species page's units and names. Species
// links from the home page carry only those two settings.
//
// Verifies: app.nextViewDrawsOneSet
func TestSpeciesBackUsesHistory(t *testing.T) {
	s := newTestServer(t)
	p := nextAt(s, "/?by=mass&month=all&units=metric&pin=amecro&region=USA.10_1&show=all")
	if len(p.Tiles) == 0 || string(p.Tiles[0].DetailURL) != "/species/"+p.Tiles[0].S.ID+"?units=metric" {
		t.Fatalf("the first tile links to %q; want its species page with only the units", p.Tiles[0].DetailURL)
	}
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); Back was not tested in a browser")
	}
	ts := httptest.NewServer(instrument(s, detailBackProbe, nil))
	defer ts.Close()
	for _, c := range []struct {
		name, start string
		back        int
		followed    bool
	}{
		{"from the home page", "/?by=mass&month=all&units=metric", 1, false},
		{"from a shared link", "/species/amecro?units=metric", 0, true},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
			"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
			"--disable-component-update", "--disable-sync", "--disable-extensions",
			"--user-data-dir="+t.TempDir(), "--virtual-time-budget=5000",
			"--dump-dom", ts.URL+c.start).Output()
		cancel()
		if err != nil {
			t.Fatalf("%s: chrome: %v", c.name, err)
		}
		m := dataAttr("data-probe").FindSubmatch(out)
		if m == nil {
			t.Fatalf("%s: no result from the probe", c.name)
		}
		var res struct {
			Back     int    `json:"back"`
			Followed bool   `json:"followed"`
			Href     string `json:"href"`
			Text     string `json:"text"`
		}
		if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
			t.Fatalf("%s: reading the probe: %v", c.name, err)
		}
		if res.Back != c.back || res.Followed != c.followed || res.Href != "/?units=metric" || res.Text != "\u2190 back" {
			t.Errorf("%s: Back (%q, to %s) went back %d times and followed its link %t; want %d and %t",
				c.name, res.Text, res.Href, res.Back, res.Followed, c.back, c.followed)
		}
	}
}

// TestNextTiers checks the home page's tiers and histogram: the matching
// birds break into tiers as the classic view's sections do, each bird
// within its tier's range and the tiers in the order shown; a heading comes
// before the first drawn bird of each tier drawn, and only those; the
// histogram has a bar per tier, linking to its heading on the page when
// drawn and with every bird shown when not; reversed, the tiers run the
// other way; and frequency tiers are decades of "1 in N".
//
// Verifies: app.nextViewDrawsOneSet
func TestNextTiers(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	for _, c := range []struct {
		target string
		rev    bool
	}{{"/?by=length", false}, {"/?by=length&rev=1", true}, {"/?by=mass&show=all", false}} {
		p := nextAt(s, c.target)
		if len(p.Tiers) < 5 {
			t.Fatalf("%s: %d tiers", c.target, len(p.Tiers))
		}
		total := 0
		for i, tr := range p.Tiers {
			total += tr.Count
			if tr.Index != i+1 || tr.Min == "" || tr.Max == "" {
				t.Errorf("%s: tier %d reads %+v", c.target, i+1, tr)
			}
		}
		if total != p.Count {
			t.Errorf("%s: the tiers hold %d birds, the set %d", c.target, total, p.Count)
		}
		// Headings: one before the first drawn bird of each drawn tier, in
		// order, and each tile's bird within the tier above it.
		var heads []int
		var cur *nextTier
		var prev float64
		for _, it := range p.Items {
			switch {
			case it.Tier != nil:
				cur = it.Tier
				heads = append(heads, it.Tier.Index)
			case it.Tile != nil:
				if cur == nil {
					t.Fatalf("%s: a tile comes before any heading", c.target)
				}
				v := it.Tile.S.TotalLength.Value
				if strings.Contains(c.target, "mass") {
					v = it.Tile.S.Mass.Value
				}
				if prev != 0 && (v < prev) != c.rev && v != prev {
					t.Errorf("%s: %s out of order", c.target, it.Tile.S.ID)
				}
				prev = v
			}
		}
		drawn := 0
		for _, tr := range p.Tiers {
			if tr.Drawn {
				drawn++
			}
		}
		if len(heads) != drawn || !slices.IsSorted(heads) {
			t.Errorf("%s: headings %v for %d drawn tiers", c.target, heads, drawn)
		}
		// The histogram: a bar per tier, empty steps between.
		bars := 0
		for _, b := range p.Histogram {
			if b.Empty {
				continue
			}
			bars++
			want := "#tier-" + strconv.Itoa(b.Index)
			if !p.Tiers[b.Index-1].Drawn {
				want = string(p.ShowAllURL) + want
			}
			if string(b.URL) != want {
				t.Errorf("%s: tier %d's bar links to %s, want %s", c.target, b.Index, b.URL, want)
			}
		}
		if bars != len(p.Tiers) {
			t.Errorf("%s: %d bars for %d tiers", c.target, bars, len(p.Tiers))
		}
		if strings.Contains(c.target, "show=all") && drawn != len(p.Tiers) {
			t.Errorf("%s: %d of %d tiers drawn with every bird shown", c.target, drawn, len(p.Tiers))
		}
	}
	// Reversed, the first tier is the largest birds.
	up, down := nextAt(s, "/?by=length"), nextAt(s, "/?by=length&rev=1")
	if up.Tiers[0].Min != down.Tiers[len(down.Tiers)-1].Min || up.Tiers[len(up.Tiers)-1].Max != down.Tiers[0].Max {
		t.Errorf("reversed tiers do not mirror: first %+v, last %+v", down.Tiers[0], down.Tiers[len(down.Tiers)-1])
	}
	// Frequency: decades of "1 in N", most recorded first.
	f := nextAt(s, "/")
	if !strings.HasPrefix(f.Tiers[0].Min, "1 in ") || f.Tiers[0].Label != "Frequency" {
		t.Errorf("the first frequency tier reads %+v", f.Tiers[0])
	}
	// Each length tier holds the birds up to 10% longer than its first, and
	// the next tier starts past that (product.sectionThresholdDefault).
	all := nextAt(s, "/?by=length&show=all")
	var first, prevFirst float64
	cur := -1
	for _, it := range all.Items {
		switch {
		case it.Tier != nil:
			cur, prevFirst, first = it.Tier.Index, first, 0
		case it.Tile != nil:
			v := it.Tile.S.TotalLength.Value
			if first == 0 {
				first = v
				if prevFirst != 0 && v <= prevFirst*1.10 {
					t.Errorf("tier %d starts at %.1f mm, within 10%% of tier %d's first, %.1f mm", cur, v, cur-1, prevFirst)
				}
			} else if v > first*1.10+1e-9 {
				t.Errorf("tier %d holds %s at %.1f mm, more than 10%% past its first, %.1f mm", cur, it.Tile.S.ID, v, first)
			}
		}
	}
	body := mustGet(t, s, "/?by=length")
	drawnTiers := 0
	for _, tr := range nextAt(s, "/?by=length").Tiers {
		if tr.Drawn {
			drawnTiers++
		}
	}
	if !strings.Contains(body, `<header id="top">`) || strings.Count(body, `<a class="totop" href="#top">back to top</a>`) != drawnTiers {
		t.Errorf("want a back to top link, to the header, beside each of the %d drawn tiers", drawnTiers)
	}
	if !strings.Contains(body, `<h3 class="tierhd" id="tier-1"><span class="tier">Length Tier 1</span>`) ||
		!strings.Contains(body, `<nav class="hist" aria-label="Birds in each tier">`) {
		t.Error("the page draws no tier heading or histogram")
	}
}

// TestBandingCodesOnThePages checks where the banding codes show: beside
// the name with the eBird code on every tile, on the species page, and in
// the find box's list, which finds a bird by its code in any case. Addresses
// stay the eBird code, which every bird has: /species/AMRO is no page.
//
// Verifies: app.bandingCodesShown
func TestBandingCodesOnThePages(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)
	codes := `<span class="cnname">American Robin</span><span class="code banding" title="Banding code, from the USGS Bird Banding Laboratory">AMRO</span><span class="code" title="eBird code">(amerob)</span>`
	if !strings.Contains(mustGet(t, s, "/?pin=amerob"), codes) {
		t.Error("American Robin's tile does not show AMRO and (amerob) beside its name")
	}
	if !strings.Contains(mustGet(t, s, "/species/amerob"), codes) {
		t.Error("the species page does not show AMRO and (amerob) beside the name")
	}
	for _, q := range []string{"AMRO", "amro"} {
		p := nextAt(s, "/?find="+q)
		if len(p.Matches) != 1 || p.Matches[0].ID != "amerob" || p.Matches[0].Banding != "AMRO" {
			t.Errorf("find=%s lists %+v; want American Robin alone, with AMRO", q, p.Matches)
		}
	}
	if !strings.Contains(mustGet(t, s, "/?find=amro"), `American Robin</a> <span class="code">AMRO</span> <span class="code">(amerob)</span> <i>Turdus migratorius</i>`) {
		t.Error("the find list does not show AMRO and (amerob) beside the name")
	}
	for _, path := range []string{"/species/AMRO", "/species/amro"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404: addresses use the eBird code", path, w.Code)
		}
	}
}

//go:embed testdata/detail_pin_probe.js
var detailPinProbe string

// TestSpeciesPinAsksTheHomePage checks the species page's Pin in headless
// Chrome: opened from the home page, it shows whether the bird is pinned
// there, and clicking it goes back and leaves the bird for the home page,
// which, loaded again, asks for its own address with that bird toggled.
// Without the script it is a link to the home page with the bird pinned, and
// a bird left off the home page has none.
//
// Verifies: app.nextViewDrawsOneSet
func TestSpeciesPinAsksTheHomePage(t *testing.T) {
	s := newTestServer(t)
	body := mustGet(t, s, "/species/amecro")
	if !strings.Contains(body, `<a class="btn pinbtn" href="/?pin=amecro" data-pin="amecro" aria-pressed="false">`) {
		t.Error("the species page has no Pin linking to the home page with the bird pinned")
	}
	real := newTestServerReal(t)
	exotic := ""
	for i := range real.all.Species {
		if real.all.Species[i].Exotic != "" {
			exotic = real.all.Species[i].ID
			break
		}
	}
	if exotic == "" {
		t.Fatal("the dataset has no bird left off the home page; the check needs one")
	}
	if strings.Contains(mustGet(t, real, "/species/"+exotic), `data-pin=`) {
		t.Errorf("%s, left off the home page, has a Pin", exotic)
	}
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); the species page's Pin was not tested in a browser")
	}
	var mu sync.Mutex
	var requests []string
	ts := httptest.NewServer(instrument(s, detailPinProbe, func(uri string) {
		mu.Lock()
		requests = append(requests, uri)
		mu.Unlock()
	}))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
		"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
		"--disable-component-update", "--disable-sync", "--disable-extensions",
		"--user-data-dir="+t.TempDir(), "--virtual-time-budget=8000",
		"--dump-dom", ts.URL+"/?month=all&pin=annhum").Output()
	if err != nil {
		t.Fatalf("chrome: %v", err)
	}
	m := dataAttr("data-probe").FindSubmatch(out)
	if m == nil {
		t.Fatal("no result from the probe")
	}
	type frame struct {
		Label, Pressed, Toggle string
		Back                   int
	}
	var res struct{ SpeciesA, SpeciesB frame }
	if err := json.Unmarshal([]byte(html.UnescapeString(string(m[1]))), &res); err != nil {
		t.Fatalf("reading the probe: %v", err)
	}
	if a := res.SpeciesA; a.Label != "Pin" || a.Pressed != "false" || a.Back != 1 || a.Toggle != "amecro" {
		t.Errorf("amecro's Pin: %+v; want Pin, not pressed, going back once and leaving amecro to toggle", a)
	}
	if b := res.SpeciesB; b.Label != "Unpin" || b.Pressed != "true" {
		t.Errorf("annhum's Pin: %+v; want Unpin, pressed, since the home page pins it", b)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Contains(requests, "/?month=all&pin=annhum&bird=amecro") {
		t.Errorf("the home page, loaded again, did not ask to toggle amecro; requests %v", requests)
	}
}

// TestPinnedGroupLeadsThePage asserts product.nextView's Pinned group: with birds pinned, a
// group heading naming how many comes before the first tier, then the pinned birds' tiles in the
// page's order, each with its own anchor; the tiers follow with the pinned birds still in them;
// the pinned list links into the group; the histogram is unchanged; with nothing pinned there is
// no group; and under Pinned only the group is the whole page, reversed with the order.
//
// Verifies: app.pinnedGroupLeads
func TestPinnedGroupLeadsThePage(t *testing.T) {
	s := newTestServer(t)
	body := mustGet(t, s, "/?month=all&by=length&pin=greblu&pin=annhum")
	group := strings.Index(body, `id="pinned-birds"`)
	tier := strings.Index(body, `id="tier-1"`)
	if group < 0 || tier < 0 || group > tier {
		t.Fatalf("the Pinned group heading is at %d and the first tier at %d; the group leads", group, tier)
	}
	if !regexp.MustCompile(`(?s)id="pinned-birds"[^>]*>.*?Pinned.*?2 birds`).MatchString(body[group:tier]) {
		t.Errorf("the group heading does not name its 2 birds: %q", body[group:min(group+300, tier)])
	}
	// In the group, in the page's order: the hummingbird is shorter than the heron.
	a, b := strings.Index(body[group:tier], `id="p-annhum"`), strings.Index(body[group:tier], `id="p-greblu"`)
	if a < 0 || b < 0 || a > b {
		t.Errorf("the group holds annhum at %d and greblu at %d; want both, shortest first", a, b)
	}
	if strings.Count(body[group:tier], `class="tilewrap`) != 2 {
		t.Errorf("the group holds %d tiles, want the 2 pinned", strings.Count(body[group:tier], `class="tilewrap`))
	}
	// Still in their tiers below.
	for _, id := range []string{"annhum", "greblu"} {
		if !strings.Contains(body[tier:], `id="s-`+id+`"`) {
			t.Errorf("%s is pinned but has left its tier", id)
		}
		if !strings.Contains(body, `class="btn pinname" href="#p-`+id+`"`) {
			t.Errorf("the pinned list does not link %s to its tile in the group", id)
		}
	}
	// The histogram is the tiers', pinned or not.
	bars := regexp.MustCompile(`(?s)<nav class="hist".*?</nav>`)
	if bars.FindString(body) != bars.FindString(mustGet(t, s, "/?month=all&by=length")) {
		t.Error("pinning changed the histogram; it counts the tiers only")
	}
	if strings.Contains(mustGet(t, s, "/?month=all&by=length"), `id="pinned-birds"`) {
		t.Error("with nothing pinned, the page still has a Pinned group")
	}
	// Pinned only: the group is the page, and reverses with the order.
	only := mustGet(t, s, "/?month=all&by=length&rev=1&pin=greblu&pin=annhum&show=pinned")
	if !strings.Contains(only, `id="pinned-birds"`) || strings.Contains(only, `class="tierhd" id="tier-`) {
		t.Error("under Pinned only the page should be the Pinned group, with no tiers")
	}
	if a, b := strings.Index(only, `id="p-annhum"`), strings.Index(only, `id="p-greblu"`); a < 0 || b < 0 || b > a {
		t.Errorf("reversed, the group holds greblu at %d and annhum at %d; want the heron first", b, a)
	}
}

// TestReportingFrequencyFilters asserts product.reportingFrequencyFilter: at each threshold the page draws exactly the
// birds whose share of the observations in view meets it, a pinned bird is drawn whatever the
// setting, the setting offers All and the three thresholds with the chosen one marked, the heading
// names it, and a value it does not offer is ignored.
//
// Verifies: app.nextViewDrawsOneSet
func TestReportingFrequencyFilters(t *testing.T) {
	s := newTestServer(t)
	all := nextAt(s, "/?show=all&month=all")
	share := map[string][2]int64{}
	for _, tl := range all.Tiles {
		n, d := shareIn(tl.S, s.ds, options{})
		share[tl.S.ID] = [2]int64{n, d}
	}
	kept := func(id string, n int64) bool {
		v := share[id]
		return v[1] > 0 && v[0]*n >= v[1]
	}
	narrowed := false
	for _, n := range []int64{100, 1000, 10000} {
		p := nextAt(s, fmt.Sprintf("/?show=all&month=all&freq=%d", n))
		got := map[string]bool{}
		for _, tl := range p.Tiles {
			got[tl.S.ID] = true
		}
		for id := range share {
			if got[id] != kept(id, n) {
				v := share[id]
				t.Errorf("freq=%d: %s drawn %v at %d in %d", n, id, got[id], v[0], v[1])
			}
		}
		if len(p.Tiles) < len(all.Tiles) && len(p.Tiles) > 0 {
			narrowed = true
		}
		if !strings.Contains(p.Title, "· At least 1 in "+comma(n)) {
			t.Errorf("freq=%d: the heading reads %q", n, p.Title)
		}
	}
	if !narrowed {
		t.Fatal("no threshold narrowed the fixture to some but not all of its birds; the check proves little")
	}
	// A pinned bird the threshold leaves out is still drawn.
	var rare string
	for id := range share {
		if !kept(id, 100) {
			rare = id
		}
	}
	if p := nextAt(s, "/?show=all&month=all&freq=100&pin="+rare); !hasTile(p, rare) {
		t.Errorf("%s, pinned, is not drawn under freq=100; pins stay whatever the setting", rare)
	}
	c := nextAt(s, "/?freq=1000")
	var hc *nextControl
	for i := range c.Controls {
		if c.Controls[i].Label == "Reporting frequency" {
			hc = &c.Controls[i]
		}
	}
	if hc == nil {
		t.Fatal("no Reporting frequency setting")
	}
	var labels []string
	for _, ch := range hc.Groups[0].Choices {
		labels = append(labels, ch.Label)
		if ch.On != (ch.Label == "1 in 1,000") {
			t.Errorf("with freq=1000, %s is on %v", ch.Label, ch.On)
		}
	}
	if strings.Join(labels, "|") != "All|1 in 100|1 in 1,000|1 in 10,000" || hc.Value != "1 in 1,000" {
		t.Errorf("Reporting frequency offers %v, reading %q", labels, hc.Value)
	}
	if p := nextAt(s, "/?show=all&month=all&freq=5"); len(p.Tiles) != len(all.Tiles) || strings.Contains(p.Title, "At least") {
		t.Errorf("freq=5, a value not offered, draws %d of %d birds, heading %q; it is ignored", len(p.Tiles), len(all.Tiles), p.Title)
	}
	// common= was the parameter's name until 2026-11-08 (decisions.reportingFrequencyParam).
	for from, to := range map[string]string{
		"/?common=1000&by=mass":             "/?by=mass&freq=1000",
		"/?common=100&freq=10000&month=May": "/?freq=10000&month=May",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, from, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("GET %s = %d to %q, want 301 to %s", from, w.Code, w.Header().Get("Location"), to)
		}
	}
}

// TestHabitatGroupsFilter asserts the habitat groups as shortcuts (decisions.habitatGroupShortcuts):
// the setting offers a line per group, its shortcut and then its habitats; the shortcut selects the
// group's habitats, adding to any others, or clears them all when all are on; each habitat still
// toggles on its own; addresses name AVONET's habitats and are never redirected; and the heading
// names a fully chosen group.
//
// Verifies: app.habitatGroupsFilter
func TestHabitatGroupsFilter(t *testing.T) {
	s := newTestServer(t)
	ctl := func(url string) nextControl {
		t.Helper()
		for _, c := range nextAt(s, url).Controls {
			if c.Label == "Habitat" {
				return c
			}
		}
		t.Fatalf("%s has no Habitat setting", url)
		return nextControl{}
	}
	var lines []string
	if !ctl("/").Leads {
		t.Error("Habitat does not set its group names in a column")
	}
	for _, g := range ctl("/").Groups {
		var ls []string
		if g.Lead == nil {
			t.Fatalf("a Habitat line has no lead: %v", g.Choices)
		}
		ls = append(ls, g.Lead.Label)
		if len(g.Choices) > 0 {
			ls = append(ls, "|")
		}
		for _, ch := range g.Choices {
			ls = append(ls, ch.Label)
		}
		lines = append(lines, strings.Join(ls, " "))
	}
	want := []string{
		"All",
		"Shore and sea | Shore and estuary Sea near shore Open ocean",
		"Fresh water | Marsh and lake River and stream",
		"Woods | Forest Woodland",
		"Open country | Grassland Shrubland Desert Rock and scree",
		"Towns and farmland",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("Habitat offers\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	if g := ctl("/").Groups[0]; !g.NoRule || !g.Lead.On || g.Lead.Label != "All" {
		t.Error("Habitat's All does not head the column of group names, marked and without a rule")
	}
	// Diet is grouped by AVONET's trophic levels, as Habitat is by its groups (product.habitatAndDietFilters).
	dietLines := func(target string) (lines []string, d nextControl) {
		d = controlNamed(t, nextAt(s, target), "Diet")
		for _, g := range d.Groups {
			ls := []string{g.Lead.Label}
			if len(g.Choices) > 0 {
				ls = append(ls, "|")
			}
			for _, ch := range g.Choices {
				ls = append(ls, ch.Label)
			}
			lines = append(lines, strings.Join(ls, " "))
		}
		return lines, d
	}
	lines, diet := dietLines("/?niche=Granivore")
	wantDiet := []string{
		"All",
		"Plants | Eats seeds Eats fruit Drinks nectar Eats plants Eats water plants Drinks sap",
		"Animals | Eats insects Hunts animals Hunts in water",
		"Scavenges",
		"Eats anything",
	}
	if !diet.Leads || strings.Join(lines, "\n") != strings.Join(wantDiet, "\n") {
		t.Errorf("Diet offers\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(wantDiet, "\n"))
	}
	if plants := diet.Groups[1].Lead; plants.On || string(plants.URL) != "/?niche=Granivore&niche=Frugivore&niche=Nectarivore&niche=Herbivore+terrestrial&niche=Herbivore+aquatic&niche=Sap" {
		t.Errorf("from Eats seeds, Plants is on %v going to %s; want off, adding the rest of its line", plants.On, plants.URL)
	}
	plantsAll := "/?month=all&niche=Granivore&niche=Frugivore&niche=Nectarivore&niche=Herbivore+terrestrial&niche=Herbivore+aquatic&niche=Sap"
	if _, d := dietLines(plantsAll); !d.Groups[1].Lead.On || string(d.Groups[1].Lead.URL) != "/?month=all" {
		t.Errorf("with every plant food chosen, Plants is on %v going to %s; want on, clearing them", d.Groups[1].Lead.On, d.Groups[1].Lead.URL)
	}
	if p := nextAt(s, plantsAll); !strings.Contains(p.Title, "Diet: Plants") {
		t.Errorf("every plant food is headed %q; want Diet: Plants", p.Title)
	}
	coast := func(url string) (shortcut, coastal, marine nextChoice) {
		t.Helper()
		g := ctl(url).Groups[1]
		return *g.Lead, g.Choices[0], g.Choices[1]
	}
	for _, c := range []struct {
		url              string
		on               bool
		shortcut, single string
	}{
		{"/", false, "/?habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore", "/?habitat=Coastal"},
		{"/?habitat=Forest&habitat=Coastal", false, "/?habitat=Forest&habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore", "/?habitat=Forest"},
		{"/?habitat=Marine-inshore&habitat=Marine-offshore&habitat=Coastal&habitat=Forest", true, "/?habitat=Forest", "/?habitat=Marine-inshore&habitat=Marine-offshore&habitat=Forest"},
		{"/?habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore", true, "/", "/?habitat=Marine-inshore&habitat=Marine-offshore"},
	} {
		sc, coastal, _ := coast(c.url)
		if sc.On != c.on || string(sc.URL) != c.shortcut {
			t.Errorf("at %s, Shore and sea is on %v going to %s; want on %v going to %s", c.url, sc.On, sc.URL, c.on, c.shortcut)
		}
		if string(coastal.URL) != c.single {
			t.Errorf("at %s, Shore and estuary goes to %s, want %s", c.url, coastal.URL, c.single)
		}
	}
	if _, coastal, inshore := coast("/?habitat=Coastal"); !coastal.On || inshore.On {
		t.Errorf("with habitat=Coastal, Shore and estuary is on %v and Sea near shore %v", coastal.On, inshore.On)
	}

	all := nextAt(s, "/?show=all&month=all")
	p := nextAt(s, "/?show=all&month=all&habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore")
	got := map[string]bool{}
	for _, tl := range p.Tiles {
		got[tl.S.ID] = true
	}
	for _, tl := range all.Tiles {
		in := false
		for _, a := range tl.S.Habitats {
			in = in || a.Value == "Coastal" || strings.HasPrefix(a.Value, "Marine-")
		}
		if got[tl.S.ID] != in {
			t.Errorf("Shore and sea: %s drawn %v, has %v", tl.S.ID, got[tl.S.ID], tl.S.Habitats)
		}
	}
	if !hasTile(p, "greblu") {
		t.Error("Shore and sea omits the heron, whose BirdView habitat is Coastal")
	}
	for url, heading := range map[string]string{
		"/?month=all&habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore&habitat=Forest": "Habitat: Shore and sea or Forest",
		"/?month=all&habitat=Marine-inshore&habitat=Marine-offshore":                                "Habitat: Open sea",
		"/?month=all&habitat=Marine-offshore":                                                       "Habitat: Open ocean",
	} {
		if p := nextAt(s, url); !strings.Contains(p.Title, heading) {
			t.Errorf("%s is headed %q, want %q in it", url, p.Title, heading)
		}
		if v := ctl(url).Value; !strings.Contains(heading, v) {
			t.Errorf("%s's Habitat reads %q, want it in %q", url, v, heading)
		}
	}
	for _, url := range []string{"/?habitat=Marine-offshore&by=mass", "/?habitat=Forest&habitat=Woodland"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
		if w.Code != http.StatusOK {
			t.Errorf("GET %s = %d to %q, want 200: AVONET's habitats are the address", url, w.Code, w.Header().Get("Location"))
		}
	}
}

// TestAllAlwaysOffered asserts that every setting that can be all offers All exactly once, first,
// whether or not the setting is all, and marks it only when it is, so the choices do not move.
//
// Verifies: app.allAlwaysOffered
func TestAllAlwaysOffered(t *testing.T) {
	countiesOn(t)
	s, err := newServer(countyDataset())
	if err != nil {
		t.Fatal(err)
	}
	settings := []string{"Birds", "Month", "Place", "Reporting frequency", "Family", "Habitat", "Diet"}
	all := "/"
	narrow := "/?region=USA.5.19_1&month=May&freq=1000&family=Corvidae&habitat=Forest&niche=Granivore"
	allRe := regexp.MustCompile(`<a class="btn( on)?" href="[^"]*"[^>]*>All</a>`)
	for _, c := range []struct {
		url    string
		marked map[string]bool
	}{
		{all, map[string]bool{"Birds": true, "Month": true, "Place": true, "Reporting frequency": true, "Family": true, "Habitat": true, "Diet": true}},
		{narrow, map[string]bool{}},
	} {
		_, body := get(t, s, c.url)
		for _, name := range settings {
			i := strings.Index(body, `data-ctl="`+name+`"`)
			if i < 0 {
				t.Errorf("%s has no %s setting", c.url, name)
				continue
			}
			pop := body[i:]
			pop = pop[:strings.Index(pop, "</details>")]
			found := allRe.FindAllStringSubmatchIndex(pop, -1)
			if len(found) != 1 {
				t.Errorf("at %s, %s offers All %d times, want once", c.url, name, len(found))
				continue
			}
			if first := strings.Index(pop, `<a class="`); first != found[0][0] {
				t.Errorf("at %s, %s's All is not its first choice", c.url, name)
			}
			if marked := found[0][2] >= 0; marked != c.marked[name] {
				t.Errorf("at %s, %s's All is marked %v, want %v", c.url, name, marked, c.marked[name])
			}
		}
	}
}

// TestOpenOceanFilter asserts decisions.openOceanSplit in the filter: an address naming Marine, as
// the filter wrote before 2026-11-09, redirects permanently to both refinements; each refinement
// draws exactly the birds that carry it; and a bird's page shows its refinement as derived, with its
// evidence and a link to the guide.
//
// Verifies: app.openOceanFilter
func TestOpenOceanFilter(t *testing.T) {
	s := newTestServer(t)
	for from, to := range map[string]string{
		"/?habitat=Marine&by=mass":                 "/?by=mass&habitat=Marine-inshore&habitat=Marine-offshore",
		"/?habitat=Coastal&habitat=Marine":         "/?habitat=Coastal&habitat=Marine-inshore&habitat=Marine-offshore",
		"/?habitat=Marine&habitat=Marine-offshore": "/?habitat=Marine-inshore&habitat=Marine-offshore",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, from, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != to {
			t.Errorf("GET %s = %d to %q, want 301 to %s", from, w.Code, w.Header().Get("Location"), to)
		}
	}
	all := nextAt(s, "/?show=all&month=all")
	for _, v := range []string{"Marine-inshore", "Marine-offshore"} {
		p := nextAt(s, "/?show=all&month=all&habitat="+v)
		for _, tl := range all.Tiles {
			has := false
			for _, a := range tl.S.Habitats {
				has = has || a.Value == v
			}
			if hasTile(p, tl.S.ID) != has {
				t.Errorf("habitat=%s: %s drawn %v, carries it %v", v, tl.S.ID, hasTile(p, tl.S.ID), has)
			}
		}
	}
	if !hasTile(nextAt(s, "/?show=all&month=all&habitat=Marine-inshore"), "thimur") {
		t.Error("Sea near shore omits the murre, which carries it")
	}
	_, body := get(t, s, "/species/thimur")
	for _, want := range []string{"Sea near shore", "derived", "more than 10 km from shore", "/docs/data#open-ocean-or-near-shore"} {
		if !strings.Contains(body, want) {
			t.Errorf("the murre's page lacks %q", want)
		}
	}
}

// TestTextFilterNarrowsAndComposes checks server-side main-list text filtering
// (q=): matching with searchMatches across names, codes, families, orders, and
// punctuation; composition with Place, Month, Family, Habitat, Diet, Reporting
// frequency, and Birds presets; pinned birds staying drawn; heading, chip, and
// free search input; show= preservation; Reset vs. Clear pins; blank/punctuation
// q= 303 redirects; and no-JS Filter list behavior.
//
// Verifies: app.textFilterNarrowsMainList
func TestTextFilterNarrowsAndComposes(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)

	// 1. Broad queries (> 10 birds) and matching across names, codes, taxa, and punctuation.
	for _, q := range []string{"plover", "warbler", "Charadrius", "AMRO", "amerob", "Corvidae", "Strigiformes", "chuck will"} {
		want := goMatches(s, q)
		if len(want) == 0 {
			t.Fatalf("fixture setup: %q matched 0 birds", q)
		}
		if (q == "plover" || q == "warbler") && len(want) <= nextFindLimit {
			t.Fatalf("%q matched %d birds, want > %d", q, len(want), nextFindLimit)
		}
		got := tileIDs(nextAt(s, "/?show=all&q="+url.QueryEscape(q)))
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("q=%q drew %v, want %v", q, got, want)
		}
	}
	if got := tileIDs(nextAt(s, "/?q=AMRO")); !slices.Equal(got, []string{"amerob"}) {
		t.Errorf("q=AMRO drew %v, want [amerob]", got)
	}
	if got := tileIDs(nextAt(s, "/?q=chuck+will")); !slices.Equal(got, []string{"chwwid"}) {
		t.Errorf("q='chuck will' drew %v, want [chwwid]", got)
	}

	// 2. Composes with Place, Month, Family, Habitat, Diet, Reporting frequency, and Birds presets.
	shore := birdPresets[0].query() // Shorebirds
	for _, c := range []struct {
		name, base, q, wantTitle string
	}{
		{"Place", "/?region=USA.33_1", "plover", ""},
		{"Month", "/?month=May", "warbler", ""},
		{"Family", "/?family=Parulidae", "yellow", ""},
		{"Habitat", "/?habitat=Forest", "warbler", ""},
		{"Diet", "/?niche=Invertivore", "plover", ""},
		{"Reporting frequency", "/?freq=1000", "warbler", ""},
		{"Birds preset", "/?" + shore.Encode(), "plover", "Showing shorebirds in every month · Matching \u201cplover\u201d"},
	} {
		baseTiles := tileIDs(nextAt(s, c.base+"&show=all"))
		var want []string
		for _, id := range baseTiles {
			if searchMatches(s.search[id], c.q) {
				want = append(want, id)
			}
		}
		if len(want) == 0 || len(want) >= len(baseTiles) {
			t.Fatalf("%s + q=%q setup: narrowed %d -> %d (need strict non-empty subset)", c.name, c.q, len(baseTiles), len(want))
		}
		slices.Sort(want)
		p := nextAt(s, c.base+"&show=all&q="+url.QueryEscape(c.q))
		got := tileIDs(p)
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s + q=%q drew %v, want %v", c.name, c.q, got, want)
		}
		if c.wantTitle != "" && p.Title != c.wantTitle {
			t.Errorf("%s title = %q, want %q", c.name, p.Title, c.wantTitle)
		}
	}

	// 3. Heading, removable chip, empty search box when find= absent, and coexisting find= + q=.
	_, body := get(t, s, "/?show=all&q=plover")
	if !strings.Contains(body, `<h2 class="settitle">Showing birds in every month · Matching “plover”</h2>`) {
		t.Errorf("heading missing Matching “plover”:\n%s", body[:min(len(body), 3000)])
	}
	if !strings.Contains(body, `<span class="qchip">Matching &ldquo;plover&rdquo; <a class="qclear" href="/?show=all" rel="nofollow"`) {
		t.Errorf("missing removable .qchip with href=/?show=all")
	}
	if !strings.Contains(body, `<input type="search" name="q" value=""`) {
		t.Errorf("search input was not left empty when find= is absent")
	}
	pBoth := nextAt(s, "/?show=all&q=plover&find=robin")
	if pBoth.Find != "robin" || pBoth.Query != "plover" {
		t.Fatalf("both active: Find=%q Query=%q", pBoth.Find, pBoth.Query)
	}
	if string(pBoth.ClearQueryURL) != "/?find=robin&show=all" {
		t.Errorf("ClearQueryURL = %q, want /?find=robin&show=all", pBoth.ClearQueryURL)
	}
	if string(pBoth.CloseURL) != "/?q=plover&show=all" {
		t.Errorf("CloseURL = %q, want /?q=plover&show=all", pBoth.CloseURL)
	}
	if string(pBoth.FilterURL) != "/?q=robin&show=all" {
		t.Errorf("FilterURL = %q, want /?q=robin&show=all", pBoth.FilterURL)
	}
	_, bodyBoth := get(t, s, "/?show=all&q=plover&find=robin")
	if !strings.Contains(bodyBoth, `<input type="search" name="q" value="robin"`) {
		t.Errorf("search input did not hold find= value while find=robin is open")
	}

	// 4. Pinned birds stay drawn regardless of q=.
	pPin := nextAt(s, "/?q=plover&pin=annhum&show=all")
	if !hasTile(pPin, "annhum") || len(pPin.GroupTiles) != 1 || pPin.GroupTiles[0].S.ID != "annhum" {
		t.Errorf("pinned annhum missing under q=plover (group=%d)", len(pPin.GroupTiles))
	}
	if got := tileIDs(nextAt(s, "/?q=zzzz&pin=amecro")); !slices.Equal(got, []string{"amecro"}) {
		t.Errorf("q=zzzz&pin=amecro drew %v, want [amecro]", got)
	}
	_, bodyEmpty := get(t, s, "/?q=zzzz")
	if !strings.Contains(bodyEmpty, "No birds match.") || !strings.Contains(bodyEmpty, `class="qchip"`) ||
		!strings.Contains(bodyEmpty, `Showing birds in every month · Matching “zzzz”`) {
		t.Errorf("q=zzzz empty page missing empty message, chip, or heading")
	}

	// 5. show=pinned and show=overlay preserved; Reset drops q; Clear pins keeps q.
	if p := nextAt(s, "/?show=pinned&pin=annhum&find=crow"); string(p.FilterURL) != "/?pin=annhum&q=crow&show=pinned" {
		t.Errorf("show=pinned FilterURL = %q", p.FilterURL)
	}
	if p := nextAt(s, "/?show=pinned&pin=annhum&q=crow"); string(p.ClearQueryURL) != "/?pin=annhum&show=pinned" {
		t.Errorf("show=pinned ClearQueryURL = %q", p.ClearQueryURL)
	}
	if p := nextAt(s, "/?show=overlay&pin=annhum&pin=amecro&find=crow"); string(p.FilterURL) != "/?pin=annhum&pin=amecro&q=crow&show=overlay" {
		t.Errorf("show=overlay FilterURL = %q", p.FilterURL)
	}
	if p := nextAt(s, "/?show=overlay&pin=annhum&pin=amecro&q=crow"); string(p.ClearQueryURL) != "/?pin=annhum&pin=amecro&show=overlay" {
		t.Errorf("show=overlay ClearQueryURL = %q", p.ClearQueryURL)
	}
	if p := nextAt(s, "/?by=mass&q=plover&pin=annhum&show=pinned"); string(p.ResetURL) != "/?pin=annhum" || string(p.ClearPinsURL) != "/?by=mass&q=plover" {
		t.Errorf("Reset=%q ClearPins=%q", p.ResetURL, p.ClearPinsURL)
	}

	// 6. Blank or punctuation-only q= redirects 303; padded valid q= trims and answers 200.
	for from, wantTo := range map[string]string{
		"/?q=":                           "/",
		"/?by=mass&q=+++&pin=amecro":     "/?by=mass&pin=amecro",
		"/?q=---&show=pinned&pin=amecro": "/?pin=amecro&show=pinned",
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, from, nil))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != wantTo {
			t.Errorf("GET %s = %d to %q, want 303 to %s", from, w.Code, w.Header().Get("Location"), wantTo)
		}
	}
	wTrim := httptest.NewRecorder()
	s.ServeHTTP(wTrim, httptest.NewRequest(http.MethodGet, "/?q=+++crow+++", nil))
	if wTrim.Code != http.StatusOK {
		t.Errorf("GET /?q=+++crow+++ = %d, want 200", wTrim.Code)
	}
	if p := nextAt(s, "/?q=+++crow+++"); p.Query != "crow" {
		t.Errorf("trimmed Query = %q, want %q", p.Query, "crow")
	}

	// 7. No-JS Filter list link whenever >= 1 bird matches, absent on 0 matches.
	_, bodyWarb := get(t, s, "/?find=warbler")
	if !strings.Contains(bodyWarb, `<a class="btn findfilter" href="/?q=warbler" rel="nofollow"`) ||
		!strings.Contains(bodyWarb, " or type more to list here.</p>") {
		t.Errorf("no-JS /?find=warbler missing Filter list link or over-limit text")
	}
	_, bodyZero := get(t, s, "/?find=zzzz")
	findsZero := bodyZero[strings.Index(bodyZero, `<div class="finds"`):]
	findsZero = findsZero[:strings.Index(findsZero, "</div>")]
	if strings.Contains(findsZero, "findfilter") {
		t.Errorf("no-JS /?find=zzzz unexpectedly rendered Filter list:\n%s", findsZero)
	}
}

//go:embed testdata/next_text_filter_probe.js
var nextTextFilterProbe string

// TestTextFilterInTheBrowser exercises next-find.js and text-filter CSS in
// headless Chrome: preventing blank/punctuation Enter submits, preserving show=
// on valid submits and Filter list links, quick-pinning while q= is active,
// and fitting a 360px phone viewport with every element >= 13px.
//
// Verifies: app.textFilterNarrowsMainList
func TestTextFilterInTheBrowser(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome or Chromium found (set BIRDVIEW_CHROME); text filter was not tested in a browser")
	}
	s := newTestServer(t)
	old := nextFindLimit
	nextFindLimit = 2
	t.Cleanup(func() { nextFindLimit = old })

	inner := instrument(s, nextTextFilterProbe, nil)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__phone" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprintf(w, `<!doctype html><html><body style="margin:0">`+
				`<iframe id="f" src="%s" style="border:0;width:%dpx;height:900px"></iframe>`+
				`<script>setInterval(function () {`+
				`var d = document.getElementById('f').contentDocument;`+
				`var v = d && d.documentElement.getAttribute('data-probe');`+
				`if (v) document.documentElement.setAttribute('data-probe', v);`+
				`}, 80);</script></body></html>`,
				html.EscapeString(r.URL.Query().Get("u"))+"#textprobe=phone", phoneWidth)
			return
		}
		inner.ServeHTTP(w, r)
	}))
	defer ts.Close()

	runChrome := func(targetURL string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, chrome, "--headless", "--disable-gpu",
			"--no-first-run", "--no-default-browser-check", "--disable-background-networking",
			"--disable-component-update", "--disable-sync", "--disable-extensions",
			"--hide-scrollbars", "--user-data-dir="+t.TempDir(), "--window-size=1024,900",
			"--virtual-time-budget=5000", "--dump-dom", targetURL).Output()
		if err != nil {
			t.Fatalf("chrome %s: %v", targetURL, err)
		}
		m := dataAttr("data-probe").FindSubmatch(out)
		if m == nil {
			t.Fatalf("no probe result on %s", targetURL)
		}
		return []byte(html.UnescapeString(string(m[1])))
	}

	// 1. Desktop submit guard, form fields, show=pinned preservation, and over-limit Filter list.
	var sub struct {
		EmptyPrevented      bool       `json:"emptyPrevented"`
		PunctPrevented      bool       `json:"punctPrevented"`
		ValidPrevented      bool       `json:"validPrevented"`
		ValidValue          string     `json:"validValue"`
		FormEntries         [][]string `json:"formEntries"`
		OverLimitFound      string     `json:"overLimitFound"`
		OverLimitFilterHref string     `json:"overLimitFilterHref"`
	}
	if err := json.Unmarshal(runChrome(ts.URL+"/?by=mass&pin=annhum&show=pinned&units=metric#textprobe=submit"), &sub); err != nil {
		t.Fatal(err)
	}
	if !sub.EmptyPrevented || !sub.PunctPrevented {
		t.Errorf("emptyPrevented=%v punctPrevented=%v; blank/punctuation submits must be prevented", sub.EmptyPrevented, sub.PunctPrevented)
	}
	if sub.ValidPrevented || sub.ValidValue != "crow" {
		t.Errorf("valid submit prevented=%v value=%q, want false / \"crow\"", sub.ValidPrevented, sub.ValidValue)
	}
	gotParams := url.Values{}
	for _, kv := range sub.FormEntries {
		if len(kv) == 2 {
			gotParams.Add(kv[0], kv[1])
		}
	}
	wantParams := url.Values{"by": {"mass"}, "pin": {"annhum"}, "show": {"pinned"}, "units": {"metric"}, "q": {"crow"}}
	if gotParams.Encode() != wantParams.Encode() {
		t.Errorf("form submitted %s, want %s", gotParams.Encode(), wantParams.Encode())
	}
	if !strings.Contains(sub.OverLimitFound, "or type more to list here.") {
		t.Errorf("over-limit status = %q, want 'or type more to list here.'", sub.OverLimitFound)
	}
	if sub.OverLimitFilterHref != "/?by=mass&pin=annhum&q=a&show=pinned&units=metric" {
		t.Errorf("over-limit Filter list href = %q, want sorted URL preserving show=pinned", sub.OverLimitFilterHref)
	}

	// 2. Active q= keeps box free and quick-pinning keeps both q= and find= open.
	var act struct {
		InitialValue string   `json:"initialValue"`
		ChipText     string   `json:"chipText"`
		ClearHref    string   `json:"clearHref"`
		PinHrefs     []string `json:"pinHrefs"`
		FilterHref   string   `json:"filterHref"`
	}
	if err := json.Unmarshal(runChrome(ts.URL+"/?by=mass&q=american&units=metric#textprobe=active"), &act); err != nil {
		t.Fatal(err)
	}
	if act.InitialValue != "" {
		t.Errorf("search box initial value with active q= was %q, want empty", act.InitialValue)
	}
	if !strings.Contains(act.ChipText, "Matching “american”") || act.ClearHref != "/?by=mass&units=metric" {
		t.Errorf("chip = %q clear = %q, want Matching “american” and /?by=mass&units=metric", act.ChipText, act.ClearHref)
	}
	if len(act.PinHrefs) != 1 || act.PinHrefs[0] != "/?by=mass&q=american&units=metric&find=crow&bird=amecro" {
		t.Errorf("pin hrefs = %v, want single American Crow toggle carrying q=american and find=crow", act.PinHrefs)
	}
	if act.FilterHref != "/?by=mass&q=crow&units=metric" {
		t.Errorf("Filter list href = %q, want /?by=mass&q=crow&units=metric", act.FilterHref)
	}
	landed := follow(t, s, act.PinHrefs[0])
	if landed != "/?by=mass&find=crow&pin=amecro&q=american&units=metric" {
		t.Fatalf("following pin href landed on %q", landed)
	}
	pLanded := nextAt(s, landed)
	if pLanded.Query != "american" || pLanded.Find != "crow" ||
		string(pLanded.CloseURL) != "/?by=mass&pin=amecro&q=american&units=metric" ||
		string(pLanded.ClearQueryURL) != "/?by=mass&find=crow&pin=amecro&units=metric" {
		t.Errorf("landed state mismatch: query=%q find=%q close=%q clear=%q",
			pLanded.Query, pLanded.Find, pLanded.CloseURL, pLanded.ClearQueryURL)
	}

	// 3. Phone 360px fit and >= 13px text size floor across initial, over-limit, and listed states.
	var phone struct {
		States []struct {
			Query        *string            `json:"query"`
			Width        int                `json:"width"`
			ScrollWidth  int                `json:"scrollWidth"`
			BodyFontSize float64            `json:"bodyFontSize"`
			MaxRight     float64            `json:"maxRight"`
			BoxBleed     []map[string]any   `json:"boxBleed"`
			Sizes        map[string]float64 `json:"sizes"`
			Found        string             `json:"found"`
			FilterHref   string             `json:"filterHref"`
			ListCount    int                `json:"listCount"`
		} `json:"states"`
	}
	if err := json.Unmarshal(runChrome(ts.URL+"/__phone?u="+url.QueryEscape("/?by=mass&pin=annhum&q=corvus+brachyrhynchos&units=metric")), &phone); err != nil {
		t.Fatal(err)
	}
	if len(phone.States) != 3 {
		t.Fatalf("phone probe returned %d states, want 3", len(phone.States))
	}
	for _, st := range phone.States {
		label := "initial"
		if st.Query != nil {
			label = *st.Query
		}
		if st.Width != phoneWidth {
			t.Fatalf("%s: phone width = %d, want %d", label, st.Width, phoneWidth)
		}
		if st.ScrollWidth > st.Width {
			t.Errorf("%s: scrollWidth=%d > clientWidth=%d at 360px", label, st.ScrollWidth, st.Width)
		}
		if st.MaxRight > float64(st.Width)+1 {
			t.Errorf("%s: element right=%.1f > %d at 360px", label, st.MaxRight, st.Width)
		}
		if len(st.BoxBleed) > 0 {
			t.Errorf("%s: text bled outside box: %v", label, st.BoxBleed)
		}
		if st.BodyFontSize < 16 {
			t.Errorf("%s: body fontSize = %.1fpx, want >= 16px on phone", label, st.BodyFontSize)
		}
		for sel, px := range st.Sizes {
			if px < 13 {
				t.Errorf("%s: %s fontSize = %.1fpx, want >= 13px", label, sel, px)
			}
		}
	}
	if !strings.Contains(phone.States[1].Found, "or type more to list here.") || phone.States[1].FilterHref == "" {
		t.Errorf("phone 'a' state = %+v, want over-limit Filter list", phone.States[1])
	}
	if phone.States[2].ListCount != 1 || phone.States[2].FilterHref == "" {
		t.Errorf("phone 'crow' state = %+v, want 1 listed row and Filter list", phone.States[2])
	}
}

// TestFamilySearchBox checks that the Family popover carries a dynamic "Find a family"
// search box matching scientific names and descriptions (decisions.familySearchBox).
func TestFamilySearchBox(t *testing.T) {
	s := newTestServer(t)
	p := nextAt(s, "/")
	fc := controlNamed(t, p, "Family")
	if !fc.FamilySearch {
		t.Fatal("Family control does not enable FamilySearch")
	}
	for _, c := range p.Controls {
		if c.Label != "Family" && c.FamilySearch {
			t.Errorf("control %q unexpectedly enables FamilySearch", c.Label)
		}
	}
	body := mustGet(t, s, "/")
	if !strings.Contains(body, `class="famfilter" placeholder="Find a family"`) {
		t.Error("home page missing Find a family search input")
	}
	if !strings.Contains(body, `class="famstatus"`) {
		t.Error("home page missing family search status element")
	}
}

// TestOrderByTaxonomy checks that by=taxonomy sorts species by AviList sequence,
// sections by Family with family-name anchors, builds one histogram bar per Order,
// and reverses cleanly with rev=1 (decisions.orderByTaxonomy).
func TestOrderByTaxonomy(t *testing.T) {
	s := newTestServer(t)
	p := nextAt(s, "/?by=taxonomy&month=all&show=all")
	if p.OrderLabel != "Taxonomy" {
		t.Fatalf("OrderLabel = %q, want Taxonomy", p.OrderLabel)
	}
	if len(p.Tiers) == 0 {
		t.Fatal("by=taxonomy produced no family sections")
	}
	for _, tier := range p.Tiers {
		if tier.Family == "" || tier.Anchor != "fam-"+tier.Family {
			t.Errorf("tier %+v: want Family and Anchor fam-<Family>", tier)
		}
	}
	// Under Taxonomy, the histogram is replaced by a Jump to family selector grouped by Order.
	if len(p.Histogram) != 0 {
		t.Errorf("by=taxonomy drew %d histogram bars, want 0", len(p.Histogram))
	}
	orders := map[string]bool{}
	for _, sp := range s.ds.Species {
		if sp.Exotic == "" {
			orders[sp.Order] = true
		}
	}
	if len(p.TaxonJump) != len(orders) {
		t.Errorf("TaxonJump has %d order groups, want %d", len(p.TaxonJump), len(orders))
	}
	jumpCount := 0
	for _, g := range p.TaxonJump {
		for _, it := range g.Items {
			jumpCount++
			if !strings.Contains(string(it.URL), "#fam-") {
				t.Errorf("jump item %q links to %q, want #fam- anchor", it.Family, it.URL)
			}
		}
	}
	if jumpCount != len(p.Tiers) {
		t.Errorf("TaxonJump has %d families, want %d", jumpCount, len(p.Tiers))
	}
	// Reversing flips the family order.
	pr := nextAt(s, "/?by=taxonomy&rev=1&month=all&show=all")
	if len(pr.Tiers) != len(p.Tiers) {
		t.Fatalf("rev=1 tier count = %d, want %d", len(pr.Tiers), len(p.Tiers))
	}
	if pr.Tiers[0].Family != p.Tiers[len(p.Tiers)-1].Family {
		t.Errorf("rev=1 first family = %q, want %q", pr.Tiers[0].Family, p.Tiers[len(p.Tiers)-1].Family)
	}
	body := mustGet(t, s, "/?by=taxonomy&month=all")
	if !strings.Contains(body, `class="jumpfilter" placeholder="Find a family"`) {
		t.Error("by=taxonomy page missing Jump to family filter input")
	}
	if !strings.Contains(body, `class="tier famtier"`) {
		t.Error("by=taxonomy page missing family badge tier heading")
	}
	if !strings.Contains(body, `id="fam-`+p.Tiers[0].Family+`"`) {
		t.Errorf("by=taxonomy page missing id=\"fam-%s\"", p.Tiers[0].Family)
	}
	if !strings.Contains(body, `>filter</a>`) {
		t.Error("by=taxonomy page missing family filter link")
	}
	// When filtered to a single family, its header offers "all families" to zoom back out.
	onlyBody := mustGet(t, s, "/?by=taxonomy&month=all&family="+p.Tiers[0].Family)
	if !strings.Contains(onlyBody, `>all families</a>`) {
		t.Error("single-family taxonomy view missing \"all families\" link")
	}
}

// TestNextRandomButton asserts app.randomButtonJumpsToMatchingBird: the green
// Random button sits after Reset in the count row, jumps via 303 (no-store,
// no ETag) to the detail page of a random bird matching the current filter
// settings (carrying units and names), and disables cleanly when 0 birds match.
//
// Verifies: app.randomButtonJumpsToMatchingBird
func TestNextRandomButton(t *testing.T) {
	s := newTestServer(t)
	body := mustGet(t, s, "/")
	resetIdx := strings.Index(body, `>Reset</a>`)
	randIdx := strings.Index(body, `<a class="random" href="/?random=1" rel="nofollow"`)
	if resetIdx < 0 || randIdx < 0 || randIdx < resetIdx {
		t.Fatalf("Random link after Reset missing or misordered: resetIdx=%d randIdx=%d", resetIdx, randIdx)
	}
	if !strings.Contains(body[randIdx:], `>Random</a>`) {
		t.Fatalf("Random link missing label: %q", body[randIdx:min(len(body), randIdx+200)])
	}

	// Filtered home page preserves filters, units, and names in RandomURL.
	fbody := mustGet(t, s, "/?family=Corvidae&units=metric&names=world")
	if !strings.Contains(fbody, `href="/?family=Corvidae&amp;names=world&amp;random=1&amp;units=metric"`) {
		t.Error("filtered Random link did not preserve family, names, and units")
	}

	// Requesting /?random=1 returns 303 See Other with Cache-Control: no-store and no ETag.
	req := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}
	w := req("/?family=Corvidae&units=metric&names=world&random=1")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("GET random Corvidae = %d, want 303", w.Code)
	}
	if loc := w.Header().Get("Location"); loc != "/species/amecro?names=world&units=metric" {
		t.Errorf("Location = %q, want /species/amecro?names=world&units=metric", loc)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	if et := w.Header().Get("ETag"); et != "" {
		t.Errorf("ETag = %q, want empty on random redirect", et)
	}

	// Random respects filter settings (even when show=pinned and a non-matching bird is pinned).
	wPin := req("/?family=Corvidae&show=pinned&pin=annhum&random=1")
	if wPin.Code != http.StatusSeeOther || wPin.Header().Get("Location") != "/species/amecro" {
		t.Errorf("show=pinned random = (%d, %q), want (303, /species/amecro)", wPin.Code, wPin.Header().Get("Location"))
	}

	// Text filter q= narrows the random pool.
	wQ := req("/?q=robin&random=1")
	if wQ.Code != http.StatusSeeOther || wQ.Header().Get("Location") != "/species/amerob" {
		t.Errorf("q=robin random = (%d, %q), want (303, /species/amerob)", wQ.Code, wQ.Header().Get("Location"))
	}

	// Across repeated draws for California (annhum, amerob, blasti), only matching birds
	// are returned and every matching bird is reachable.
	wantCA := map[string]bool{"/species/annhum": true, "/species/amerob": true, "/species/blasti": true}
	seenCA := map[string]bool{}
	for i := 0; i < 120; i++ {
		wc := req("/?region=USA.5_1&random=1")
		if wc.Code != http.StatusSeeOther {
			t.Fatalf("CA random draw %d = %d, want 303", i, wc.Code)
		}
		loc := wc.Header().Get("Location")
		if !wantCA[loc] {
			t.Fatalf("CA random draw %d returned non-matching %q", i, loc)
		}
		seenCA[loc] = true
	}
	if len(seenCA) != len(wantCA) {
		t.Errorf("CA random draws only reached %v, want all of %v", seenCA, wantCA)
	}

	// Zero matching birds (even with a pin): Random renders disabled and direct random=1 redirects back without random.
	zeroPath := "/?family=Trochilidae&region=USA.2_1&pin=annhum"
	zbody := mustGet(t, s, zeroPath)
	if !strings.Contains(zbody, `<span class="random disabled" aria-disabled="true"`) {
		t.Error("zero-match home page did not render disabled Random button")
	}
	if strings.Contains(zbody, `class="random"`) {
		t.Error("zero-match home page unexpectedly rendered clickable Random link")
	}
	wz := req(zeroPath + "&random=1")
	if wz.Code != http.StatusSeeOther {
		t.Fatalf("zero-match random = %d, want 303", wz.Code)
	}
	if loc := wz.Header().Get("Location"); loc != "/?family=Trochilidae&pin=annhum&region=USA.2_1" {
		t.Errorf("zero-match random Location = %q, want /?family=Trochilidae&pin=annhum&region=USA.2_1", loc)
	}

	// Disallowed crawlers are blocked from /?random=1 just like other query URLs.
	cr := httptest.NewRequest(http.MethodGet, "/?random=1", nil)
	cr.Header.Set("User-Agent", "GPTBot/1.0")
	cw := httptest.NewRecorder()
	s.ServeHTTP(cw, cr)
	if cw.Code != http.StatusForbidden {
		t.Errorf("crawler GET /?random=1 = %d, want 403", cw.Code)
	}
}

// TestGenusFilters verifies genus filtering, toggling and replacement semantics,
// Family control dropdown menus and parent control chips, and bird tile chips
// (decisions.genusFilters).
//
// Verifies: app.genusFilters
func TestGenusFilters(t *testing.T) {
	s := newTestServerReal(t)
	fixNextClock(t, time.October)

	// 1. Filtering by genus alone
	p := nextAt(s, "/?genus=Corvus&show=all")
	if len(p.Tiles) == 0 {
		t.Fatal("no birds found for ?genus=Corvus")
	}
	for _, tile := range p.Tiles {
		if tile.Genus != "Corvus" {
			t.Errorf("bird %s has genus %s, want Corvus", tile.S.ID, tile.Genus)
		}
	}

	// 2. Multi-value genus filtering
	pMulti := nextAt(s, "/?genus=Corvus&genus=Cyanocitta&show=all")
	if len(pMulti.Tiles) <= len(p.Tiles) {
		t.Errorf("expected more birds with Corvus and Cyanocitta than Corvus alone (%d <= %d)", len(pMulti.Tiles), len(p.Tiles))
	}
	hasCorvus := false
	hasCyano := false
	for _, tile := range pMulti.Tiles {
		if tile.Genus == "Corvus" {
			hasCorvus = true
		} else if tile.Genus == "Cyanocitta" {
			hasCyano = true
		} else {
			t.Errorf("unexpected genus %s for bird %s", tile.Genus, tile.S.ID)
		}
	}
	if !hasCorvus || !hasCyano {
		t.Errorf("expected both Corvus and Cyanocitta: got corvus=%v cyano=%v", hasCorvus, hasCyano)
	}

	// 3. Composing family and genus
	pFamOnly := nextAt(s, "/?family=Turdidae&show=all")
	pComposed := nextAt(s, "/?family=Turdidae&genus=Corvus&show=all")
	if len(pComposed.Tiles) != len(pFamOnly.Tiles)+len(p.Tiles) {
		t.Errorf("composed Turdidae + Corvus count = %d, want %d (%d + %d)",
			len(pComposed.Tiles), len(pFamOnly.Tiles)+len(p.Tiles), len(pFamOnly.Tiles), len(p.Tiles))
	}

	// 4. Toggle and replacement semantics
	// Selecting a genus deselects its parent family if selected
	qFam := url.Values{"family": {"Corvidae"}}
	toGenus := s.genusToggle(qFam, "Corvidae", "Corvus")
	uGenus, _ := url.Parse(string(toGenus))
	if uGenus.Query().Get("family") != "" {
		t.Errorf("genusToggle retained family: %v", uGenus.Query().Get("family"))
	}
	if uGenus.Query().Get("genus") != "Corvus" {
		t.Errorf("genusToggle did not add genus: %v", uGenus.Query().Get("genus"))
	}

	// Selecting a family deselects any of its selected descendant genuses
	qGenuses := url.Values{"genus": {"Corvus", "Cyanocitta", "Turdus"}}
	toFam := s.familyToggle(qGenuses, "Corvidae")
	uFam, _ := url.Parse(string(toFam))
	if uFam.Query().Get("family") != "Corvidae" {
		t.Errorf("familyToggle did not add family: %v", uFam.Query().Get("family"))
	}
	remainingGenuses := uFam.Query()["genus"]
	if slices.Contains(remainingGenuses, "Corvus") || slices.Contains(remainingGenuses, "Cyanocitta") {
		t.Errorf("familyToggle did not remove descendant genuses: %v", remainingGenuses)
	}
	if !slices.Contains(remainingGenuses, "Turdus") {
		t.Errorf("familyToggle removed unrelated genus Turdus: %v", remainingGenuses)
	}

	// Deselecting an already selected genus removes it
	qTwoGenuses := url.Values{"genus": {"Corvus", "Cyanocitta"}}
	toOneGenus := s.genusToggle(qTwoGenuses, "Corvidae", "Corvus")
	uOneGenus, _ := url.Parse(string(toOneGenus))
	if uOneGenus.Query().Get("genus") != "Cyanocitta" || len(uOneGenus.Query()["genus"]) != 1 {
		t.Errorf("genusToggle did not remove selected genus: %v", uOneGenus.Query()["genus"])
	}

	// Deselecting the last genus returns to All
	qSingleGenus := url.Values{"genus": {"Corvus"}}
	toAll := s.genusToggle(qSingleGenus, "Corvidae", "Corvus")
	uAll, _ := url.Parse(string(toAll))
	if len(uAll.Query()["genus"]) != 0 || len(uAll.Query()["family"]) != 0 {
		t.Errorf("genusToggle did not return to All: %v", uAll.Query())
	}

	// Clear taxon URL clears both family and genus
	qMixed := url.Values{"family": {"Turdidae"}, "genus": {"Corvus"}}
	toCleared := s.clearTaxonURL(qMixed)
	uCleared, _ := url.Parse(string(toCleared))
	if len(uCleared.Query()["family"]) != 0 || len(uCleared.Query()["genus"]) != 0 {
		t.Errorf("clearTaxonURL did not clear taxa: %v", uCleared.Query())
	}

	// 5. Family control UI structure
	fc := controlNamed(t, p, "Family")
	if fc.Value != "Corvus" {
		t.Errorf("fc.Value = %q, want Corvus", fc.Value)
	}
	if fc.AllOn {
		t.Error("fc.AllOn should be false when genus is selected")
	}
	if fc.GeneraURL != "/genera.json" {
		t.Errorf("fc.GeneraURL = %q, want /genera.json", fc.GeneraURL)
	}
	// Selected row groups Corvidae parent chip directly before its selected genus Corvus
	if len(fc.Selected) != 2 || !fc.Selected[0].ParentOnly || fc.Selected[0].Label != "Corvidae" || fc.Selected[0].Sub == nil {
		t.Fatalf("fc.Selected[0] = %+v, want colored Corvidae parent chip", fc.Selected)
	}
	parent := fc.Selected[0].Sub
	if parent.ID != "Corvidae" || len(parent.Choices) == 0 {
		t.Fatalf("parent chip sub = %+v, want Corvidae with genus choices", parent)
	}
	foundSelectedInParent := false
	for _, ch := range parent.Choices {
		if ch.Label == "Corvus" && ch.On && ch.Italic && ch.Desc != "" {
			foundSelectedInParent = true
		}
	}
	if !foundSelectedInParent {
		t.Errorf("parent chip does not show Corvus as selected with italic label and description")
	}
	if fc.Selected[1].Label != "Corvus" || !fc.Selected[1].On || !fc.Selected[1].Italic {
		t.Errorf("fc.Selected[1] = %+v, want italic selected Corvus", fc.Selected[1])
	}

	// Member genera in fc.Groups lazy-load via /genera.json (multi-genus only)
	var corvidaeGroupChoice *nextChoice
	for _, grp := range fc.Groups {
		for i := range grp.Choices {
			if grp.Choices[i].Label == "Corvidae" {
				corvidaeGroupChoice = &grp.Choices[i]
				break
			}
		}
	}
	if corvidaeGroupChoice == nil || corvidaeGroupChoice.Sub == nil {
		t.Fatal("Corvidae choice in fc.Groups missing Sub dropdown")
	}
	if corvidaeGroupChoice.Sub.Lazy != "genera" || len(corvidaeGroupChoice.Sub.Choices) != 0 {
		t.Errorf("Corvidae Sub dropdown = %+v, want Lazy=genera with 0 inline choices", corvidaeGroupChoice.Sub)
	}
	if !corvidaeGroupChoice.HasSub {
		t.Error("Corvidae in fc.Groups should have HasSub=true when Corvus is selected")
	}

	// /genera.json serves multi-genus families with top-species descriptions
	_, genBody := get(t, s, "/genera.json")
	var genMap map[string][][3]string
	if err := json.Unmarshal([]byte(genBody), &genMap); err != nil {
		t.Fatalf("decode /genera.json: %v", err)
	}
	if len(genMap["Corvidae"]) < 2 {
		t.Errorf("/genera.json Corvidae = %v, want >= 2 genera", genMap["Corvidae"])
	}
	// Selected family keeps its common name (not "Remove ...") and heading distinguishes Genus vs Family
	pFam := nextAt(s, "/?family=Corvidae")
	fcFam := controlNamed(t, pFam, "Family")
	if len(fcFam.Selected) != 1 || strings.HasPrefix(fcFam.Selected[0].Title, "Remove ") || fcFam.Selected[0].Title == "" {
		t.Errorf("selected family chip title = %q, want family common name", fcFam.Selected[0].Title)
	}
	if !strings.Contains(p.Title, "Genus: Corvus") {
		t.Errorf("genus-only title = %q, want Genus: Corvus", p.Title)
	}
	if !strings.Contains(pFam.Title, "Family: Corvidae") {
		t.Errorf("family-only title = %q, want Family: Corvidae", pFam.Title)
	}

	// 6. Bird tile links in HTML (no .on outline on tiles)
	body := mustGet(t, s, "/?genus=Corvus")
	crow := tileOf(t, body, "amecro")
	if !strings.Contains(crow, `class="badge"`) {
		t.Error("crow tile missing family badge")
	}
	if !strings.Contains(crow, `class="chip genus"`) {
		t.Error("crow tile missing genus chip (class=\"chip genus\")")
	}
	if strings.Contains(crow, `class="chip genus on"`) {
		t.Error("crow tile should not carry .on outline when filtered")
	}
	if !strings.Contains(crow, `rel="nofollow"`) {
		t.Error("crow tile chips missing rel=\"nofollow\"")
	}

	// Species detail page tile
	detailBody := mustGet(t, s, "/species/amecro")
	if !strings.Contains(detailBody, `class="badge"`) || !strings.Contains(detailBody, `class="chip genus"`) {
		t.Error("species detail page tile missing badge or genus chip")
	}
}

// controlNamed is the count line's setting with that label.
func controlNamed(t *testing.T, p nextData, label string) nextControl {
	t.Helper()
	for _, c := range p.Controls {
		if c.Label == label {
			return c
		}
	}
	t.Fatalf("the count line has no %s setting", label)
	return nextControl{}
}
