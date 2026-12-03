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

// Package region names the places a bird can be filtered to.
//
// Two kinds sit side by side. **Land** regions are GADM level-1 units — US
// states, Canadian provinces, and the outlying islands — identified by GADM's
// own id and labeled with the standard postal abbreviation. **Marine** regions
// are BirdView's own, and exist because six species belong to no land region
// at all: Bermuda Petrel has 384 records offshore and zero inside any
// land polygon (product.regionAndMonthFilter).
//
// Zones group the regions by the map, so that a reader looking for Alaska finds it under Alaska.
// They are a partition: every region sits in exactly one zone. They help a reader find a region and
// claim nothing about birds. A second grouping, derived from the species lists, was offered with the
// classic view and went with it (decisions.classicViewRemoved).
//
// Verifies: product.regionAndMonthFilter.
package region

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Kind separates a real administrative region from one BirdView drew.
type Kind string

const (
	// Land is a GADM level-1 unit (NA) or country/territory (world).
	Land Kind = "land"
	// Marine is a Marine Regions IHO Sea Area (MRGID:*), replacing BirdView's
	// earlier hardcoded sea boxes (decisions.worldwideSeasAndMarineRegions).
	Marine Kind = "marine"
	// County is a GADM level-2 unit inside a land region, registered from the dataset rather than
	// declared here (decisions.countyListingRule). It sits in no zone, and "every region" does not
	// include it, since its state already counts its records.
	County Kind = "county"
	// Admin1 is a GADM level-1 unit inside a country under -world (decisions.worldwideRegionsAndBoundaries).
	Admin1 Kind = "admin1"
	// SeaSub is a Marine Regions EEZ-by-IHO intersection or High Seas part inside
	// a Marine IHO Sea Area (decisions.worldwideSeasAndMarineRegions).
	SeaSub Kind = "seasub"
)

// Region is one filterable place.
type Region struct {
	// ID is GADM's own id for a land region ("USA.5_1"), or a SEA.* id for a
	// marine one. It keys the presence table and is the gadmGid sent to
	// GBIF. For a land region it is also what appears in a URL; a sea box's
	// SEA.* id is BirdView's own and never does (decisions.regionCodesFromData).
	ID string
	// Code is the standard postal abbreviation, or **empty** where no
	// standard exists. It labels the region's choice and is what URLs carried
	// before decisions.regionCodesFromData, which now redirect. It is deliberately left empty for the islands and the
	// oceans: the obvious abbreviations are taken -- Midway cannot be MI,
	// Navassa cannot be NV, Palmyra cannot be PA, Wake cannot be WA -- and a
	// code invented to dodge a collision would sit beside 64 official ones
	// with nothing marking it as this project's guess (decisions.regionUrlIsPostalCode).
	Code string
	// Name is the full name, shown beside the code, or alone where there is
	// no code.
	Name string
	// Gloss clarifies a name that needs it -- which stretch of ocean a box
	// covers, in practice. It is shown in the chip's tooltip and never
	// enters a URL.
	Gloss string
	Kind  Kind
	// Parent is a county's state or an admin-1 subdivision's country, by id; empty otherwise.
	Parent string
	// Variants holds optional alternative names from GADM (such as "Alba" for
	// Scotland) matched by Place search under -world.
	Variants []string
	// zone is the region's zone (Zones). Unexported so that every region is built by this package
	// and the partition invariant has somewhere to hold.
	zone string
}

// Zone returns this region's zone; a county has none.
func (r Region) Zone() string { return r.zone }

// Slug is how this region appears in a URL: the code its records are filed under
// (decisions.regionCodesFromData): a GADM code for land/counties/admin-1 ("USA.5_1")
// or a prefixed Marine Regions gazetteer id for seas ("MRGID:4288", "MRGID:25281").
func (r Region) Slug() string {
	return r.ID
}

// retiredSlug is the URL value a land region had before decisions.regionCodesFromData: its postal
// abbreviation, or its name in PascalCase where it has none (decisions.regionUrlIsPostalCode). Kept
// so those URLs redirect rather than break (tech.stableUrls).
func (r Region) retiredSlug() string {
	if r.Code != "" {
		return r.Code
	}
	return pascal(r.Name)
}

