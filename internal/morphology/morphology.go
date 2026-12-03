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

// Package morphology turns AVONET traits into the five diagram segments.
//
// Two of the five are measured; three are modeled. Every modeled value names
// the function that produced it, which is what makes presenting them
// defensible (product.provenancePerMetric, product.neckModelPerFamily, decisions.neckLengthAsMetric).
//
// None of the models below is a published relation validated against real
// birds. They are documented shape functions, and the provenance strings say
// so. Do not quietly promote one to "measured".
//
// Verifies: product.segmentComposition, product.segmentsSumToLength, product.neckModelPerFamily, product.provenancePerMetric.
package morphology

import (
	"fmt"
	"math"
)

// DefaultNeckRatio applies to any family not in NeckRatios: the neck occupies
// this share of the modeled body axis.
const DefaultNeckRatio = 0.18

// NeckRatios is the per-family neck model of product.neckModelPerFamily. It is a drawing parameter
// with no measured basis -- no source measures avian neck length at this
// coverage -- and it is surfaced to the user with this value named, rather than
// hidden (decisions.neckLengthAsMetric).
//
// Families absent here get DefaultNeckRatio. The entries are the ones where
// neck length is the visually defining feature of the family's silhouette.
//
// Two were missing and drew the default until a reader noticed a short-necked
// Limpkin. Aramidae flies neck-extended and is built like a small crane, and
// Pelecanidae was worse: it was listed as a family that FOLDS its neck while
// having no neck to fold, so a pelican drew a 5%-of-length stub tucked into an
// S. view.TestEveryFoldedFamilyHasALongNeck now makes the second class of that
// mistake impossible; the first was caught by eye, and only a review of the
// table against the family list will catch the next one.
var NeckRatios = map[string]float64{
	// Long-necked waders and waterfowl.
	"Ardeidae":          0.85,
	"Ciconiidae":        0.80,
	"Threskiornithidae": 0.75,
	"Gruidae":           0.85,
	"Anhingidae":        0.90,
	"Phalacrocoracidae": 0.55,
	// Gannets and boobies fly the "cigar" silhouette: the neck is genuinely
	// extended ahead of the wings, but less snaky than a cormorant's. Placed
	// between Laridae and Phalacrocoracidae, the two neighbors already here.
	"Sulidae":          0.45,
	"Anatidae":         0.70,
	"Podicipedidae":    0.45,
	"Gaviidae":         0.50,
	"Phoenicopteridae": 0.95,
	"Pelecanidae":      0.75,
	"Aramidae":         0.70,
	// Shorebirds, gulls, and rails: intermediate.
	"Scolopacidae":     0.35,
	"Charadriidae":     0.30,
	"Recurvirostridae": 0.45,
	"Laridae":          0.35,
	// Jaegers and skuas are gulls in build, in the same order, and were
	// taking the default: a 474 mm Pomarine Jaeger drew a 28.4 mm neck where
	// a 474 mm California Gull drew 55.0 mm. That gap was an omission from
	// this table, not a judgment about birds, so this matches Laridae.
	"Stercorariidae": 0.35,
	"Rallidae":       0.35,
	"Burhinidae":     0.35,
	"Haematopodidae": 0.30,
	// Compact: the neck is barely exposed.
	"Strigidae":   0.08,
	"Tytonidae":   0.08,
	"Trochilidae": 0.12,
	"Alcedinidae": 0.10,
	"Picidae":     0.14,
	// Auks are the stubby extreme of Charadriiformes -- "no neck" is the
	// field impression of a murre going past -- which puts them with the
	// kingfishers rather than with their own order's gulls.
	"Alcidae": 0.10,
	// New World vultures soar with the small bare head drawn back against
	// the shoulders, so almost nothing projects. AviList gave them an order
	// of their own (decisions.avilistReplacesAba) and they were among the families never reviewed
	// against this table.
	"Cathartidae": 0.10,

	// Seabirds that fly neck-extended, between the compact group above and
	// the waders at the top.
	//
	// A frigatebird's long slender neck is part of what identifies it in the
	// air, just below the gannet's cigar. An albatross projects its head and
	// neck well ahead of the wings -- more than a shearwater, less than a
	// gannet -- and Procellariidae stays on the default because a shearwater
	// does not.
	"Fregatidae":  0.40,
	"Diomedeidae": 0.30,

	// Arrived with the derived scope (decisions.scopeFromRecurrence).
	//
	// The Emu is the odd one in this whole table: it does not fly, so the
	// flight silhouette every other bird is drawn in is a convention here
	// rather than a posture. Its neck is still the defining half of its
	// outline and is drawn as such.
	"Casuariidae": 0.55,
	// Jacanas are built like rails on long toes; the neck reads as a
	// shorebird's rather than a heron's.
	"Jacanidae": 0.30,

	// Worldwide non-Passeriformes families added under -world (dataset.worldIngestBuildsAllAviList).
	// Ratites, long-necked waders, screamers, bustards, and allies.
	"Struthionidae":    0.90,
	"Rheidae":          0.70,
	"Anseranatidae":    0.70,
	"Otididae":         0.65,
	"Cariamidae":       0.55,
	"Sagittariidae":    0.55,
	"Eurypygidae":      0.55,
	"Balaenicipitidae": 0.50,
	"Anhimidae":        0.45,
	"Psophiidae":       0.45,
	"Heliornithidae":   0.45,
	"Ibidorhynchidae":  0.40,
	"Opisthocomidae":   0.40,
	// Shorebirds, crakes, tinamous, and penguins: moderate neck extension.
	"Dromadidae":     0.35,
	"Scopidae":       0.30,
	"Rostratulidae":  0.30,
	"Sarothruridae":  0.30,
	"Tinamidae":      0.30,
	"Pluvianidae":    0.28,
	"Glareolidae":    0.25,
	"Pluvianellidae": 0.25,
	"Spheniscidae":   0.25,
	// Compact landbirds, swifts, nightbirds, puffbirds, todies, and kiwis.
	"Apterygidae":     0.12,
	"Steatornithidae": 0.12,
	"Hemiprocnidae":   0.12,
	"Podargidae":      0.10,
	"Nyctibiidae":     0.10,
	"Aegothelidae":    0.10,
	"Bucconidae":      0.10,
	"Todidae":         0.10,
}

