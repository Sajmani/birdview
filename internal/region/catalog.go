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

package region

import (
	"bufio"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
)

// Catalog holds a complete set of filterable places — either the North American
// fixed catalog (NorthAmerica) or a loaded global catalog (LoadWorld)
// extended at runtime with counties or admin-1 subdivisions. Keeping each server's
// catalog on the instance avoids shared mutable package state across tests and
// North America vs -world servers.
type Catalog struct {
	mu        sync.RWMutex
	all       map[string]Region
	bySlug    map[string]Region
	retired   map[string]Region
	children  map[string][]Region // lazy parent -> sorted children index; cleared on mutation
	byZone    map[string][]Region // lazy zone -> sorted top-level regions; cleared on mutation
	landIDs   []string            // lazy sorted top-level land IDs; cleared on mutation
	topLen    int                 // lazy top-level region count; cleared on mutation
	topLenSet bool
	zones     []string
	world     bool
}

func (c *Catalog) invalidateCache() {
	c.mu.Lock()
	c.children = nil
	c.byZone = nil
	c.landIDs = nil
	c.topLen = 0
	c.topLenSet = false
	c.mu.Unlock()
}

// IsWorld reports whether this catalog is a loaded worldwide Country -> Admin-1 catalog.
func (c *Catalog) IsWorld() bool { return c.world }

// Zones lists this catalog's geographic zone names in browse display order.
func (c *Catalog) Zones() []string { return append([]string(nil), c.zones...) }

// Get returns a region by ID.
func (c *Catalog) Get(id string) (Region, bool) {
	r, ok := c.all[id]
	return r, ok
}

// BySlug resolves a URL token to a region.
func (c *Catalog) BySlug(slug string) (Region, bool) {
	r, ok := c.bySlug[slug]
	return r, ok
}

// Retired resolves a retired URL value (such as a postal abbreviation or island
// name) to its current region for a permanent redirect.
func (c *Catalog) Retired(v string) (Region, bool) {
	r, ok := c.retired[v]
	return r, ok
}

// Len is how many top-level regions "every region" means: countries, states,
// territories, and seas, excluding counties, admin-1, and EEZ/High Seas subdivisions inside them.
func (c *Catalog) Len() int {
	c.mu.RLock()
	if c.topLenSet {
		n := c.topLen
		c.mu.RUnlock()
		return n
	}
	c.mu.RUnlock()

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.topLenSet {
		n := 0
		for _, r := range c.all {
			if r.Kind != County && r.Kind != Admin1 && r.Kind != SeaSub {
				n++
			}
		}
		c.topLen = n
		c.topLenSet = true
	}
	return c.topLen
}

// InZone lists the top-level regions of one zone, sorted by name.
func (c *Catalog) InZone(zone string) []Region {
	c.mu.RLock()
	if c.byZone != nil {
		list := c.byZone[zone]
		c.mu.RUnlock()
		if len(list) == 0 {
			return nil
		}
		return append([]Region(nil), list...)
	}
	c.mu.RUnlock()

	c.mu.Lock()
	if c.byZone == nil {
		idx := make(map[string][]Region, len(c.zones))
		for _, r := range c.all {
			if r.zone != "" {
				idx[r.zone] = append(idx[r.zone], r)
			}
		}
		for z, list := range idx {
			sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
			idx[z] = list
		}
		c.byZone = idx
	}
	list := c.byZone[zone]
	c.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	return append([]Region(nil), list...)
}

// LandIDs lists every top-level land region ID, sorted.
func (c *Catalog) LandIDs() []string {
	c.mu.RLock()
	if c.landIDs != nil {
		out := append([]string(nil), c.landIDs...)
		c.mu.RUnlock()
		return out
	}
	c.mu.RUnlock()

	c.mu.Lock()
	if c.landIDs == nil {
		var out []string
		for id, r := range c.all {
			if r.Kind == Land {
				out = append(out, id)
			}
		}
		sort.Strings(out)
		c.landIDs = out
	}
	out := append([]string(nil), c.landIDs...)
	c.mu.Unlock()
	return out
}

