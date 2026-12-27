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

// Package avonet reads morphometric traits from the AVONET workbook.
//
// AVONET ships three parallel taxonomies. BirdView's spine is AVONET2_eBird,
// but several ABA species that sheet lumps have their own row in
// AVONET1_BirdLife or AVONET3_BirdTree, and reading across all three is what
// decisions.abaSpeciesWithoutAvonet decided to do.
//
// Verifies: product.traitsFromAvonet, product.traitsPerSpecies, product.joinOnBinomial.
package avonet

import (
	"fmt"
	"strconv"
	"strings"

	"birdview/internal/xlsx"
)

// Sheet names, used verbatim as the Source in a provenance record so a reader
// can tell which taxonomy a value came from.
const (
	SheetEBird    = "AVONET2_eBird"
	SheetBirdLife = "AVONET1_BirdLife"
	SheetBirdTree = "AVONET3_BirdTree"
	SheetCross    = "BirdLife-eBird crosswalk"
	SheetRaw      = "AVONET_Raw_Data"
)

// Traits are the five AVONET measurements BirdView consumes. Other columns --
// Beak.Width, Beak.Depth, Hand-Wing.Index -- are deliberately not read: carrying
// unused data invites someone to invent a use for it (product.traitsPerSpecies).
//
// A column that stops earning its place leaves. Beak.Depth was read until the
// cranium model moved from bill depth to mass. Tarsus.Length made the round
// trip -- unused, then ingested when the diagram gained legs, then dropped
// again when the flight premise removed them (decisions.inFlightNoLegs).
type Traits struct {
	Culmen    float64 // Beak.Length_Culmen, mm
	Tail      float64 // Tail.Length, mm
	WingChord float64 // Wing.Length, mm -- folded wing, NOT wingspan
	Secondary float64 // Secondary1, mm
	Mass      float64 // grams

	// Habitat and Niche are AVONET's own categorical classifiers, taken
	// verbatim. They are **primary** values: AVONET records the one habitat
	// and the one feeding niche a species mostly uses, not every one it
	// uses. Anything BirdView adds beyond them is its own and is marked as
	// such (product.categoryProvenance).
	Habitat string // Habitat: Forest, Wetland, Marine, Grassland, ...
	Niche   string // Trophic.Niche: Invertivore, Aquatic predator, ...
	// Level is Trophic.Level: Herbivore, Carnivore, Omnivore, Scavenger.
	// Read because it disagrees with Niche usefully -- an Omnivore level
	// beside a specific niche is AVONET saying the diet is mixed and the
	// niche only names the larger half (product.habitatAndDietFilters).
	Level string

	// Provenance columns from AVONET's taxonomy sheets (decisions.avonetProvenanceAndErrata).
	MassSource string // Mass.Source: Dunning, DataFromSplit, Inferred, EltonTraits_GenAvg, EltonTraits_Model, ...
	Inferred   bool   // Inference == "YES"
	TraitsInf  string // Traits.inferred: semicolon-separated list of inferred traits
	RefSpecies string // Reference.species: donor species when inferred
	RawNote    string // non-empty when linear traits were recomputed from AVONET_Raw_Data with exclusions
}

// TraitInferred reports whether AVONET marks the named trait (e.g. "Beak Culmen",
// "Tail Length", "Wing Length", "Secondary1", "Body Mass") as inferred on this row.
func (t Traits) TraitInferred(name string) bool {
	if !t.Inferred || t.TraitsInf == "" {
		return false
	}
	for _, part := range strings.Split(t.TraitsInf, ";") {
		if strings.EqualFold(strings.TrimSpace(part), name) {
			return true
		}
	}
	return false
}

// MassIsSplitOrInferred reports whether AVONET's Mass on this row was borrowed
// from a taxonomic split or inferred from another species.
func (t Traits) MassIsSplitOrInferred() bool {
	return strings.EqualFold(t.MassSource, "DataFromSplit") ||
		strings.EqualFold(t.MassSource, "Inferred") ||
		t.TraitInferred("Body Mass")
}

