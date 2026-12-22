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
	"math"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"birdview/internal/boundary"
	"birdview/internal/dataset"
	"birdview/internal/region"
)

// Equal Earth projection (Šavrič et al., 2018): equal-area pseudocylindrical
// projection showing the full globe at once with true relative land areas
// (decisions.speciesPageRegionListAndMap).
const (
	eeA1 = 1.340264
	eeA2 = -0.081106
	eeA3 = 0.000893
	eeA4 = 0.003796
	eeM  = 0.8660254037844386 // sqrt(3)/2
)

func equalEarth(lonDeg, latDeg float64) (float64, float64) {
	lam := lonDeg * math.Pi / 180
	phi := latDeg * math.Pi / 180
	sinTh := eeM * math.Sin(phi)
	if sinTh > 1 {
		sinTh = 1
	} else if sinTh < -1 {
		sinTh = -1
	}
	th := math.Asin(sinTh)
	th2 := th * th
	th6 := th2 * th2 * th2
	x := (2 * eeM * lam * math.Cos(th)) / (1.5 * (eeA1 + 3*eeA2*th2 + th6*(7*eeA3+9*eeA4*th2)))
	y := th * (eeA1 + eeA2*th2 + th6*(eeA3+eeA4*th2))
	return x, -y // SVG y grows downward
}

var (
	rangeMapOnceWorld sync.Once
	rangeMapOnceNA    sync.Once
	rangeMapWorld     *rangeMapBase
	rangeMapNA        *rangeMapBase
)

func cachedRangeMapBase(raw []byte, world bool) *rangeMapBase {
	if world {
		rangeMapOnceWorld.Do(func() { rangeMapWorld = buildRangeMapBase(raw, true) })
		return rangeMapWorld
	}
	rangeMapOnceNA.Do(func() { rangeMapNA = buildRangeMapBase(raw, false) })
	return rangeMapNA
}

// rangeMapBase holds the pre-projected SVG paths for every land region and
// pre-projected ocean coordinates for sea regions, computed once at startup.
type rangeMapBase struct {
	ViewW   float64
	ViewH   float64
	Outline string // Equal Earth ocean silhouette path (world mode)
	Regions []rangeMapPoly
	Seas    map[string][2]float64 // MRGID -> [svgX, svgY]
}

type rangeMapPoly struct {
	ID   string
	Slug string
	Path string
	CX   float64 // centroid X of largest ring (for lasso hit-testing)
	CY   float64 // centroid Y of largest ring
}

// speciesRangeMap is the per-species SVG range map rendered on detail.html.
type speciesRangeMap struct {
	ViewW   float64
	ViewH   float64
	Outline string
	Absent  []string
	Present []rangeMapHit
	Seas    []rangeMapSea
	SubJSON string          // JSON map of regionID -> subregion drawer data for clickable regions
	SubIDs  map[string]bool // region IDs present in SubJSON (not serialized)
}

type rangeMapHit struct {
	ID      string
	Path    string
	Class   string // rm-hit, rm-hit-lo, rm-hit-mid, rm-hit-hi
	Title   string
	URL     template.URL
	HasSubs bool
}

type rangeMapSea struct {
	ID      string
	X, Y    float64
	Class   string
	Title   string
	URL     template.URL
	HasSubs bool
}

type rangeMapSubEntry struct {
	Name string `json:"n"`
	URL  string `json:"u"`
	On   bool   `json:"on,omitempty"`
}

type rangeMapDrawerData struct {
	Name string             `json:"n"`
	URL  string             `json:"u"`
	Note string             `json:"note,omitempty"`
	Subs []rangeMapSubEntry `json:"s"`
}

