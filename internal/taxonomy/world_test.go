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

import "testing"

func TestWorldTaxonomyMappings(t *testing.T) {
	for in, want := range map[string]string{
		"Corvus cornix":                "corvus corone",
		"Vireo swainsoni":              "vireo gilvus",
		"Porphyrio melanotus":          "porphyrio porphyrio",
		"Ramphocelus bresilius":        "ramphocelus bresilia",
		"Psitteuteles pusillus":        "parvipsitta pusilla",
		"Poospizopsis hypochondria":    "poospizopsis hypocondria",
		"Numenius phaeopus":            "numenius phaeopus",
		"Numenius phaeopus variegatus": "numenius phaeopus",
		"Gygis alba":                   "gygis alba",
		"Saxicola stejnegeri":          "saxicola maurus",
		"Dryobates villosus harrisi":   "leuconotopicus villosus",
	} {
		if got := WorldOccurrence(in); got != want {
			t.Errorf("WorldOccurrence(%q) = %q, want %q", in, got, want)
		}
	}

	if old, ok := AviListRenamedFor("Ramphocelus bresilia", true); !ok || old != "Ramphocelus bresilius" {
		t.Errorf("AviListRenamedFor(Ramphocelus bresilia, true) = (%q, %v)", old, ok)
	}
	if _, ok := AviListRenamedFor("Ramphocelus bresilia", false); ok {
		t.Error("AviListRenamedFor(Ramphocelus bresilia, false) leaked world rename into NA")
	}

	if got := CountedIntoFor("Corvus corone", true); len(got) != 1 || got[0].Published != "Corvus cornix" {
		t.Errorf("CountedIntoFor(Corvus corone, true) = %+v, want Corvus cornix", got)
	}
	if got := CountedIntoFor("Numenius hudsonicus", true); len(got) != 0 {
		t.Errorf("CountedIntoFor(Numenius hudsonicus, true) = %+v, want empty under -world", got)
	}
	if got := CountedIntoFor("Numenius hudsonicus", false); len(got) != 1 || got[0].Published != "Numenius phaeopus" {
		t.Errorf("CountedIntoFor(Numenius hudsonicus, false) = %+v, want Numenius phaeopus in NA", got)
	}

	for _, sci := range []string{"Numenius phaeopus", "Gygis candida", "Setophaga petechia"} {
		if _, _, _, ok := SharedWithFor(sci, true); ok {
			t.Errorf("SharedWithFor(%s, true) = true, want false under -world", sci)
		}
	}
	if other, src, _, ok := SharedWithFor("Setophaga petechia", false); !ok || other != "Setophaga aestiva" || src != "Setophaga petechia" {
		t.Errorf("SharedWithFor(Setophaga petechia, false) = (%q, %q, %v)", other, src, ok)
	}
}