// MassIsModeled reports whether AVONET's Mass on this row came from an
// EltonTraits genus average or allometric model.
func (t Traits) MassIsModeled() bool {
	return strings.EqualFold(t.MassSource, "EltonTraits_GenAvg") ||
		strings.EqualFold(t.MassSource, "EltonTraits_Model")
}

// MassIsDirect reports whether this row carries a positive, directly measured
// (non-split, non-inferred, non-modeled) body mass.
func (t Traits) MassIsDirect() bool {
	return t.Mass > 0 && !t.MassIsSplitOrInferred() && !t.MassIsModeled()
}

// RawExclusion lists specimen numbers in AVONET_Raw_Data to exclude when
// recomputing a species' linear trait means (decisions.avonetProvenanceAndErrata).
type RawExclusion struct {
	Specimens []string
	Reason    string
}

// Workbook holds the trait rows of each taxonomy, keyed by that taxonomy's
// binomial, plus the BirdLife->eBird name crosswalk.
type Workbook struct {
	EBird    map[string]Traits
	BirdLife map[string]Traits
	BirdTree map[string]Traits

	// FamilyOf gives the eBird-sheet family for a species, used only as a
	// cross-check against ABA's family; ABA is authoritative (product.namesFromAvilist).
	FamilyOf map[string]string

	// OrderOf gives the taxonomic order, which the wingspan model needs: the
	// regression is fitted per order, not per family.
	OrderOf map[string]string

	// EBirdToBirdLife maps a Species2 name to the Species1 names AVONET pairs
	// it with. Needed because the Fox wingspan data is keyed on BirdLife names.
	EBirdToBirdLife map[string][]string

	// EBirdByAvibase and BirdLifeByAvibase map normalized Avibase IDs (uppercase,
	// without "AVIBASE-" prefix) to trait rows with positive Culmen in each sheet,
	// used under -world for 1:1 concept matching (decisions.worldwideSpeciesScope).
	EBirdByAvibase    map[string][]string
	BirdLifeByAvibase map[string][]string
}

// Open reads the sheets BirdView needs. The workbook is 21 MB, so each sheet is
// streamed rather than materialized. When an optional rawExcl map is supplied,
// AVONET_Raw_Data is also streamed to recompute linear trait means for any
// species with audited specimen exclusions (decisions.avonetProvenanceAndErrata).
func Open(path string, rawExcl ...map[string]RawExclusion) (*Workbook, error) {
	f, err := xlsx.Open(path)
	if err != nil {
		return nil, fmt.Errorf("avonet.Open %s: %w", path, err)
	}
	defer f.Close()

	wb := &Workbook{
		EBird:             map[string]Traits{},
		BirdLife:          map[string]Traits{},
		BirdTree:          map[string]Traits{},
		FamilyOf:          map[string]string{},
		OrderOf:           map[string]string{},
		EBirdToBirdLife:   map[string][]string{},
		EBirdByAvibase:    map[string][]string{},
		BirdLifeByAvibase: map[string][]string{},
	}

	if err := wb.readTraits(f, SheetEBird, "Species2", "Family2", "Order2", "Avibase.ID2", wb.EBird, wb.FamilyOf, wb.OrderOf, wb.EBirdByAvibase); err != nil {
		return nil, err
	}
	if err := wb.readTraits(f, SheetBirdLife, "Species1", "Family1", "Order1", "Avibase.ID1", wb.BirdLife, nil, wb.OrderOf, wb.BirdLifeByAvibase); err != nil {
		return nil, err
	}
	if err := wb.readTraits(f, SheetBirdTree, "Species3", "Family3", "Order3", "", wb.BirdTree, nil, wb.OrderOf, nil); err != nil {
		return nil, err
	}
	if err := wb.readCrosswalk(f); err != nil {
		return nil, err
	}
	if len(rawExcl) > 0 && len(rawExcl[0]) > 0 {
		if err := wb.applyRawExclusions(f, rawExcl[0]); err != nil {
			return nil, err
		}
	}
	return wb, nil
}