// ChildrenOf lists a region's subdivisions (counties in North America, admin-1
// units under countries worldwide, or EEZ/High Seas parts under IHO sea areas),
// sorted by name then ID.
func (c *Catalog) ChildrenOf(parent string) []Region {
	c.mu.RLock()
	if c.children != nil {
		list := c.children[parent]
		c.mu.RUnlock()
		if len(list) == 0 {
			return nil
		}
		return append([]Region(nil), list...)
	}
	c.mu.RUnlock()

	c.mu.Lock()
	if c.children == nil {
		idx := make(map[string][]Region)
		for _, r := range c.all {
			if (r.Kind == County || r.Kind == Admin1 || r.Kind == SeaSub) && r.Parent != "" {
				idx[r.Parent] = append(idx[r.Parent], r)
			}
		}
		for p, list := range idx {
			sort.Slice(list, func(i, j int) bool {
				if list[i].Name != list[j].Name {
					return list[i].Name < list[j].Name
				}
				return list[i].ID < list[j].ID
			})
			idx[p] = list
		}
		c.children = idx
	}
	list := c.children[parent]
	c.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	return append([]Region(nil), list...)
}

// Label is how a page names the region: a county with its state's postal code
// ("Kings, NY"), a non-US/CA admin-2 with its admin-1 and country ("Oxfordshire,
// England, United Kingdom"), an admin-1 subdivision with its country ("São Paulo,
// Brazil"), or the region's own name for countries, states, islands, and seas.
func (c *Catalog) Label(r Region) string {
	switch r.Kind {
	case County:
		if p, ok := c.all[r.Parent]; ok {
			if p.Code != "" {
				return r.Name + ", " + p.Code
			}
			if p.Name != "" && !strings.EqualFold(r.Name, p.Name) {
				if gp, ok := c.all[p.Parent]; ok && gp.Name != "" && !strings.EqualFold(p.Name, gp.Name) {
					return r.Name + ", " + p.Name + ", " + gp.Name
				}
				return r.Name + ", " + p.Name
			}
			if gp, ok := c.all[p.Parent]; ok && gp.Name != "" {
				return r.Name + ", " + gp.Name
			}
		}
	case Admin1:
		if p, ok := c.all[r.Parent]; ok && p.Name != "" && !strings.EqualFold(r.Name, p.Name) {
			return r.Name + ", " + p.Name
		}
	}
	return r.Name
}

// Ancestors returns the chain of parent IDs from id's immediate parent up to
// the top-level region (e.g., USA.33.24_1 -> [USA.33_1, USA]), or nil for
// top-level regions.
func (c *Catalog) Ancestors(id string) []string {
	var out []string
	cur := id
	for {
		r, ok := c.all[cur]
		if !ok || r.Parent == "" {
			return out
		}
		out = append(out, r.Parent)
		cur = r.Parent
	}
}

// IsDescendant reports whether ancestor appears anywhere in id's ancestor chain.
func (c *Catalog) IsDescendant(id, ancestor string) bool {
	for _, a := range c.Ancestors(id) {
		if a == ancestor {
			return true
		}
	}
	return false
}

// AddSubdivision registers a county, admin-1, or EEZ/High Seas subdivision under
// its parent region. Under -world, County attaches under its Admin1 parent
// (decisions.worldwideAdmin2OnDemand). Registering an identical entry twice is a no-op.
func (c *Catalog) AddSubdivision(id, name, parent string, kind Kind) error {
	p, ok := c.all[parent]
	wantParent := Land
	switch {
	case kind == SeaSub:
		wantParent = Marine
	case kind == County && c.world:
		wantParent = Admin1
	}
	if !ok || p.Kind != wantParent {
		return fmt.Errorf("region: subdivision %s (%s) names %q, which is not a %s region", id, name, parent, wantParent)
	}
	if r, ok := c.all[id]; ok {
		if r.Kind == kind && r.Parent == parent && (r.Name == name || kind == Admin1 || kind == SeaSub || kind == County) {
			return nil
		}
		return fmt.Errorf("region: subdivision %s collides with region %s (%s)", id, r.ID, r.Name)
	}
	if _, dup := c.bySlug[id]; dup {
		return fmt.Errorf("region: subdivision %s collides with a URL value already in use", id)
	}
	r := Region{ID: id, Name: name, Kind: kind, Parent: parent}
	c.all[id] = r
	c.bySlug[r.Slug()] = r
	c.invalidateCache()
	return nil
}