// pascal writes a name in PascalCase: "Gulf of Mexico" is "GulfOfMexico".
func pascal(name string) string {
	var b strings.Builder
	for _, word := range strings.Fields(name) {
		for i, ch := range word {
			if i == 0 {
				b.WriteString(strings.ToUpper(string(ch)))
				continue
			}
			b.WriteRune(ch)
		}
	}
	return b.String()
}

// Zones in the order the Region setting offers them: roughly west to east and then outward, which is
// how a reader scans for their own state. **Pelagic is last**: it is the only zone that is not a
// place anyone lives, and a reader looking for their state should not scroll past the open ocean.
var Zones = []string{
	"Alaska & the North",
	"Pacific",
	"Mountain West",
	"Southwest",
	"Great Plains",
	"Midwest",
	"Northeast",
	"Southeast",
	"Outlying Islands",
	"Pelagic",
}

// naMarineSeas lists the 19 Marine Regions IHO Sea Areas bordering US and
// Canadian waters, replacing the five earlier hardcoded sea boxes
// (decisions.worldwideSeasAndMarineRegions).
var naMarineSeas = []struct {
	ID   string
	Name string
}{
	{"MRGID:1906", "Arctic Ocean"},
	{"MRGID:4253", "Baffin Bay"},
	{"MRGID:4289", "Bay of Fundy"},
	{"MRGID:4256", "Beaufort Sea"},
	{"MRGID:4310", "Bering Sea"},
	{"MRGID:4287", "Caribbean Sea"},
	{"MRGID:4257", "Chukchi Sea"},
	{"MRGID:4250", "Davis Strait"},
	{"MRGID:4312", "Gulf of Alaska"},
	{"MRGID:4288", "Gulf of Mexico"},
	{"MRGID:4290", "Gulf of St. Lawrence"},
	{"MRGID:4252", "Hudson Bay"},
	{"MRGID:4251", "Hudson Strait"},
	{"MRGID:4291", "Labrador Sea"},
	{"MRGID:4254", "Lincoln Sea"},
	{"MRGID:1912", "North Atlantic Ocean"},
	{"MRGID:1908", "North Pacific Ocean"},
	{"MRGID:4313", "The Coastal Waters of Southeast Alaska and British Columbia"},
	{"MRGID:5698", "The Northwestern Passages"},
}

// retiredSeaSlugs maps the five legacy PascalCase NA sea box URL slugs to their
// successor Marine Regions IHO Sea Area IDs for permanent redirects
// (decisions.regionCodesFromData, decisions.worldwideSeasAndMarineRegions).
var retiredSeaSlugs = map[string]string{
	"ArcticOcean":    "MRGID:1906",
	"CentralPacific": "MRGID:1908",
	"GulfOfMexico":   "MRGID:4288",
	"NorthAtlantic":  "MRGID:1912",
	"NorthPacific":   "MRGID:1908",
}

// MarineIDs lists the North American Marine Regions IHO Sea Area IDs.
func MarineIDs() []string {
	out := make([]string, 0, len(naMarineSeas))
	for _, s := range naMarineSeas {
		out = append(out, s.ID)
	}
	return out
}

// naCatalog backs the package-level North American catalog helpers used by CLI
// generators and existing North American tests.
var naCatalog = NorthAmerica()

