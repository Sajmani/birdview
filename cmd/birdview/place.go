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
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"unicode"

	"birdview/internal/region"
)

// Place search and the unified Place setting (product.nextView,
// decisions.placeControlUnifiesRegionsAndCounties). The server serves each
// place's normalized search fields in /places.json, and next-place.js applies
// the exact same matching, ranking, and state/county replacement rules as
// placeMatches and placeToggle here. TestPlaceSearchInTheBrowser holds the
// script to the server.

// nextPlaceLimit is the most matches the Place box lists at once. Broad queries
// such as "washington" (33 matches, including the state) always show the top
// nextPlaceLimit rather than hiding everything above a cutoff. A variable so
// tests can inspect or adjust it.
var nextPlaceLimit = 12

// foldLatin writes the normalized ASCII replacement of an extended Latin rune
// (matching next-place.js normalize()), skipping combining diacritic marks.
func foldLatin(b *strings.Builder, r rune) (written, keep bool) {
	if unicode.Is(unicode.Mn, r) {
		return true, false
	}
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą':
		r = 'a'
	case 'ç', 'ć', 'č', 'ĉ', 'ċ':
		r = 'c'
	case 'ď', 'đ', 'ð':
		r = 'd'
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě':
		r = 'e'
	case 'ĝ', 'ğ', 'ġ', 'ģ':
		r = 'g'
	case 'ĥ', 'ħ':
		r = 'h'
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ı':
		r = 'i'
	case 'ĵ':
		r = 'j'
	case 'ķ':
		r = 'k'
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		r = 'l'
	case 'ñ', 'ń', 'ņ', 'ň':
		r = 'n'
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ø', 'ō', 'ŏ', 'ő':
		r = 'o'
	case 'ŕ', 'ŗ', 'ř':
		r = 'r'
	case 'ś', 'ŝ', 'ş', 'š':
		r = 's'
	case 'ţ', 'ť', 'ŧ':
		r = 't'
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ų':
		r = 'u'
	case 'ŵ':
		r = 'w'
	case 'ý', 'ÿ', 'ŷ':
		r = 'y'
	case 'ź', 'ż', 'ž':
		r = 'z'
	case 'ß':
		b.WriteString("ss")
		return true, true
	case 'æ':
		b.WriteString("ae")
		return true, true
	case 'œ':
		b.WriteString("oe")
		return true, true
	case 'þ':
		b.WriteString("th")
		return true, true
	}
	if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
		b.WriteRune(r)
		return true, true
	}
	return false, false
}