// NeckDefaultReviewed names the families looked at and left on
// DefaultNeckRatio, so "not in NeckRatios" stops meaning two different things
// at once: considered and found unremarkable, or never considered.
//
// This exists because the table's own comment admitted the gap and could only
// hope someone would close it -- "only a review of the table against the full
// family list will catch the next one". TestEveryFamilyHasBeenReviewed turns
// that hope into a build failure: a family in neither map fails, so the next
// one AviList adds has to be looked at rather than quietly drawing 0.18.
//
// **Passeriformes is exempt as an order**, and that is not laziness. All 43
// of its families here are small compact songbirds with no exposed neck, the
// default is a short stub, and writing the same sentence 43 times would bury
// the families where the question is live. The exemption is the claim being
// made: a new passerine family needs no review, a new family in any other
// order does.
//
// Verifies: product.neckModelPerFamily.
var NeckDefaultReviewed = map[string]string{
	// Landbirds with no exposed neck to speak of. The default is a short
	// stub, which is what these are.
	"Accipitridae":   "head projects modestly in flight; the default is right",
	"Pandionidae":    "built as an Accipitridae for this purpose",
	"Falconidae":     "compact; the head barely clears the shoulders",
	"Apodidae":       "no exposed neck at all",
	"Caprimulgidae":  "no exposed neck at all",
	"Columbidae":     "compact",
	"Cuculidae":      "compact",
	"Psittacidae":    "compact",
	"Psittaculidae":  "compact",
	"Pteroclidae":    "compact",
	"Trogonidae":     "compact",
	"Cracidae":       "gamebird; short neck, and the tail carries the silhouette",
	"Odontophoridae": "gamebird; short neck",
	"Phasianidae":    "gamebird; short neck",
	"Phaethontidae":  "moderate, between a gull and a shearwater; the tail streamers identify it, not the neck",
	"Procellariidae": "shearwaters and petrels fly head-close; unlike the albatrosses",
	"Hydrobatidae":   "too small for a neck to read at any scale this project draws",
	// Also arrived with the derived scope (decisions.scopeFromRecurrence).
	"Cacatuidae":   "compact, as the other parrots are",
	"Numididae":    "gamebird; short neck, as Phasianidae",
	"Ramphastidae": "compact; the bill carries the silhouette, not the neck",
	"Oceanitidae":  "too small for a neck to read at any scale this project draws",

	// Worldwide non-Passeriformes families added under -world (dataset.worldIngestBuildsAllAviList).
	"Megapodiidae":      "gamebird; short neck, as Phasianidae",
	"Mesitornithidae":   "compact forest-floor bird; default short neck fits",
	"Musophagidae":      "short neck; crest and long tail carry the silhouette",
	"Rhynochetidae":     "moderate neck; distinct crest, less extended than sunbittern or cranes",
	"Turnicidae":        "compact buttonquail; short neck like small gamebirds",
	"Chionidae":         "stocky sheathbill; compact gull-like neck",
	"Thinocoridae":      "compact seedsnipe; short neck like sandgrouse",
	"Pedionomidae":      "short neck on the slender-billed Plains-wanderer",
	"Coliidae":          "compact body; long graduated tail defines the outline",
	"Leptosomidae":      "stocky cuckoo-roller; default neck fits",
	"Upupidae":          "compact body; decurved bill and crest carry the silhouette",
	"Phoeniculidae":     "slender body with long tail; moderate default neck fits",
	"Bucerotidae":       "hornbills fly with a moderate extended neck (~0.18); bill and casque carry the silhouette",
	"Coraciidae":        "stocky roller; compact neck in flight",
	"Brachypteraciidae": "stocky ground roller; compact neck",
	"Meropidae":         "slender bee-eater; compact neck, bill and tail define flight silhouette",
	"Momotidae":         "compact motmot; tail racquets carry the outline",
	"Galbulidae":        "compact jacamar; needle bill and long tail carry the outline",
	"Capitonidae":       "compact New World barbet; large head and bill",
	"Semnornithidae":    "compact toucan-barbet; stout bill and compact neck",
	"Lybiidae":          "compact African barbet; stout bill and compact neck",
	"Megalaimidae":      "compact Asian barbet; stout bill and compact neck",
	"Indicatoridae":     "compact honeyguide; unremarkable neck",
	"Strigopidae":       "stocky New Zealand parrot; compact neck as Psittacidae",
}

