package product

# Ordering and sectioning

## oneSelectedMetric

**One primary metric, user-selected**

Subject: `ordering.metric`

Value: `length | wingspan | mass | bill | tail | compactness | frequency | taxonomy`

Goals: [goals.sizeIntuition](../../../goals/goals.md#sizeintuition), [goals.shapeNotOnlySize](../../../goals/goals.md#shapenotonlysize), [goals.flexibleComparison](../../../goals/goals.md#flexiblecomparison)

The user chooses whether the dataset is ordered by total length, wingspan, body mass, bill length,
tail length, passerine compactness ([decisions.passerineCompactnessMetric](../../decisions/decisions.md#passerinecompactnessmetric)), how often the bird is recorded ([orderByFrequency](presentation.md#orderbyfrequency), [decisions.frequencyMetric](../../decisions/decisions.md#frequencymetric)), or taxonomic sequence ([decisions.orderByTaxonomy](../../decisions/decisions.md#orderbytaxonomy)).

**Bill and tail are absolute lengths, not proportions.** They are measured for every species; a
ratio to total length would put modeled values under every ratio, since three of total length's
segments are modeled from mass. Compactness avoids `TotalLength` and combines `Mass^(1/3)/Tail.Length`
and `Mass^(1/3)/Wing.Length` strictly from AVONET inputs within `Passeriformes`
([decisions.passerineCompactnessMetric](../../decisions/decisions.md#passerinecompactnessmetric)).

## ascendingOrder

**Ascending order**

Goals: [goals.sizeIntuition](../../../goals/goals.md#sizeintuition)

Species are sorted ascending by the selected metric unless the reader reverses it, **and the page says which way that
runs**: *smallest first* under length, wingspan, mass, bill, and tail, *most often recorded
first* under Frequency, *most compact first* under Compactness ([decisions.passerineCompactnessMetric](../../decisions/decisions.md#passerinecompactnessmetric)), and *taxonomic order* under Taxonomy. On the home page each order's choice says so in its tooltip, the chosen
order's summary carries an arrow, and choosing the chosen order again reverses it
([nextView](presentation.md#nextview)).

The direction is stated for every metric, not only the one that departs: Frequency ascends a
reciprocal — *1 in N* rises as the bird gets scarcer — so a reader who has learned "smallest
first" elsewhere would otherwise read it as a defect. See
[decisions.frequencyMetric](../../decisions/decisions.md#frequencymetric) for why renaming it was declined.

## sectionBreakRule

**Sections break at N% above the section minimum**

Subject: `sectioning.rule`

Goals: [goals.sizeIntuition](../../../goals/goals.md#sizeintuition), [goals.flexibleComparison](../../../goals/goals.md#flexiblecomparison)

Under the five size metrics (`length`, `wingspan`, `mass`, `bill`, `tail`), a new section begins at the first species more than N% larger than
the **minimum** species of the previous section.

Frequency is banded by decade instead
([orderByFrequency](presentation.md#orderbyfrequency), [decisions.frequencyMetric](../../decisions/decisions.md#frequencymetric)): this rule would give it 128 sections, and its
bands would move whenever the region filter did. Compactness is banded in fixed `0.5 SD` score steps
within `Passeriformes`, with non-passerines grouped into one final tier
([decisions.passerineCompactnessMetric](../../decisions/decisions.md#passerinecompactnessmetric)). Taxonomy sections by family ([decisions.orderByTaxonomy](../../decisions/decisions.md#orderbytaxonomy)).

Rationale: bird size follows a power law, so fixed-width bins crowd small birds and isolate large
ones. A ratio rule gives sections of comparable visual span at every scale. On the home page the
sections are its tiers ([nextView](presentation.md#nextview)).

## sectionThresholdDefault

**N defaults to 10 and is adjustable**

Subject: `sectioning.step_percent`

Value: `10`

Goals: [goals.flexibleComparison](../../../goals/goals.md#flexiblecomparison)

The section step N defaults to 10%: a tier holds the birds up to 10% larger than its smallest
(Sameer, 2026-10-27, as the most intuitive step; it was 15%). The address may set another, `step=` from 2 to 100; the home
page offers no control for it.

**Under Frequency the same parameter selects a band width in orders of magnitude**, `step=10` or
`step=100` ([orderByFrequency](presentation.md#orderbyfrequency)). Percentages would misdescribe it: one decade is +900%.

## sectionHeadersStateRange

**Section headers state range and count**

Goals: [goals.sizeIntuition](../../../goals/goals.md#sizeintuition)

Each tier shows its range in the currently selected metric and the number of birds in it, under
a heading that names the ordering as Order by does and the tier's number: *Tail Tier 1* when
ordering by Tail, or *Compactness Tier 1* when ordering by Compactness. The count follows the range directly, as *N birds*, in the style of the count
line at the top of the home page.

**The range is the tier's own birds**, smallest to largest (or lowest to highest z-score within each Compactness band; non-passerines carry a note instead of a range); a tier of one bird states one value.
Tiers do not abut, and the stretch between them can be wide. So every heading on a page carries
the same number of decimals, the fewest — up to three more than usual — that keep every stated
value apart, within a heading and from its neighbors, and a gap between tiers shows as a gap
between the numbers.

Rounding heading by heading made adjacent ranges read as overlapping ("0.2 in – 0.3 in", "0.3 in
– 0.4 in"); running each range on to the next tier's start overstated it.

Rationale: the heading is what tells the reader where one tier ends and the next begins, and how
far apart they are.

## tierHistogram

**A histogram shows how many species each tier holds**

Subject: `sectioning.histogram`

Goals: [goals.localRelevance](../../../goals/goals.md#localrelevance)

Above the birds, a histogram has one bar per tier, in tier order, each as tall as its
tier's species count against the largest tier's, and each linking to its tier. A bar's label names
the tier as its heading does, its range, and its count: *Bill Tier 4: 0.35 in – 0.41 in, 72
species*. It follows the current ordering and filters, so it is the shape of the view on screen.

Every size tier is the same 10% step, so the bars are a histogram of size on a log scale, and **a
stretch with no birds shows as empty space**: one empty bucket for each whole step between where a
tier's step ends and the next tier begins, so tiers far apart do not stand side by side as if they
abutted. Under Compactness, empty `0.5 SD` bands between passerine tiers likewise show as empty space
(none before the non-passerine tier). Frequency's bands are fixed decades and need none. Under Taxonomy,
a filterable Jump to family selector replaces the histogram ([decisions.orderByTaxonomy](../../decisions/decisions.md#orderbytaxonomy)).