func buildRangeMapBase(raw []byte, world bool) *rangeMapBase {
	bf, err := boundary.Parse(raw)
	if err != nil || len(bf.Land) == 0 {
		return nil
	}

	const targetW = 600.0
	const pad = 6.0

	var minX, maxX, minY, maxY float64
	if world {
		minX, _ = equalEarth(-180, 0)
		maxX, _ = equalEarth(180, 0)
		_, minY = equalEarth(0, 90)
		_, maxY = equalEarth(0, -90)
	} else {
		minX, minY = math.Inf(1), math.Inf(1)
		maxX, maxY = math.Inf(-1), math.Inf(-1)
		for _, l := range bf.Land {
			for _, r := range l.Rings {
				for _, pt := range boundary.Points(r) {
					x, y := equalEarth(pt[0], pt[1])
					if x < minX {
						minX = x
					}
					if x > maxX {
						maxX = x
					}
					if y < minY {
						minY = y
					}
					if y > maxY {
						maxY = y
					}
				}
			}
		}
	}

	spanX := maxX - minX
	spanY := maxY - minY
	if spanX <= 0 || spanY <= 0 {
		return nil
	}
	scale := (targetW - 2*pad) / spanX
	viewH := math.Round(spanY*scale + 2*pad)

	toSVG := func(lon, lat float64) (float64, float64) {
		x, y := equalEarth(lon, lat)
		return (x-minX)*scale + pad, (y-minY)*scale + pad
	}

	base := &rangeMapBase{
		ViewW: targetW,
		ViewH: viewH,
		Seas:  make(map[string][2]float64, len(seaCenters)),
	}

	if world {
		var ob strings.Builder
		first := true
		emit := func(lon, lat float64) {
			sx, sy := toSVG(lon, lat)
			if first {
				fmt.Fprintf(&ob, "M%.1f %.1f", sx, sy)
				first = false
			} else {
				fmt.Fprintf(&ob, "L%.1f %.1f", sx, sy)
			}
		}
		for lat := -90.0; lat <= 90.0; lat += 3.0 {
			emit(180, lat)
		}
		for lon := 180.0; lon >= -180.0; lon -= 6.0 {
			emit(lon, 90)
		}
		for lat := 90.0; lat >= -90.0; lat -= 3.0 {
			emit(-180, lat)
		}
		for lon := -180.0; lon <= 180.0; lon += 6.0 {
			emit(lon, -90)
		}
		ob.WriteByte('Z')
		base.Outline = ob.String()

		for sid, ll := range seaCenters {
			sx, sy := toSVG(ll[0], ll[1])
			base.Seas[sid] = [2]float64{math.Round(sx*10) / 10, math.Round(sy*10) / 10}
		}
	}

	byID := make(map[string]int, len(bf.Land))
	var builders []*strings.Builder
	var bestArea []float64
	const minDistSq = 1.6 * 1.6

	for _, l := range bf.Land {
		idx, ok := byID[l.ID]
		if !ok {
			idx = len(base.Regions)
			byID[l.ID] = idx
			base.Regions = append(base.Regions, rangeMapPoly{ID: l.ID, Slug: l.Region})
			builders = append(builders, &strings.Builder{})
			bestArea = append(bestArea, -1)
		}
		b := builders[idx]
		for _, r := range l.Rings {
			pts := boundary.Points(r)
			if len(pts) < 3 {
				continue
			}
			var sx0, sy0, lastX, lastY float64
			rMinX, rMaxX := math.Inf(1), math.Inf(-1)
			rMinY, rMaxY := math.Inf(1), math.Inf(-1)
			var kept int
			var ring strings.Builder
			for i, pt := range pts {
				sx, sy := toSVG(pt[0], pt[1])
				if sx < rMinX {
					rMinX = sx
				}
				if sx > rMaxX {
					rMaxX = sx
				}
				if sy < rMinY {
					rMinY = sy
				}
				if sy > rMaxY {
					rMaxY = sy
				}
				if i == 0 {
					sx0, sy0, lastX, lastY = sx, sy, sx, sy
					fmt.Fprintf(&ring, "M%.1f %.1f", sx, sy)
					kept = 1
					continue
				}
				if math.Abs(sx-lastX) > targetW*0.5 {
					continue
				}
				dx, dy := sx-lastX, sy-lastY
				if dx*dx+dy*dy < minDistSq && i < len(pts)-1 {
					continue
				}
				fmt.Fprintf(&ring, "L%.1f %.1f", sx, sy)
				lastX, lastY = sx, sy
				kept++
			}
			if kept >= 3 && ((lastX-sx0)*(lastX-sx0)+(lastY-sy0)*(lastY-sy0) >= 0.01 || kept >= 3) {
				ring.WriteByte('Z')
				b.WriteString(ring.String())
				if area := (rMaxX - rMinX) * (rMaxY - rMinY); area > bestArea[idx] {
					bestArea[idx] = area
					base.Regions[idx].CX = math.Round(((rMinX+rMaxX)/2)*10) / 10
					base.Regions[idx].CY = math.Round(((rMinY+rMaxY)/2)*10) / 10
				}
			}
		}
	}
	for i, b := range builders {
		base.Regions[i].Path = b.String()
	}
	return base
}