// NeckRatio returns the ratio for a family and whether it was explicitly
// listed. The caller needs the second value so the provenance string can say
// whether a family-specific model or the default was applied.
func NeckRatio(family string) (float64, bool) {
	r, ok := NeckRatios[family]
	if !ok {
		return DefaultNeckRatio, false
	}
	return r, true
}

// HeadLength models the cranium from body mass, isometrically: a linear
// dimension scales as the cube root of mass.
//
// Modeled, and unvalidated -- no source measures avian head length, so the
// coefficient is chosen to put a 20 g passerine at roughly 20 mm and is a shape
// function rather than a fit.
//
// It replaces a model based on bill depth, `max(12 mm, depth x 1.65)`, which
// failed in a way worth remembering: the floor bound for 442 of 841 species and
// 86% of birds under 200 mm, so most of the dataset shared one constant head
// that varied with nothing and consumed a fixed share of every small bird's
// length. Bill depth is in any case a poor predictor of skull length -- unfloored
// it gave a sandpiper a 7 mm head.
//
// There is deliberately no floor. A 2.5 g hummingbird lands near 10 mm, which is
// about right, so a floor would only hide a bad coefficient.
//
// A review row's factor draws the head that much smaller or larger (product.craniumFromMass).
func HeadLength(massG float64, family, genus string, rv Review) (float64, string) {
	m := math.Max(massG, 1.0)
	v := headCoefficient * math.Cbrt(m)
	if f, source := rv.HeadFactorFor(family, genus); f != 1 {
		return v * f, fmt.Sprintf("cranium modeled as %.1f x mass^(1/3) x %.2f, %s (isometric, unvalidated)",
			headCoefficient, f, source)
	}
	return v, fmt.Sprintf("cranium modeled as %.1f x mass^(1/3) (isometric, unvalidated)",
		headCoefficient)
}

// headCoefficient sets the cranium scale. See HeadLength.
const headCoefficient = 7.5