// Admin1Parent extracts the GADM level-0 country code from a GADM level-1 code
// ("USA.33_1" -> "USA", "CHN.HKG" -> "CHN", "GHA1_2" -> "GHA"). It reports
// false for countries, level-2 counties, and seas.
func Admin1Parent(id string) (string, bool) {
	dots := strings.Count(id, ".")
	if dots == 1 {
		i := strings.Index(id, ".")
		if i > 0 && i+1 < len(id) && id[:i] != "SEA" {
			return id[:i], true
		}
		return "", false
	}
	// Ghana in GADM 4.1 omits the dot (GHA1_2..GHA16_2).
	if dots == 0 && len(id) >= 6 && strings.Contains(id[3:], "_") {
		for i := 0; i < 3; i++ {
			if id[i] < 'A' || id[i] > 'Z' {
				return "", false
			}
		}
		if id[3] >= '0' && id[3] <= '9' {
			return id[:3], true
		}
	}
	return "", false
}

// LoadWorld reads a generated world-regions.tsv catalog into a Catalog,
// indexing countries by geographic zone, admin-1 subdivisions under their
// countries, and retired North American URL slugs (postal codes and islands) for
// permanent redirects (decisions.worldwideRegionsAndBoundaries).
func LoadWorld(r io.Reader) (*Catalog, error) {
	c := &Catalog{
		all:     map[string]Region{},
		bySlug:  map[string]Region{},
		retired: map[string]Region{},
		world:   true,
	}
	zoneSet := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		t := sc.Text()
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Split(t, "\t")
		switch f[0] {
		case "Z":
			if len(f) < 2 || f[1] == "" {
				return nil, fmt.Errorf("world catalog line %d: Z needs zone name", line)
			}
			if !zoneSet[f[1]] {
				zoneSet[f[1]] = true
				c.zones = append(c.zones, f[1])
			}
		case "C":
			if len(f) < 5 {
				return nil, fmt.Errorf("world catalog line %d: C needs 5+ columns, got %d", line, len(f))
			}
			id, code, name, zone := f[1], f[2], f[3], f[4]
			if id == "" || name == "" || !zoneSet[zone] {
				return nil, fmt.Errorf("world catalog line %d: invalid C entry %q (%q)", line, id, zone)
			}
			if _, dup := c.all[id]; dup {
				return nil, fmt.Errorf("world catalog line %d: duplicate ID %q", line, id)
			}
			var variants []string
			if len(f) >= 6 && f[5] != "" {
				variants = strings.Split(f[5], "|")
			}
			rg := Region{ID: id, Code: code, Name: name, Kind: Land, zone: zone, Variants: variants}
			if other, dup := c.bySlug[rg.Slug()]; dup {
				return nil, fmt.Errorf("world catalog line %d: %s and %s share slug %q", line, other.ID, rg.ID, rg.Slug())
			}
			c.all[id] = rg
			c.bySlug[rg.Slug()] = rg
			c.invalidateCache()
		case "S":
			if len(f) < 5 {
				return nil, fmt.Errorf("world catalog line %d: S needs 5+ columns, got %d", line, len(f))
			}
			parent, id, code, name := f[1], f[2], f[3], f[4]
			if p, ok := c.all[parent]; !ok || p.Kind != Land {
				return nil, fmt.Errorf("world catalog line %d: S %s names unknown parent %q", line, id, parent)
			}
			if id == "" || name == "" {
				return nil, fmt.Errorf("world catalog line %d: invalid S entry %q", line, id)
			}
			if _, dup := c.all[id]; dup {
				return nil, fmt.Errorf("world catalog line %d: duplicate ID %q", line, id)
			}
			var variants []string
			if len(f) >= 6 && f[5] != "" {
				variants = strings.Split(f[5], "|")
			}
			rg := Region{ID: id, Code: code, Name: name, Kind: Admin1, Parent: parent, Variants: variants}
			if other, dup := c.bySlug[rg.Slug()]; dup {
				return nil, fmt.Errorf("world catalog line %d: %s and %s share slug %q", line, other.ID, rg.ID, rg.Slug())
			}
			c.all[id] = rg
			c.bySlug[rg.Slug()] = rg
			c.invalidateCache()
		default:
			return nil, fmt.Errorf("world catalog line %d: unknown record kind %q", line, f[0])
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if len(c.zones) == 0 {
		return nil, fmt.Errorf("world catalog has no zones")
	}
	// Preserve North American retired slugs (postal abbreviations and island names)
	// so every existing North American link keeps redirecting permanently.
	na := NorthAmerica()
	for id, naR := range na.all {
		if naR.Kind != Land {
			continue
		}
		wR, ok := c.all[id]
		if !ok {
			continue
		}
		old := naR.retiredSlug()
		if cur, dup := c.bySlug[old]; dup {
			return nil, fmt.Errorf("world catalog: retired NA slug %q of %s collides with current %s", old, id, cur.ID)
		}
		c.retired[old] = wR
	}
	return c, nil
}

// LoadWorldSeas extends a loaded worldwide Catalog with the Marine Regions IHO
// Sea Areas and their EEZ/High Seas subdivisions from world-seas.tsv, and wires
// permanent redirects from the five legacy North American sea box slugs
// (decisions.worldwideSeasAndMarineRegions).
func (c *Catalog) LoadWorldSeas(r io.Reader) error {
	zoneSet := map[string]bool{}
	for _, z := range c.zones {
		zoneSet[z] = true
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	line := 0
	for sc.Scan() {
		line++
		t := sc.Text()
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Split(t, "\t")
		switch f[0] {
		case "Z":
			if len(f) < 2 || f[1] == "" {
				return fmt.Errorf("world seas line %d: Z needs zone name", line)
			}
			if !zoneSet[f[1]] {
				zoneSet[f[1]] = true
				c.zones = append(c.zones, f[1])
			}
		case "M":
			if len(f) < 4 {
				return fmt.Errorf("world seas line %d: M needs 4 columns, got %d", line, len(f))
			}
			id, name, zone := f[1], f[2], f[3]
			if id == "" || name == "" || !zoneSet[zone] {
				return fmt.Errorf("world seas line %d: invalid M entry %q (%q)", line, id, zone)
			}
			if _, dup := c.all[id]; dup {
				return fmt.Errorf("world seas line %d: duplicate ID %q", line, id)
			}
			rg := Region{ID: id, Name: name, Kind: Marine, zone: zone}
			if other, dup := c.bySlug[rg.Slug()]; dup {
				return fmt.Errorf("world seas line %d: %s and %s share slug %q", line, other.ID, rg.ID, rg.Slug())
			}
			c.all[id] = rg
			c.bySlug[rg.Slug()] = rg
			c.invalidateCache()
		case "E":
			if len(f) < 4 {
				return fmt.Errorf("world seas line %d: E needs 4 columns, got %d", line, len(f))
			}
			parent, id, name := f[1], f[2], f[3]
			if err := c.AddSubdivision(id, name, parent, SeaSub); err != nil {
				return fmt.Errorf("world seas line %d: %w", line, err)
			}
		default:
			return fmt.Errorf("world seas line %d: unknown record kind %q", line, f[0])
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	for old, targetID := range retiredSeaSlugs {
		target, ok := c.all[targetID]
		if !ok {
			continue
		}
		if cur, dup := c.bySlug[old]; dup {
			return fmt.Errorf("world seas: retired sea slug %q collides with current %s", old, cur.ID)
		}
		c.retired[old] = target
	}
	return nil
}