// buildPlaceMapJSON encodes the pre-projected Equal Earth map for the Place
// popover's interactive click/circle picker (decisions.placeMapPicker).
func buildPlaceMapJSON(base *rangeMapBase, cat *region.Catalog) []byte {
	if base == nil {
		return nil
	}
	type landJSON struct {
		ID string  `json:"id"`
		S  string  `json:"s"`
		N  string  `json:"n"`
		D  string  `json:"d"`
		CX float64 `json:"cx"`
		CY float64 `json:"cy"`
	}
	type seaJSON struct {
		ID string  `json:"id"`
		S  string  `json:"s"`
		N  string  `json:"n"`
		X  float64 `json:"x"`
		Y  float64 `json:"y"`
	}
	type payload struct {
		W float64    `json:"w"`
		H float64    `json:"h"`
		O string     `json:"o,omitempty"`
		L []landJSON `json:"l"`
		M []seaJSON  `json:"m,omitempty"`
	}
	p := payload{
		W: base.ViewW,
		H: base.ViewH,
		O: base.Outline,
		L: make([]landJSON, 0, len(base.Regions)),
	}
	for _, r := range base.Regions {
		if r.Path == "" {
			continue
		}
		name, slug := r.Slug, r.Slug
		if cat != nil {
			if rg, ok := cat.Get(r.ID); ok {
				name, slug = rg.Name, rg.Slug()
			}
		}
		p.L = append(p.L, landJSON{ID: r.ID, S: slug, N: name, D: r.Path, CX: r.CX, CY: r.CY})
	}
	if len(base.Seas) > 0 && cat != nil {
		var sids []string
		for sid := range base.Seas {
			if _, ok := cat.Get(sid); ok {
				sids = append(sids, sid)
			}
		}
		sort.Strings(sids)
		p.M = make([]seaJSON, 0, len(sids))
		for _, sid := range sids {
			rg, _ := cat.Get(sid)
			xy := base.Seas[sid]
			p.M = append(p.M, seaJSON{ID: sid, S: rg.Slug(), N: rg.Name, X: xy[0], Y: xy[1]})
		}
	}
	b, err := json.Marshal(p)
	if err != nil {
		return nil
	}
	return b
}

func coverageClass(baseCls, frac string) string {
	if frac == "" {
		return baseCls
	}
	mStr, nStr, ok := strings.Cut(frac, "/")
	if !ok {
		return baseCls
	}
	m, errM := strconv.Atoi(mStr)
	n, errN := strconv.Atoi(nStr)
	if errM != nil || errN != nil || n <= 0 {
		return baseCls
	}
	ratio := float64(m) / float64(n)
	switch {
	case ratio < 0.34:
		return baseCls + " rm-hit-lo"
	case ratio < 0.67:
		return baseCls + " rm-hit-mid"
	default:
		return baseCls + " rm-hit-hi"
	}
}

