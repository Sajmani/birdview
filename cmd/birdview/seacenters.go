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

// seaCenters holds one representative ocean [lon, lat] coordinate per IHO Sea
// Area (101 points; no polygon geometry) for plotting sea occurrences on the
// species page Equal Earth range map (decisions.speciesPageRegionListAndMap).
var seaCenters = map[string][2]float64{
	"MRGID:1904": {70.0, -23.3},   // Indian Ocean
	"MRGID:1906": {0.0, 82.0},     // Arctic Ocean
	"MRGID:1907": {0.0, -64.0},    // Southern Ocean
	"MRGID:1908": {-155.0, 26.0},  // North Pacific Ocean
	"MRGID:1910": {-135.0, -25.0}, // South Pacific Ocean
	"MRGID:1912": {-43.7, 32.0},   // North Atlantic Ocean
	"MRGID:1914": {-29.3, -25.5},  // South Atlantic Ocean
	"MRGID:2350": {3.1, 56.1},     // North Sea
	"MRGID:2351": {-6.3, 50.6},    // Celtic Sea
	"MRGID:2353": {5.1, 67.3},     // Norwegian Sea
	"MRGID:2356": {-13.9, 74.8},   // Greenland Sea
	"MRGID:2357": {-4.6, 53.7},    // Irish Sea and St. George's Channel
	"MRGID:2359": {-3.0, 45.6},    // Bay of Biscay
	"MRGID:2374": {10.9, 56.0},    // Kattegat
	"MRGID:2379": {10.1, 58.6},    // Skagerrak
	"MRGID:2389": {-2.2, 49.8},    // English Channel
	"MRGID:2401": {17.5, 56.7},    // Baltic Sea
	"MRGID:2402": {21.4, 62.9},    // Gulf of Bothnia
	"MRGID:2407": {30.9, 61.0},    // Gulf of Finland
	"MRGID:2409": {23.5, 58.0},    // Gulf of Riga
	"MRGID:3141": {-3.7, 51.5},    // Bristol Channel
	"MRGID:3314": {14.9, 43.7},    // Adriatic Sea
	"MRGID:3315": {25.4, 38.0},    // Aegean Sea
	"MRGID:3319": {33.8, 43.6},    // Black Sea
	"MRGID:3320": {37.2, 46.3},    // Sea of Azov
	"MRGID:3322": {1.2, 40.4},     // Balearic (Iberian Sea)
	"MRGID:3324": {-3.7, 35.8},    // Alboran Sea
	"MRGID:3346": {-5.5, 36.0},    // Strait of Gibraltar
	"MRGID:3351": {19.0, 38.6},    // Ionian Sea
	"MRGID:3363": {8.9, 43.8},     // Ligurian Sea
	"MRGID:3369": {28.1, 40.6},    // Sea of Marmara
	"MRGID:3386": {11.9, 40.5},    // Tyrrhenian Sea
	"MRGID:4244": {153.0, 70.9},   // East Siberian Sea
	"MRGID:4245": {121.5, 71.7},   // Laptev Sea
	"MRGID:4246": {80.0, 71.4},    // Kara Sea
	"MRGID:4247": {44.1, 72.0},    // Barentsz Sea
	"MRGID:4248": {38.3, 65.2},    // White Sea
	"MRGID:4250": {-57.8, 64.8},   // Davis Strait
	"MRGID:4251": {-71.5, 62.3},   // Hudson Strait
	"MRGID:4252": {-84.8, 59.8},   // Hudson Bay
	"MRGID:4253": {-66.0, 75.0},   // Baffin Bay
	"MRGID:4254": {-49.3, 82.7},   // Lincoln Sea
	"MRGID:4256": {-137.9, 69.8},  // Beaufort Sea
	"MRGID:4257": {-176.6, 68.3},  // Chukchi Sea
	"MRGID:4261": {41.2, -18.0},   // Mozambique Channel
	"MRGID:4262": {33.2, 28.6},    // Gulf of Suez
	"MRGID:4263": {34.8, 29.1},    // Gulf of Aqaba
	"MRGID:4264": {39.1, 20.4},    // Red Sea
	"MRGID:4265": {46.8, 12.4},    // Gulf of Aden
	"MRGID:4266": {50.6, 28.0},    // Persian Gulf
	"MRGID:4267": {58.7, 24.6},    // Gulf of Oman
	"MRGID:4268": {64.6, 15.8},    // Arabian Sea
	"MRGID:4269": {75.6, 8.2},     // Laccadive Sea
	"MRGID:4273": {87.7, 15.8},    // Bay of Bengal
	"MRGID:4274": {96.4, 11.7},    // Andaman or Burma Sea
	"MRGID:4275": {100.0, 4.0},    // Malacca Strait
	"MRGID:4276": {133.7, -36.3},  // Great Australian Bight
	"MRGID:4279": {4.4, 39.2},     // Mediterranean Sea - Western Basin
	"MRGID:4280": {23.7, 34.0},    // Mediterranean Sea - Eastern Basin
	"MRGID:4283": {-6.2, 56.6},    // Inner Seas off the West Coast of Scotland
	"MRGID:4286": {3.6, 3.7},      // Gulf of Guinea
	"MRGID:4287": {-74.4, 14.5},   // Caribbean Sea
	"MRGID:4288": {-90.9, 25.5},   // Gulf of Mexico
	"MRGID:4289": {-66.3, 45.2},   // Bay of Fundy
	"MRGID:4290": {-62.0, 48.3},   // Gulf of St. Lawrence
	"MRGID:4291": {-54.6, 55.2},   // Labrador Sea
	"MRGID:4300": {133.4, 20.4},   // Philippine Sea
	"MRGID:4302": {125.5, 29.5},   // Eastern China Sea
	"MRGID:4303": {123.1, 37.7},   // Yellow Sea
	"MRGID:4306": {133.2, 34.2},   // Seto Naikai or Inland Sea
	"MRGID:4307": {133.2, 39.2},   // Japan Sea
	"MRGID:4309": {149.0, 55.1},   // Sea of Okhotsk
	"MRGID:4310": {-175.8, 60.1},  // Bering Sea
	"MRGID:4312": {-150.9, 58.9},  // Gulf of Alaska
	"MRGID:4313": {-129.5, 53.6},  // The Coastal Waters of Southeast Alaska and British Columbia
	"MRGID:4314": {-110.7, 26.9},  // Gulf of California
	"MRGID:4325": {-58.1, -32.7},  // Rio de La Plata
	"MRGID:4332": {112.7, 13.2},   // South China Sea
	"MRGID:4334": {102.0, 10.3},   // Gulf of Thailand
	"MRGID:4336": {104.0, 1.3},    // Singapore Strait
	"MRGID:4338": {110.9, -4.9},   // Java Sea
	"MRGID:4339": {117.9, -1.6},   // Makassar Strait
	"MRGID:4340": {115.8, -8.5},   // Bali Sea
	"MRGID:4341": {119.6, -7.9},   // Flores Sea
	"MRGID:4343": {121.8, -9.0},   // Savu Sea
	"MRGID:4344": {127.7, -11.8},  // Timor Sea
	"MRGID:4347": {137.1, -10.2},  // Arafura Sea
	"MRGID:4349": {125.7, -4.8},   // Banda Sea
	"MRGID:4350": {120.9, -3.8},   // Gulf of Boni
	"MRGID:4351": {132.0, -2.3},   // Ceram Sea
	"MRGID:4353": {128.7, 0.2},    // Halmahera Sea
	"MRGID:4354": {126.5, 0.1},    // Molukka Sea
	"MRGID:4355": {121.8, -0.3},   // Gulf of Tomini
	"MRGID:4358": {120.1, 9.3},    // Sulu Sea
	"MRGID:4359": {120.1, 4.4},    // Celebes Sea
	"MRGID:4360": {147.7, -3.8},   // Bismarck Sea
	"MRGID:4361": {153.6, -8.5},   // Solomon Sea
	"MRGID:4364": {153.6, -17.3},  // Coral Sea
	"MRGID:4365": {160.8, -39.3},  // Tasman Sea
	"MRGID:4366": {146.7, -39.4},  // Bass Strait
	"MRGID:5698": {-91.7, 69.8},   // The Northwestern Passages
}