// NorthAmerica returns a fresh North American region catalog containing the 69
// land regions (US states, DC, Canadian provinces/territories, 5 Pacific
// atolls/islands) and the 5 marine boxes.
func NorthAmerica() *Catalog {
	c := &Catalog{
		all:     map[string]Region{},
		bySlug:  map[string]Region{},
		retired: map[string]Region{},
		zones:   append([]string(nil), Zones...),
	}
	add := func(id, code, name, gloss string, kind Kind, zone string) {
		c.all[id] = Region{ID: id, Code: code, Name: name, Gloss: gloss, Kind: kind, zone: zone}
	}

	land := []struct{ id, code, name, zone string }{
		// Alaska & the North
		{"USA.2_1", "AK", "Alaska", "Alaska & the North"},
		{"CAN.13_1", "YT", "Yukon", "Alaska & the North"},
		{"CAN.6_1", "NT", "Northwest Territories", "Alaska & the North"},
		{"CAN.8_1", "NU", "Nunavut", "Alaska & the North"},
		// Pacific
		{"CAN.2_1", "BC", "British Columbia", "Pacific"},
		{"USA.48_1", "WA", "Washington", "Pacific"},
		{"USA.38_1", "OR", "Oregon", "Pacific"},
		{"USA.5_1", "CA", "California", "Pacific"},
		{"USA.12_1", "HI", "Hawaii", "Pacific"},
		// Mountain West
		{"CAN.1_1", "AB", "Alberta", "Mountain West"},
		{"USA.13_1", "ID", "Idaho", "Mountain West"},
		{"USA.27_1", "MT", "Montana", "Mountain West"},
		{"USA.51_1", "WY", "Wyoming", "Mountain West"},
		{"USA.29_1", "NV", "Nevada", "Mountain West"},
		{"USA.45_1", "UT", "Utah", "Mountain West"},
		{"USA.6_1", "CO", "Colorado", "Mountain West"},
		// Southwest
		{"USA.3_1", "AZ", "Arizona", "Southwest"},
		{"USA.32_1", "NM", "New Mexico", "Southwest"},
		{"USA.44_1", "TX", "Texas", "Southwest"},
		{"USA.37_1", "OK", "Oklahoma", "Southwest"},
		// Great Plains
		{"CAN.12_1", "SK", "Saskatchewan", "Great Plains"},
		{"CAN.3_1", "MB", "Manitoba", "Great Plains"},
		{"USA.35_1", "ND", "North Dakota", "Great Plains"},
		{"USA.42_1", "SD", "South Dakota", "Great Plains"},
		{"USA.28_1", "NE", "Nebraska", "Great Plains"},
		{"USA.17_1", "KS", "Kansas", "Great Plains"},
		// Midwest
		{"CAN.9_1", "ON", "Ontario", "Midwest"},
		{"USA.24_1", "MN", "Minnesota", "Midwest"},
		{"USA.50_1", "WI", "Wisconsin", "Midwest"},
		{"USA.23_1", "MI", "Michigan", "Midwest"},
		{"USA.16_1", "IA", "Iowa", "Midwest"},
		{"USA.26_1", "MO", "Missouri", "Midwest"},
		{"USA.14_1", "IL", "Illinois", "Midwest"},
		{"USA.15_1", "IN", "Indiana", "Midwest"},
		{"USA.36_1", "OH", "Ohio", "Midwest"},
		// Northeast
		{"CAN.11_1", "QC", "Québec", "Northeast"},
		{"CAN.4_1", "NB", "New Brunswick", "Northeast"},
		{"CAN.7_1", "NS", "Nova Scotia", "Northeast"},
		{"CAN.10_1", "PE", "Prince Edward Island", "Northeast"},
		{"CAN.5_1", "NL", "Newfoundland and Labrador", "Northeast"},
		{"USA.20_1", "ME", "Maine", "Northeast"},
		{"USA.30_1", "NH", "New Hampshire", "Northeast"},
		{"USA.46_1", "VT", "Vermont", "Northeast"},
		{"USA.33_1", "NY", "New York", "Northeast"},
		{"USA.22_1", "MA", "Massachusetts", "Northeast"},
		{"USA.40_1", "RI", "Rhode Island", "Northeast"},
		{"USA.7_1", "CT", "Connecticut", "Northeast"},
		{"USA.31_1", "NJ", "New Jersey", "Northeast"},
		{"USA.39_1", "PA", "Pennsylvania", "Northeast"},
		// Southeast
		{"USA.18_1", "KY", "Kentucky", "Southeast"},
		{"USA.43_1", "TN", "Tennessee", "Southeast"},
		{"USA.49_1", "WV", "West Virginia", "Southeast"},
		{"USA.47_1", "VA", "Virginia", "Southeast"},
		{"USA.21_1", "MD", "Maryland", "Southeast"},
		{"USA.8_1", "DE", "Delaware", "Southeast"},
		{"USA.9_1", "DC", "District of Columbia", "Southeast"},
		{"USA.34_1", "NC", "North Carolina", "Southeast"},
		{"USA.41_1", "SC", "South Carolina", "Southeast"},
		{"USA.11_1", "GA", "Georgia", "Southeast"},
		{"USA.10_1", "FL", "Florida", "Southeast"},
		{"USA.1_1", "AL", "Alabama", "Southeast"},
		{"USA.25_1", "MS", "Mississippi", "Southeast"},
		{"USA.4_1", "AR", "Arkansas", "Southeast"},
		{"USA.19_1", "LA", "Louisiana", "Southeast"},
		// Outlying Islands: no postal code exists, so the code is left empty and the name is used.
		{"UMI.4_1", "", "Johnston Atoll", "Outlying Islands"},
		{"UMI.6_1", "", "Midway Atoll", "Outlying Islands"},
		{"UMI.7_1", "", "Navassa Island", "Outlying Islands"},
		{"UMI.8_1", "", "Palmyra Atoll", "Outlying Islands"},
		{"UMI.9_1", "", "Wake Island", "Outlying Islands"},
	}
	for _, r := range land {
		add(r.id, r.code, r.name, "", Land, r.zone)
	}

	for _, r := range naMarineSeas {
		// The open ocean is its own zone.
		add(r.ID, "", r.Name, "", Marine, "Pelagic")
	}

	// Index by slug once, from the same method the links use. Panics on a
	// collision rather than letting one region quietly shadow another and
	// become unreachable from every chip.
	for _, r := range c.all {
		if other, dup := c.bySlug[r.Slug()]; dup {
			panic(fmt.Sprintf("region: %s and %s share the slug %q",
				other.ID, r.ID, r.Slug()))
		}
		c.bySlug[r.Slug()] = r
	}
	// And by the values BirdView wrote before, which redirect. A retired
	// value that is also current would make the redirect ambiguous.
	for _, r := range c.all {
		if r.Kind != Land {
			continue
		}
		old := r.retiredSlug()
		if cur, dup := c.bySlug[old]; dup {
			panic(fmt.Sprintf("region: the retired value %q of %s is %s's current one", old, r.ID, cur.ID))
		}
		c.retired[old] = r
	}
	for old, targetID := range retiredSeaSlugs {
		target, ok := c.all[targetID]
		if !ok {
			panic(fmt.Sprintf("region: retired sea slug %q points to missing %s", old, targetID))
		}
		if cur, dup := c.bySlug[old]; dup {
			panic(fmt.Sprintf("region: retired sea slug %q collides with current %s", old, cur.ID))
		}
		c.retired[old] = target
	}
	return c
}