func (wb *Workbook) readTraits(f *xlsx.File, sheet, spCol, famCol, ordCol, avCol string, into map[string]Traits, fams, ords map[string]string, byAvibase map[string][]string) error {
	rows, err := f.Rows(sheet)
	if err != nil {
		return fmt.Errorf("avonet: sheet %s: %w", sheet, err)
	}
	defer rows.Close()

	var idx map[string]int
	for rows.Next() {
		cells, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("avonet: sheet %s: %w", sheet, err)
		}
		if idx == nil {
			idx = headerIndex(cells)
			for _, want := range []string{spCol, "Beak.Length_Culmen", "Tail.Length", "Wing.Length", "Secondary1", "Mass"} {
				if _, ok := idx[want]; !ok {
					return fmt.Errorf("avonet: sheet %s is missing required column %q", sheet, want)
				}
			}
			continue
		}
		name := strings.TrimSpace(at(cells, idx[spCol]))
		if name == "" {
			continue
		}
		// A categorical column is optional: AVONET's raw-data sheet has
		// none, and a missing one must leave the field empty rather than
		// fail the read.
		cat := func(col string) string {
			i, ok := idx[col]
			if !ok {
				return ""
			}
			v := strings.TrimSpace(at(cells, i))
			if v == "NA" {
				return ""
			}
			return v
		}
		t := Traits{
			Culmen:     num(at(cells, idx["Beak.Length_Culmen"])),
			Tail:       num(at(cells, idx["Tail.Length"])),
			WingChord:  num(at(cells, idx["Wing.Length"])),
			Secondary:  num(at(cells, idx["Secondary1"])),
			Mass:       num(at(cells, idx["Mass"])),
			Habitat:    cat("Habitat"),
			Niche:      cat("Trophic.Niche"),
			Level:      cat("Trophic.Level"),
			MassSource: cat("Mass.Source"),
			Inferred:   strings.EqualFold(cat("Inference"), "YES"),
			TraitsInf:  cat("Traits.inferred"),
			RefSpecies: cat("Reference.species"),
		}
		into[name] = t
		if byAvibase != nil && avCol != "" && t.Culmen > 0 {
			if i, ok := idx[avCol]; ok {
				if av := strings.TrimPrefix(strings.ToUpper(strings.TrimSpace(at(cells, i))), "AVIBASE-"); av != "" {
					byAvibase[av] = append(byAvibase[av], name)
				}
			}
		}
		if fams != nil {
			if i, ok := idx[famCol]; ok {
				fams[name] = strings.TrimSpace(at(cells, i))
			}
		}
		if ords != nil {
			if i, ok := idx[ordCol]; ok {
				if v := strings.TrimSpace(at(cells, i)); v != "" {
					ords[name] = v
				}
			}
		}
	}
	return nil
}

func (wb *Workbook) readCrosswalk(f *xlsx.File) error {
	rows, err := f.Rows(SheetCross)
	if err != nil {
		return fmt.Errorf("avonet: sheet %s: %w", SheetCross, err)
	}
	defer rows.Close()
	var idx map[string]int
	for rows.Next() {
		cells, err := rows.Columns()
		if err != nil {
			return err
		}
		if idx == nil {
			idx = headerIndex(cells)
			continue
		}
		s1 := strings.TrimSpace(at(cells, idx["Species1"]))
		s2 := strings.TrimSpace(at(cells, idx["Species2"]))
		if s1 != "" && s2 != "" {
			wb.EBirdToBirdLife[s2] = append(wb.EBirdToBirdLife[s2], s1)
		}
	}
	return nil
}