// BodyLength models the trunk from body mass by an allometric relation.
//
// Modeled. Mass is the only whole-animal measurement AVONET carries, which is
// why the trunk is derived from it rather than from a linear trait.
//
// The exponent is NOT a free parameter. It is calibrated against measured
// skeletons and must stay inside the interval product.trunkFromMass names; see trunkExponent.
//
// Verifies: product.trunkFromMass.
func BodyLength(massG float64) (float64, string) {
	m := math.Max(massG, 1.0)
	v := trunkCoefficient * math.Pow(m, trunkExponent)
	return v, fmt.Sprintf("trunk modeled as %g x mass^%g (allometric, calibrated against skeletal data)",
		trunkCoefficient, trunkExponent)
}

// BodyLengthFor is BodyLength times the review's body factor for the bird's genus or family, where
// one is set (product.trunkFromMass, decisions.allModeledProportionsReviewed).
func BodyLengthFor(massG float64, family, genus string, rv Review) (float64, string) {
	v, model := BodyLength(massG)
	if f, source := rv.BodyFactorFor(family, genus); f != 1 {
		return v * f, fmt.Sprintf("%s x %.2f, %s", model, f, source)
	}
	return v, model
}

// trunkExponent is how fast the trunk grows with mass.
//
// It replaces an invented 0.31 that was too shallow, understating the large end
// of the ABA scope by about 1.65x (decisions.trunkExponentCalibrated). Three independent measurements of
// how a linear dimension scales with mass agree far above it: measured wingspan
// 0.368 (n=301, Fox), neck length 0.380 and total leg length 0.364 (n=103,
// Bohmer et al. 2019). 0.37 is the round value nearest the mean of the two that
// carry no aerodynamic confound.
//
// The distinction that makes this evidence usable: SINGLE bones scale near
// isometry -- femur 0.325, central cervical vertebra 0.314 -- while CHAINS of
// them scale higher. A trunk is a chain. This is also why the cranium of product.craniumFromMass
// keeps its cube root and was deliberately left alone.
//
// product.trunkFromMass requires this to lie in [0.338, 0.401]. Do not retune it by eye; that
// is what produced the value it replaced.
const trunkExponent = 0.37

// trunkCoefficient follows from trunkExponent and is not independently chosen.
//
// It is set so the model is unchanged at anchorMassG, which keeps the
// recalibration a change of proportion across the size range rather than a
// change of overall scale: the median bird is drawn as it was, small birds a
// little shorter, large birds substantially longer.
//
// Derivation: 18.0 * 63.4^0.31 / 63.4^0.37 = 14.0329. Carried to four decimals
// because dataset.trunkScalesLikeSkeletons checks the anchor to 0.01 mm and 14.03 misses it by 0.013.
const trunkCoefficient = 14.0329

// anchorMassG is the mass at which the recalibration of decisions.trunkExponentCalibrated is a no-op: the
// median of the 841 ABA species when the exponent was calibrated.
//
// It is a FIXED CONSTANT, deliberately not recomputed from the dataset at build
// time. If scope changes the median moves, and the whole drawing must not move
// with it silently -- re-anchoring is a decision, and product.trunkFromMass says it has to be
// recorded as one.
const anchorMassG = 63.4

// NeckLength models the exposed neck as a share of the trunk.
//
// Modeled. The returned description names the family and the exact ratio, as
// product.neckModelPerFamily requires -- a model string naming a function but not its value would
// tell the reader nothing they could check.
func NeckLength(bodyMm float64, family, genus string, rv Review) (float64, string) {
	ratio, source := rv.NeckRatioFor(family, genus)
	return bodyMm * ratio, fmt.Sprintf("neck modeled as %.2f x trunk (%s)", ratio, source)
}

// Round1 rounds to 0.1 mm, the resolution BirdView presents.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }

// BalanceToSum adjusts body so the five rounded segments sum exactly to the
// rounded total, which product.segmentsSumToLength requires and app.segmentsSumExactly asserts without tolerance.
//
// Rounding each segment independently leaves the sum up to 0.2 mm adrift; an
// earlier design did exactly that and broke the stated invariant for 27.6% of
// its species. Body absorbs the residue because it is the largest modeled
// segment, so the adjustment is proportionally smallest there.
func BalanceToSum(bill, head, neck, body, tail float64) (b, h, n, bo, t, total float64) {
	total = Round1(bill + head + neck + body + tail)
	b, h, n, t = Round1(bill), Round1(head), Round1(neck), Round1(tail)
	bo = Round1(total - b - h - n - t)
	return
}