// Get returns a North American region by id.
func Get(id string) (Region, bool) { return naCatalog.Get(id) }

// CountyParent reads a county's state from its GADM code, which extends the state's by one level:
// USA.33.24_1 is in USA.33_1. It reports false for any code that is not a county's, so it works
// whether or not the county is registered.
func CountyParent(id string) (string, bool) {
	if strings.Count(id, ".") != 2 {
		return "", false
	}
	i := strings.LastIndex(id, ".")
	j := strings.LastIndex(id, "_")
	if j < i {
		return "", false
	}
	return id[:i] + id[j:], true
}

// LandIDs lists every North American land region id, sorted, for a generator to iterate.
func LandIDs() []string { return naCatalog.LandIDs() }

// Presence is the per-species region table built by cmd/birdview-regions:
// scientific name to the regions that species was reported in, with how many
// records put it there.
type Presence map[string][]Reported

// Reported is one region a species was reported in, and its record count
// there. The count is what lets a page say what share of the birds recorded
// in the regions on screen are this one (product.shareOfRecords).
type Reported struct {
	ID      string
	Records int64
	// Months splits Records twelve ways, January first. Carried beside the
	// annual figure rather than replacing it: every record has a month, so
	// the twelve sum to Records exactly, and a reader that does not care
	// about months should not have to add them up (product.regionAndMonthFilter, decisions.monthPresence).
	Months [12]int64
	// Withheld marks the months eBird keeps this species out of its public
	// output here, under its Sensitive Species list, confirmed against the
	// records (decisions.ebirdSilenceNotAbsence). In those months the count is missing by policy, so
	// it says nothing about whether the bird was there.
	Withheld [12]bool
	// Below marks a region where the species has records but stays under
	// the presence bar. Its records count in the species' figure; it is not
	// one of the species' regions (product.regionAndMonthFilter, decisions.belowBarCounted). Written as a ~ after the
	// region id.
	Below bool
}

// BelowMark follows a region id in the table when the species is under the
// presence bar there (decisions.belowBarCounted).
const BelowMark = "~"

// Totals is every bird record a region holds, over every species including
// the ones BirdView does not draw. It is the denominator of that share: a
// species' records divided by all the birds seen in the same place by the
// same observers, which is what cancels out how hard anyone was looking.
type Totals map[string]int64