func (wb *Workbook) applyRawExclusions(f *xlsx.File, rawExcl map[string]RawExclusion) error {
	rows, err := f.Rows(SheetRaw)
	if err != nil {
		return fmt.Errorf("avonet: sheet %s: %w", SheetRaw, err)
	}
	defer rows.Close()

	exclSet := make(map[string]map[string]bool, len(rawExcl))
	matched := make(map[string]map[string]bool, len(rawExcl))
	type accum struct {
		culmenSum, wingSum, secSum, tailSum float64
		culmenN, wingN, secN, tailN         int
	}
	stats := make(map[string]*accum, len(rawExcl))
	for sp, ex := range rawExcl {
		m := make(map[string]bool, len(ex.Specimens))
		for _, id := range ex.Specimens {
			m[strings.TrimSpace(id)] = true
		}
		exclSet[sp] = m
		matched[sp] = map[string]bool{}
		stats[sp] = &accum{}
	}

	var idx map[string]int
	for rows.Next() {
		cells, err := rows.Columns()
		if err != nil {
			return fmt.Errorf("avonet: sheet %s: %w", SheetRaw, err)
		}
		if idx == nil {
			idx = headerIndex(cells)
			for _, want := range []string{"Species2_eBird", "Specimen.number", "Beak.Length_Culmen", "Wing.Length", "Secondary1", "Tail.Length"} {
				if _, ok := idx[want]; !ok {
					return fmt.Errorf("avonet: sheet %s is missing required column %q", SheetRaw, want)
				}
			}
			continue
		}
		sp := strings.TrimSpace(at(cells, idx["Species2_eBird"]))
		ex, ok := exclSet[sp]
		if !ok {
			continue
		}
		specNo := strings.TrimSpace(at(cells, idx["Specimen.number"]))
		if ex[specNo] {
			matched[sp][specNo] = true
			continue
		}
		a := stats[sp]
		if v := num(at(cells, idx["Beak.Length_Culmen"])); v > 0 {
			a.culmenSum += v
			a.culmenN++
		}
		if v := num(at(cells, idx["Wing.Length"])); v > 0 {
			a.wingSum += v
			a.wingN++
		}
		if v := num(at(cells, idx["Secondary1"])); v > 0 {
			a.secSum += v
			a.secN++
		}
		if v := num(at(cells, idx["Tail.Length"])); v > 0 {
			a.tailSum += v
			a.tailN++
		}
	}

	for sp, ex := range rawExcl {
		for _, id := range ex.Specimens {
			if !matched[sp][strings.TrimSpace(id)] {
				return fmt.Errorf("avonet: raw exclusion %s specimen %q not found in %s", sp, id, SheetRaw)
			}
		}
		a := stats[sp]
		if a.culmenN == 0 || a.wingN == 0 || a.tailN == 0 {
			return fmt.Errorf("avonet: raw exclusion for %s left no usable specimens (culmen=%d wing=%d tail=%d)", sp, a.culmenN, a.wingN, a.tailN)
		}
		t, ok := wb.EBird[sp]
		if !ok {
			return fmt.Errorf("avonet: raw exclusion species %q not found in %s", sp, SheetEBird)
		}
		t.Culmen = a.culmenSum / float64(a.culmenN)
		t.WingChord = a.wingSum / float64(a.wingN)
		if a.secN > 0 {
			t.Secondary = a.secSum / float64(a.secN)
		}
		t.Tail = a.tailSum / float64(a.tailN)
		t.RawNote = ex.Reason
		wb.EBird[sp] = t
	}
	return nil
}

func headerIndex(cells []string) map[string]int {
	m := make(map[string]int, len(cells))
	for i, c := range cells {
		m[strings.TrimSpace(c)] = i
	}
	return m
}

func at(cells []string, i int) string {
	if i < 0 || i >= len(cells) {
		return ""
	}
	return cells[i]
}

func num(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}
