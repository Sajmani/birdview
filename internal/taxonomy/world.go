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

package taxonomy

import (
	"sort"
	"strings"
)

// WorldAviListRenames maps published eBird/iNaturalist binomials outside North
// America onto the AviList v2025b names under which -world serves the same taxon
// (gender-agreement endings, genus moves, and corrected epithets). Kept apart
// from AviListRenames so North America's tables stay untouched
// (decisions.worldwideRegionsAndBoundaries).
var WorldAviListRenames = map[string]string{
	"Ramphocelus bresilius":         "Ramphocelus bresilia",
	"Psitteuteles pusillus":         "Parvipsitta pusilla",
	"Psitteuteles porphyrocephalus": "Parvipsitta porphyrocephala",
	"Oressochen melanopterus":       "Chloephaga melanoptera",
	"Oressochen jubatus":            "Neochen jubata",
	"Cyanocorax caeruleus":          "Cyanocorax coeruleus",
	"Sylviorthorhynchus desmursii":  "Sylviorthorhynchus desmurii",
	"Grus paradiseus":               "Grus paradisea",
	"Grus carunculatus":             "Grus carunculata",
	"Euthlypis lachrymosa":          "Basileuterus lachrymosus",
	"Protopelma chrysolophum":       "Neopelma chrysolophum",
	"Poospizopsis hypochondria":     "Poospizopsis hypocondria",
}

var worldAviListRenamedFrom = func() map[string]string {
	m := make(map[string]string, len(WorldAviListRenames))
	for from, to := range WorldAviListRenames {
		m[to] = from
	}
	return m
}()

// WorldCountedAs holds eBird/iNaturalist species concepts that AviList v2025b
// treats as subspecies of a drawn species under -world. Numenius phaeopus and
// Gygis alba are deliberately absent here because -world draws both halves of
// each split and handles them via WorldSharedNames instead
// (decisions.worldwideRegionsAndBoundaries).
var WorldCountedAs = []Counted{
	{
		Published: "Corvus cornix",
		Species:   "Corvus corone",
		Why:       "AviList treats the Hooded Crow as a subspecies of the Carrion Crow (Corvus corone), while eBird and iNaturalist file them separately as Corvus cornix.",
	},
	{
		Published: "Vireo swainsoni",
		Species:   "Vireo gilvus",
		Why:       "AviList treats the Western Warbling Vireo as a subspecies of the Warbling Vireo (Vireo gilvus), while eBird files it separately under Vireo swainsoni.",
	},
	{
		Published: "Porphyrio melanotus",
		Species:   "Porphyrio porphyrio",
		Why:       "AviList treats the Australasian Swamphen as a subspecies of the Purple Swamphen (Porphyrio porphyrio), while eBird files it separately under Porphyrio melanotus.",
	},
	{
		Published: "Porphyrio poliocephalus",
		Species:   "Porphyrio porphyrio",
		Why:       "AviList treats the Gray-headed Swamphen as a subspecies of the Purple Swamphen (Porphyrio porphyrio), while eBird files it separately under Porphyrio poliocephalus.",
	},
	{
		Published: "Porphyrio madagascariensis",
		Species:   "Porphyrio porphyrio",
		Why:       "AviList treats the African Swamphen as a subspecies of the Purple Swamphen (Porphyrio porphyrio), while eBird files it separately under Porphyrio madagascariensis.",
	},
	{
		Published: "Pericrocotus speciosus",
		Species:   "Pericrocotus flammeus",
		Why:       "AviList treats the Scarlet Minivet as a subspecies of the Orange Minivet (Pericrocotus flammeus), while eBird files it under Pericrocotus speciosus.",
	},
	{
		Published: "Saxicola stejnegeri",
		Species:   "Saxicola maurus",
		Why:       "AviList does not recognize Stejneger's Stonechat as a species separate from the Siberian Stonechat (Saxicola maurus), while eBird and iNaturalist file it under Saxicola stejnegeri.",
	},
	{
		Published: "Oxyura ferruginea",
		Species:   "Oxyura jamaicensis",
		Why:       "AviList treats the Andean Duck as a subspecies of the Ruddy Duck (Oxyura jamaicensis), while eBird files it under Oxyura ferruginea.",
	},
	{
		Published: "Puffinus mauretanicus",
		Species:   "Puffinus yelkouan",
		Why:       "AviList treats the Balearic Shearwater as a subspecies of the Yelkouan Shearwater (Puffinus yelkouan), while eBird files it under Puffinus mauretanicus.",
	},
	{
		Published: "Sturnia blythii",
		Species:   "Sturnia malabarica",
		Why:       "AviList treats the Malabar Starling as a subspecies of the Chestnut-tailed Starling (Sturnia malabarica), while eBird files it under Sturnia blythii.",
	},
	{
		Published: "Mionectes galbinus",
		Species:   "Mionectes olivaceus",
		Why:       "AviList treats the Olive-striped Flycatcher as a subspecies of the Olive-streaked Flycatcher (Mionectes olivaceus), while eBird files it under Mionectes galbinus.",
	},
	{
		Published: "Dacnis egregia",
		Species:   "Dacnis lineata",
		Why:       "AviList treats the Yellow-tufted Dacnis as a subspecies of the Black-faced Dacnis (Dacnis lineata), while eBird files it under Dacnis egregia.",
	},
	{
		Published: "Apus cooki",
		Species:   "Apus pacificus",
		Why:       "AviList treats Cook's Swift as a subspecies of the Pacific Swift (Apus pacificus), while eBird files it under Apus cooki.",
	},
	{
		Published: "Apus leuconyx",
		Species:   "Apus pacificus",
		Why:       "AviList treats Blyth's Swift as a subspecies of the Pacific Swift (Apus pacificus), while eBird files it under Apus leuconyx.",
	},
	{
		Published: "Apus salimalii",
		Species:   "Apus pacificus",
		Why:       "AviList treats Salim Ali's Swift as a subspecies of the Pacific Swift (Apus pacificus), while eBird files it under Apus salimalii.",
	},
	{
		Published: "Formicarius destructus",
		Species:   "Formicarius nigricapillus",
		Why:       "AviList treats Formicarius destructus as a subspecies of the Black-headed Antthrush (Formicarius nigricapillus), while eBird files it separately.",
	},
}