// MonthlyTotals is Totals split twelve ways, January first, and is the
// denominator of a figure scoped to months (product.regionAndMonthFilter, decisions.monthPresence). The twelve sum
// to the annual total exactly.
type MonthlyTotals map[string][12]int64

// LoadPresence reads a generated presence table into the North American catalog.
func LoadPresence(r io.Reader) (Presence, Totals, MonthlyTotals, error) {
	return naCatalog.LoadPresence(r)
}

// LoadPresence reads the generated presence table, validating every region ID
// against this catalog. Comment lines carry the region names for a human
// reading the file and are not parsed back.
func (c *Catalog) LoadPresence(r io.Reader) (Presence, Totals, MonthlyTotals, error) {
	out := Presence{}
	totals := Totals{}
	monthly := MonthlyTotals{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		t := sc.Text()
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		name, rest, ok := strings.Cut(t, "\t")
		if !ok {
			return nil, nil, nil, fmt.Errorf("region presence line %d: no tab", line)
		}
		// A "total" row carries a region's own count, over every bird
		// recorded there. No species name collides: they are binomials.
		if name == "total" {
			gid, n, ok := strings.Cut(rest, "\t")
			if !ok {
				return nil, nil, nil, fmt.Errorf("region presence line %d: total row needs a region and a count", line)
			}
			ms, sum, err := parseMonths(strings.TrimSpace(n))
			if err != nil {
				return nil, nil, nil, fmt.Errorf("region presence line %d: %w", line, err)
			}
			if c != nil {
				if _, known := c.Get(gid); !known {
					return nil, nil, nil, fmt.Errorf("region presence line %d: %q is in no region table entry", line, gid)
				}
			}
			totals[gid] = sum
			monthly[gid] = ms
			continue
		}
		if rest == "" {
			out[name] = nil
			continue
		}
		var rs []Reported
		for _, pair := range strings.Split(rest, ",") {
			sep := strings.LastIndexByte(pair, ':')
			if sep < 0 {
				return nil, nil, nil, fmt.Errorf("region presence line %d: %q is not region:records", line, pair)
			}
			id, n := pair[:sep], pair[sep+1:]
			id, below := strings.CutSuffix(id, BelowMark)
			if c != nil {
				if _, known := c.Get(id); !known {
					return nil, nil, nil, fmt.Errorf("region presence line %d: %q is in no region table entry", line, id)
				}
			}
			counts, flags, _ := strings.Cut(n, "!")
			ms, sum, err := parseMonths(counts)
			if err != nil {
				return nil, nil, nil, fmt.Errorf("region presence line %d: %w", line, err)
			}
			rep := Reported{ID: id, Records: sum, Months: ms, Below: below}
			if flags != "" {
				if len(flags) != 12 || strings.Trim(flags, "01") != "" {
					return nil, nil, nil, fmt.Errorf("region presence line %d: withheld flags %q "+
						"are not twelve 0s and 1s", line, flags)
				}
				for m, c := range flags {
					rep.Withheld[m] = c == '1'
				}
			}
			rs = append(rs, rep)
		}
		out[name] = rs
	}
	if err := sc.Err(); err != nil {
		return nil, nil, nil, err
	}
	if len(totals) == 0 {
		return nil, nil, nil, fmt.Errorf("region presence has no total rows; the share of a " +
			"region's records cannot be computed without its denominator")
	}
	return out, totals, monthly, nil
}

// parseMonths reads `jan|feb|...|dec` and returns the twelve and their sum.
//
// The annual figure is the sum and is never written down, so the two cannot
// drift: a table carrying both would eventually carry a year that is not
// what its months add to, and nothing would notice (product.regionAndMonthFilter, decisions.monthPresence).
func parseMonths(s string) (ms [12]int64, sum int64, err error) {
	parts := strings.Split(s, "|")
	if len(parts) != 12 {
		return ms, 0, fmt.Errorf("%q has %d monthly counts, want 12", s, len(parts))
	}
	for i, p := range parts {
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return ms, 0, fmt.Errorf("month %d of %q: %w", i+1, s, err)
		}
		if v < 0 {
			return ms, 0, fmt.Errorf("month %d of %q is negative", i+1, s)
		}
		ms[i] = v
		sum += v
	}
	return ms, sum, nil
}