// normalizePlace folds diacritics and extended Latin characters, lowercases s,
// and turns every run of non-alphanumeric characters into one space. next-place.js
// does the same.
func normalizePlace(s string) string {
	var b strings.Builder
	space := true
	for _, r := range strings.ToLower(s) {
		ok, wrote := foldLatin(&b, r)
		if ok {
			if wrote {
				space = false
			}
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// placeEntry is one searchable place: a country, state, province, territory,
// outlying island, sea, or subdivision (county / census division / admin-1).
type placeEntry struct {
	Slug      string
	Label     string
	Parent    string // parent state/country/sea slug for subdivisions; empty otherwise
	Depth     int    // 0 = top-level (country/state/sea), 1 = admin-1/sea-sub/NA-county, 2 = world admin-2 county
	County    bool
	CodeNorm  string
	NameNorm  string
	LabelNorm string
	FullNorm  string
}

func joinPlaceNames(primary string, variants []string) string {
	out := []string{primary}
	seen := map[string]bool{primary: true}
	for _, v := range variants {
		nv := normalizePlace(v)
		if nv != "" && !seen[nv] {
			seen[nv] = true
			out = append(out, nv)
		}
	}
	return strings.Join(out, "|")
}

// placeEntries lists every filterable place in deterministic order: top-level
// regions in zone order, followed by counties or admin-1 subdivisions.
func (s *server) placeEntries() []placeEntry {
	cat := s.regions
	var out []placeEntry
	for _, z := range cat.Zones() {
		for _, rg := range cat.InZone(z) {
			nameNorm := normalizePlace(rg.Name)
			codeNorm := normalizePlace(rg.Code)
			parts := []string{nameNorm}
			if codeNorm != "" {
				parts = append(parts, codeNorm)
			}
			for _, v := range rg.Variants {
				if nv := normalizePlace(v); nv != "" {
					parts = append(parts, nv)
				}
			}
			out = append(out, placeEntry{
				Slug:      rg.Slug(),
				Label:     rg.Name,
				CodeNorm:  codeNorm,
				NameNorm:  joinPlaceNames(nameNorm, rg.Variants),
				LabelNorm: nameNorm,
				FullNorm:  strings.Join(parts, " "),
			})
		}
	}
	if cat.IsWorld() || s.counties != nil {
		for _, z := range cat.Zones() {
			for _, st := range cat.InZone(z) {
				stName := normalizePlace(st.Name)
				stCode := normalizePlace(st.Code)
				for _, ct := range cat.ChildrenOf(st.ID) {
					nameNorm := normalizePlace(ct.Name)
					codeNorm := normalizePlace(ct.Code)
					label := cat.Label(ct)
					labelNorm := normalizePlace(label)
					parts := []string{nameNorm}
					if stName != "" {
						parts = append(parts, stName)
					}
					if stCode != "" {
						parts = append(parts, stCode)
					}
					if codeNorm != "" {
						parts = append(parts, codeNorm)
					}
					for _, v := range ct.Variants {
						if nv := normalizePlace(v); nv != "" {
							parts = append(parts, nv)
						}
					}
					out = append(out, placeEntry{
						Slug:      ct.Slug(),
						Label:     label,
						Parent:    st.Slug(),
						Depth:     1,
						County:    true,
						CodeNorm:  codeNorm,
						NameNorm:  joinPlaceNames(nameNorm, ct.Variants),
						LabelNorm: labelNorm,
						FullNorm:  strings.Join(parts, " "),
					})
					// Level-2 counties/census divisions under admin-1 (decisions.worldwideAdmin2OnDemand).
					for _, a2 := range cat.ChildrenOf(ct.ID) {
						a2Name := normalizePlace(a2.Name)
						a2Label := cat.Label(a2)
						a2LabelNorm := normalizePlace(a2Label)
						a2Parts := []string{a2Name}
						if nameNorm != "" {
							a2Parts = append(a2Parts, nameNorm)
						}
						if codeNorm != "" {
							a2Parts = append(a2Parts, codeNorm)
						}
						if stName != "" {
							a2Parts = append(a2Parts, stName)
						}
						out = append(out, placeEntry{
							Slug:      a2.Slug(),
							Label:     a2Label,
							Parent:    ct.Slug(),
							Depth:     2,
							County:    true,
							NameNorm:  joinPlaceNames(a2Name, a2.Variants),
							LabelNorm: a2LabelNorm,
							FullNorm:  strings.Join(a2Parts, " "),
						})
					}
				}
			}
		}
	}
	return out
}

func matchPlaceName(names, q string, exact bool) bool {
	if exact {
		if names == q {
			return true
		}
	} else if strings.HasPrefix(names, q) {
		return true
	}
	if !strings.Contains(names, "|") {
		return false
	}
	for _, part := range strings.Split(names, "|") {
		if exact && part == q {
			return true
		}
		if !exact && strings.HasPrefix(part, q) {
			return true
		}
	}
	return false
}

// placeRank scores how well e matches the normalized query q and its
// whitespace-split tokens, returning (rank, true) if e matches. Lower rank is
// better: 0 exact, 1 prefix, 2 all-token word-prefix, 3 substring.
func placeRank(e placeEntry, q string, toks []string) (int, bool) {
	if matchPlaceName(e.NameNorm, q, true) || (e.CodeNorm != "" && e.CodeNorm == q) || e.LabelNorm == q {
		return 0, true
	}
	if matchPlaceName(e.NameNorm, q, false) || strings.HasPrefix(e.LabelNorm, q) {
		return 1, true
	}
	padded := " " + e.FullNorm
	allWords := true
	for _, t := range toks {
		if !strings.Contains(padded, " "+t) {
			allWords = false
			break
		}
	}
	if allWords {
		return 2, true
	}
	if strings.Contains(e.FullNorm, q) {
		return 3, true
	}
	return 0, false
}

// placeMatches returns every entry matching query, ranked with states,
// provinces, islands, and seas ahead of counties, then by match tier (exact,
// prefix, word-prefix, substring), then alphabetically by label.
func placeMatches(entries []placeEntry, query string) []placeEntry {
	q := normalizePlace(query)
	if q == "" {
		return nil
	}
	toks := strings.Fields(q)
	type scored struct {
		entry placeEntry
		rank  int
	}
	var hits []scored
	for _, e := range entries {
		if r, ok := placeRank(e, q, toks); ok {
			hits = append(hits, scored{e, r})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].entry.Depth != hits[j].entry.Depth {
			return hits[i].entry.Depth < hits[j].entry.Depth
		}
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		return hits[i].entry.Label < hits[j].entry.Label
	})
	out := make([]placeEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out
}

func subParent(cat *region.Catalog, id string) (string, bool) {
	if cat != nil {
		if rg, ok := cat.Get(id); ok && rg.Parent != "" {
			return rg.Parent, true
		}
	}
	if p, ok := region.CountyParent(id); ok {
		return p, true
	}
	return region.Admin1Parent(id)
}

// placeToggle returns the home page address with target toggled in region=,
// applying parent/child replacement (decisions.placeControlUnifiesRegionsAndCounties,
// decisions.worldwideRegionsAndBoundaries): choosing a county, admin-1, or sea part while
// its parent is selected replaces the parent; choosing a parent while any of
// its subdivisions are selected replaces them; choosing a selected place removes
// it, and removing the last returns to All. Any pending place= search query is dropped.
func placeToggle(cat *region.Catalog, q url.Values, target string) template.URL {
	nq := cloneValues(q)
	nq.Del("place")
	nq.Del("page")
	tParent, tIsSub := subParent(cat, target)
	cur := nextValues(nq, "region")
	var next []string
	found := false
	for _, v := range cur {
		if v == target {
			found = true
			continue
		}
		next = append(next, v)
	}
	if !found {
		filtered := next[:0]
		for _, v := range next {
			if cat != nil {
				if cat.IsDescendant(target, v) || cat.IsDescendant(v, target) {
					continue
				}
			} else {
				if tIsSub && v == tParent {
					continue
				}
				if vParent, vIsSub := subParent(cat, v); vIsSub && vParent == target {
					continue
				}
			}
			filtered = append(filtered, v)
		}
		next = append(filtered, target)
	}
	nq.Del("region")
	for _, v := range next {
		nq.Add("region", v)
	}
	return nextURL(nq)
}

// nextPlaces serves the places the home page's Place box searches as the
// reader types (product.nextView, decisions.placeControlUnifiesRegionsAndCounties):
// [slug, label, parentSlug, codeNorm, nameNorm, labelNorm, fullNorm].
func (s *server) nextPlaces(w http.ResponseWriter, r *http.Request) {
	entries := s.placeEntries()
	out := make([][7]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, [7]string{e.Slug, e.Label, e.Parent, e.CodeNorm, e.NameNorm, e.LabelNorm, e.FullNorm})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}

// placeSearch holds the Place popover's search box state and server-rendered
// matches (for no-JavaScript Enter submission).
type placeSearch struct {
	Query        string
	Placeholder  string
	NarrowHint   string
	Found        int
	Limit        int
	Matches      []nextChoice
	Fields       []hiddenField
	CloseURL     template.URL
	PlacesURL    string
	BaseQuery    string
	SelectedData string
}

// placeControl builds the unified Place setting (product.nextView,
// decisions.placeControlUnifiesRegionsAndCounties).
func (s *server) placeControl(q url.Values, opt options) nextControl {
	cat := s.regions
	browseLabel := "Browse states, provinces, and seas"
	placeholder := "Find a state, province, or sea"
	narrowHint := "add a state or province to narrow"
	if cat.IsWorld() {
		browseLabel = ""
		placeholder = "Find a country, state, county, or sea"
		narrowHint = "add a country or state to narrow"
	} else if s.counties != nil {
		placeholder = "Find a state, province, county, or sea"
	}
	rc := nextControl{
		Label:       "Place",
		Value:       "all",
		AllURL:      nextSet(q, "region", "", "place"),
		AllOn:       !opt.HasRegions,
		BrowseLabel: browseLabel,
	}
	if cat.IsWorld() {
		if opt.HasRegions {
			rc.AllLabel = fmt.Sprintf("World (%d)", len(opt.Regions))
		} else {
			rc.AllLabel = "World"
		}
		rc.WorldBrowse = true
	}
	if opt.HasRegions {
		rc.Value = nextList(s.regionNames(opt.Regions))
	}
	// Currently selected places in address order, each a removable chip (with a
	// subregion drill-down when it has children), and ancestor parent-control
	// chips for multi-selecting siblings (decisions.placeChipSubregionDrilldown).
	var selData []string
	var selRegions []region.Region
	seenSel := map[string]bool{}
	for _, v := range nextValues(q, "region") {
		rg, ok := cat.BySlug(v)
		if !ok || seenSel[rg.ID] {
			continue
		}
		seenSel[rg.ID] = true
		selRegions = append(selRegions, rg)
		slug := rg.Slug()
		parent := ""
		if rg.Kind == region.County || rg.Kind == region.Admin1 || rg.Kind == region.SeaSub {
			if st, ok := cat.Get(rg.Parent); ok {
				parent = st.Slug()
			}
		}
		selData = append(selData, slug+"|"+parent)
		lbl := cat.Label(rg)
		ch := nextChoice{
			Label: lbl,
			Title: "Remove " + lbl,
			On:    true,
			URL:   placeToggle(cat, q, slug),
		}
		if kids := cat.ChildrenOf(rg.ID); len(kids) > 0 {
			sub := &nextSubMenu{
				ID:    slug,
				Title: "Narrow " + rg.Name + " to subregions",
			}
			for _, kid := range kids {
				sub.Choices = append(sub.Choices, nextChoice{
					Label: kid.Name,
					Title: kid.Code,
					URL:   placeToggle(cat, q, kid.Slug()),
				})
			}
			ch.Sub = sub
		}
		rc.Selected = append(rc.Selected, ch)
	}
	// Parent control chips: each distinct ancestor of a selected place that is
	// not itself selected, ordered top-down (root -> immediate parent).
	descCount := map[string]int{}
	var ancOrder []string
	for _, rg := range selRegions {
		ancs := cat.Ancestors(rg.ID)
		for i := len(ancs) - 1; i >= 0; i-- {
			aid := ancs[i]
			if seenSel[aid] {
				continue
			}
			if descCount[aid] == 0 {
				ancOrder = append(ancOrder, aid)
			}
			descCount[aid]++
		}
	}
	for _, aid := range ancOrder {
		arg, ok := cat.Get(aid)
		if !ok {
			continue
		}
		kids := cat.ChildrenOf(aid)
		if len(kids) == 0 {
			continue
		}
		menu := nextSubMenu{
			ID:      arg.Slug(),
			Label:   fmt.Sprintf("%s (%d)", arg.Name, descCount[aid]),
			Title:   "Choose subregions of " + arg.Name,
			AllURL:  placeToggle(cat, q, arg.Slug()),
			AllName: "All of " + arg.Name,
		}
		for _, kid := range kids {
			on := seenSel[kid.ID] || descCount[kid.ID] > 0
			menu.Choices = append(menu.Choices, nextChoice{
				Label: kid.Name,
				Title: kid.Code,
				On:    on,
				URL:   placeToggle(cat, q, kid.Slug()),
			})
		}
		rc.Parents = append(rc.Parents, menu)
	}

	// Collapsed browse list: top-level regions by zone. Highlight a top-level
	// region when it or any of its descendants is selected.
	var activeMap []string
	for _, z := range cat.Zones() {
		grp := nextChoiceGroup{Name: z}
		for _, rg := range cat.InZone(z) {
			direct := opt.HasRegions && opt.Regions[rg.ID]
			sub := opt.HasRegions && !direct && descCount[rg.ID] > 0
			if direct {
				activeMap = append(activeMap, rg.Slug()+"=on")
			} else if sub {
				activeMap = append(activeMap, rg.Slug()+"=sub")
			}
			grp.Choices = append(grp.Choices, nextChoice{
				Label: rg.Name,
				Title: rg.Code,
				On:    direct || sub,
				URL:   placeToggle(cat, q, rg.Slug()),
			})
		}
		rc.Groups = append(rc.Groups, grp)
	}
	rc.PlaceMapURL = s.placeMapURL
	rc.PlaceActive = strings.Join(activeMap, "|")

	baseQ := cloneValues(q)
	baseQ.Del("region")
	baseQ.Del("place")
	baseQ.Del("page")
	baseQ.Del("bird")

	closeQ := cloneValues(q)
	closeQ.Del("place")

	ps := &placeSearch{
		Query:        strings.TrimSpace(q.Get("place")),
		Placeholder:  placeholder,
		NarrowHint:   narrowHint,
		Limit:        nextPlaceLimit,
		CloseURL:     nextURL(closeQ),
		PlacesURL:    "/places.json",
		BaseQuery:    baseQ.Encode(),
		SelectedData: strings.Join(selData, " "),
	}
	for _, k := range sortedKeys(q) {
		if k == "place" || k == "bird" {
			continue
		}
		for _, v := range q[k] {
			ps.Fields = append(ps.Fields, hiddenField{k, v})
		}
	}
	if ps.Query != "" {
		rc.Open = true
		hits := placeMatches(s.placeEntries(), ps.Query)
		ps.Found = len(hits)
		shown := hits
		if len(shown) > nextPlaceLimit {
			shown = shown[:nextPlaceLimit]
		}
		for _, e := range shown {
			on := false
			if rg, ok := cat.BySlug(e.Slug); ok && opt.HasRegions && opt.Regions[rg.ID] {
				on = true
			}
			ps.Matches = append(ps.Matches, nextChoice{
				Label: e.Label,
				On:    on,
				URL:   placeToggle(cat, q, e.Slug),
			})
		}
	}
	rc.Place = ps
	return rc
}