var worldCountedByLower = func() map[string]string {
	m := make(map[string]string, len(WorldCountedAs))
	for _, c := range WorldCountedAs {
		m[strings.ToLower(c.Published)] = strings.ToLower(c.Species)
	}
	return m
}()

// WorldSharedNames is empty under -world: in GBIF download 0027749-261118162104854,
// eBird's 2026 taxonomy already separates Setophaga aestiva/petechia, Trogon
// ambiguus/elegans, Numenius hudsonicus/phaeopus, and Gygis candida/alba, so
// copying shared counts under -world would overwrite real species counts
// (decisions.worldwideRegionsAndBoundaries).
var WorldSharedNames []SharedName

// WorldOccurrence normalizes a published GBIF scientific name onto its AviList
// binomial under -world, lowercased for joining. Unlike Occurrence, it leaves
// Numenius phaeopus and Gygis alba unmerged alongside worldwide renames and
// lumps (decisions.worldwideRegionsAndBoundaries).
func WorldOccurrence(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	b, ok := Binomial(lower)
	if !ok {
		return lower
	}
	t := strings.ToUpper(b[:1]) + b[1:]
	if alt, ok := AviListRenames[t]; ok {
		return strings.ToLower(alt)
	}
	if alt, ok := WorldAviListRenames[t]; ok {
		return strings.ToLower(alt)
	}
	if alt, ok := worldCountedByLower[b]; ok {
		return alt
	}
	return b
}

// AviListRenamedFor returns the published alias for aviList in NA or -world.
func AviListRenamedFor(aviList string, world bool) (string, bool) {
	if old, ok := AviListRenamedFrom[aviList]; ok {
		return old, true
	}
	if world {
		old, ok := worldAviListRenamedFrom[aviList]
		return old, ok
	}
	return "", false
}

// CountedIntoFor returns the published names counted as aviList in NA or -world.
func CountedIntoFor(aviList string, world bool) []Counted {
	if !world {
		return CountedInto(aviList)
	}
	var out []Counted
	for _, c := range WorldCountedAs {
		if c.Species == aviList {
			out = append(out, c)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Published < out[j].Published })
	return out
}

// SharedWithFor returns the other species a shared name covers in NA or -world.
func SharedWithFor(aviList string, world bool) (other, source, why string, ok bool) {
	if world {
		return "", "", "", false
	}
	return SharedWith(aviList)
}
