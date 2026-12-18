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

package avonet

import "testing"

// Verifies: dataset.passerineCompactnessComputed
func TestNumMissingAndNonPositiveHandling(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"", 0},
		{"   ", 0},
		{"NA", 0},
		{"NaN", 0},
		{"0", 0},
		{"-12.3", 0},
		{"18.5", 18.5},
		{" 42.25 ", 42.25},
	}
	for _, tc := range cases {
		if got := num(tc.in); got != tc.want {
			t.Errorf("num(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

// Verifies: dataset.passerineCompactnessComputed
func TestAVONET2PasseriformesColumnsAndMissingValues(t *testing.T) {
	wb, err := Open("../../third_party/avonet/AVONET Supplementary dataset 1.xlsx")
	if err != nil {
		t.Fatalf("avonet.Open: %v", err)
	}
	if len(wb.EBird) < 10000 {
		t.Fatalf("AVONET2_eBird rows = %d, want >= 10000", len(wb.EBird))
	}
	passerines := 0
	for sp, tr := range wb.EBird {
		if wb.OrderOf[sp] != "Passeriformes" {
			continue
		}
		passerines++
		if tr.Mass <= 0 || tr.Tail <= 0 || tr.WingChord <= 0 || tr.Culmen <= 0 {
			t.Errorf("%s (Passeriformes) has non-positive trait: %+v", sp, tr)
		}
	}
	if passerines < 6000 {
		t.Errorf("AVONET2_eBird Passeriformes = %d, want >= 6000", passerines)
	}
}
