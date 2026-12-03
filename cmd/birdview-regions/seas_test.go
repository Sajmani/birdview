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
	"testing"
)

// TestSeaIndexMatchesAndRespectsHoles asserts that seaIndex finds the right
// Marine Regions polygons (including overlapping claims) and excludes holes.
func TestSeaIndexMatchesAndRespectsHoles(t *testing.T) {
	polys := []seaPoly{
		{
			id:       "MRGID:25281",
			name:     "United States part of the Gulf of Mexico",
			parentID: "MRGID:4288",
			parent:   "Gulf of Mexico",
			minX:     -90, maxX: -85, minY: 25, maxY: 30,
			rings: [][][2]float64{
				{{-90, 25}, {-85, 25}, {-85, 30}, {-90, 30}, {-90, 25}},
				{{-88, 27}, {-87, 27}, {-87, 28}, {-88, 28}, {-88, 27}}, // hole
			},
		},
		{
			id:       "MRGID:26559",
			name:     "High Seas of the Gulf of Mexico",
			parentID: "MRGID:4288",
			parent:   "Gulf of Mexico",
			minX:     -86, maxX: -84, minY: 25, maxY: 27,
			rings: [][][2]float64{
				{{-86, 25}, {-84, 25}, {-84, 27}, {-86, 27}, {-86, 25}},
			},
		},
	}
	idx := newSeaIndex(polys)
	if got := idx.match(26.0, -89.0); len(got) != 1 || polys[got[0]].id != "MRGID:25281" {
		t.Errorf("match(26, -89) = %v, want [0] (MRGID:25281)", got)
	}
	if got := idx.match(27.5, -87.5); len(got) != 0 {
		t.Errorf("match inside hole = %v, want empty", got)
	}
	if got := idx.match(26.0, -85.5); len(got) != 2 {
		t.Errorf("match in overlap = %v, want 2 polygons", got)
	}
	if got := idx.match(10.0, -50.0); len(got) != 0 {
		t.Errorf("match outside = %v, want empty", got)
	}
}