func (s *server) buildSpeciesRangeMap(sp *dataset.Species, opt options, counties map[string]string) *speciesRangeMap {
	if s.rangeMap == nil || len(sp.Regions) == 0 {
		return nil
	}
	cat := opt.regCat()
	inSp := make(map[string]bool, len(sp.Regions))
	for _, id := range sp.Regions {
		inSp[id] = true
	}
	baseQ := url.Values{}
	if opt.Metric3 {
		baseQ.Set("units", "metric")
	}
	if opt.Locale == dataset.LocaleWorld {
		baseQ.Set("names", string(dataset.LocaleWorld))
	}
	unitWord := "counties"
	if cat.IsWorld() {
		unitWord = "subdivisions"
	}

	rm := &speciesRangeMap{
		ViewW:   s.rangeMap.ViewW,
		ViewH:   s.rangeMap.ViewH,
		Outline: s.rangeMap.Outline,
	}

	subDrawers := map[string]rangeMapDrawerData{}
	buildDrawer := func(id, name, slug, frac, noun string) bool {
		if opt.Counties == nil {
			return false
		}
		kids := cat.ChildrenOf(id)
		if len(kids) == 0 {
			return false
		}
		rq := cloneValues(baseQ)
		rq.Set("region", slug)
		subs := make([]rangeMapSubEntry, 0, len(kids))
		onCount := 0
		for _, kid := range kids {
			kq := cloneValues(baseQ)
			kq.Set("region", kid.Slug())
			e, found := opt.Counties.entry(sp, kid.ID)
			on := found && !e.Below()
			if on {
				onCount++
			}
			subs = append(subs, rangeMapSubEntry{
				Name: kid.Name,
				URL:  string(nextURL(kq)),
				On:   on,
			})
		}
		note := fmt.Sprintf("%d of %d %s", onCount, len(kids), noun)
		if frac != "" {
			if mStr, nStr, ok := strings.Cut(frac, "/"); ok {
				note = fmt.Sprintf("%s of %s %s", mStr, nStr, noun)
			}
		}
		subDrawers[id] = rangeMapDrawerData{
			Name: name,
			URL:  string(nextURL(rq)),
			Note: note,
			Subs: subs,
		}
		return true
	}

	for _, poly := range s.rangeMap.Regions {
		if poly.Path == "" {
			continue
		}
		if !inSp[poly.ID] {
			rm.Absent = append(rm.Absent, poly.Path)
			continue
		}
		name := poly.Slug
		slug := poly.Slug
		if rg, ok := cat.Get(poly.ID); ok {
			name = rg.Name
			slug = rg.Slug()
		}
		rq := cloneValues(baseQ)
		rq.Set("region", slug)
		frac := counties[poly.ID]
		title := name
		if frac != "" {
			if mStr, nStr, ok := strings.Cut(frac, "/"); ok {
				title = fmt.Sprintf("%s — %s of %s %s", name, mStr, nStr, unitWord)
			}
		}
		hasSubs := buildDrawer(poly.ID, name, slug, frac, unitWord)
		rm.Present = append(rm.Present, rangeMapHit{
			ID:      poly.ID,
			Path:    poly.Path,
			Class:   coverageClass("rm-hit", frac),
			Title:   title,
			URL:     nextURL(rq),
			HasSubs: hasSubs,
		})
	}

	// Plot sea occurrences directly on the Equal Earth ocean at their
	// representative coordinates (no polygon geometry).
	if len(s.rangeMap.Seas) > 0 {
		var seaIDs []string
		for id := range inSp {
			if _, ok := s.rangeMap.Seas[id]; ok {
				seaIDs = append(seaIDs, id)
			}
		}
		sort.Strings(seaIDs)
		for _, id := range seaIDs {
			xy := s.rangeMap.Seas[id]
			name, slug := id, id
			if rg, ok := cat.Get(id); ok {
				name = rg.Name
				slug = rg.Slug()
			}
			rq := cloneValues(baseQ)
			rq.Set("region", slug)
			frac := counties[id]
			title := name
			if frac != "" {
				if mStr, nStr, ok := strings.Cut(frac, "/"); ok {
					title = fmt.Sprintf("%s — %s of %s parts", name, mStr, nStr)
				}
			}
			hasSubs := buildDrawer(id, name, slug, frac, "sea parts")
			rm.Seas = append(rm.Seas, rangeMapSea{
				ID:      id,
				X:       xy[0],
				Y:       xy[1],
				Class:   coverageClass("rm-sea", frac),
				Title:   title,
				URL:     nextURL(rq),
				HasSubs: hasSubs,
			})
		}
	}

	if len(rm.Present) == 0 && len(rm.Seas) == 0 {
		return nil
	}
	if len(subDrawers) > 0 {
		rm.SubIDs = make(map[string]bool, len(subDrawers))
		for id := range subDrawers {
			rm.SubIDs[id] = true
		}
		if b, err := json.Marshal(subDrawers); err == nil {
			rm.SubJSON = string(b)
		}
	}
	return rm
}
