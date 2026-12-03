# Using BirdView

BirdView draws birds as stick figures to scale, so a hummingbird beside a swan looks as it would in
life. Every setting is in the page address, so you can bookmark or share any view.

---

## The page

Under the title, **Try** offers a few views to start with, and **more ideas** leads to
[Some things to try](#some-things-to-try).

The page opens on the birds of every month, most often recorded first, the first 100 of
them. Every bird shown is drawn to one scale.

Under the header, a heading says what is shown, such as *Showing birds in New York in October*.
Under it, **First**, **All**, **Pinned**, and (once two or more birds are pinned) **Overlay**
choose how the birds are shown, and **Clear pins** unpins every bird.

**Pin** a bird, from its tile or the **find box**, to keep it on the page whatever the settings;
the pinned birds are listed above the box, and they also lead the list of birds, side by side, as a
**Pinned** group before the first tier, while staying in their tiers. To compare only the birds you
choose, pin them and click **Pinned** — or click **Overlay** (for 2–8 pinned birds) to draw their
stick figures on top of one another to one scale. The find box finds birds by English or scientific name, code, family, or order
as you type, listing them once there are 10 or fewer, or offering **Filter list** whenever one or more
birds match (pressing **Enter** does the same) to narrow the main list itself. Where a bird has more than one eBird code,
any of them finds it; the simplest is the one shown. An active text filter combines with every other
setting, leaves pinned birds drawn, and appears beside the box as a removable `Matching “…” ×` chip
so the box stays free to quick-pin another bird without losing your filter. **Reset** clears the text
filter along with the settings while keeping pins; **Clear pins** keeps the text filter.

Under the find box are the settings, then **Reset**. Click a setting to change it. Under them, a
**histogram** has one bar per tier, each linking to its tier, and a line names the order, how
many birds the histogram counts, and how many are drawn, such as *Length distribution of all 1041
birds, showing the first 100*. The histogram counts every bird the settings match, even those not
drawn, so you can jump to any tier; under **Pinned** it counts only the pinned birds. Each tier
heading names the order and the tier, such as **Tail Tier 3**, its range, and how many birds it
holds.

---

## Reading a tile

Each tile starts with the bird's name and its banding and eBird codes; its length, bill, and tail;
its wingspan and wing chord; and how many of the species observations in the selected regions are
of this bird, as *1 in N*. Then comes a stick figure to scale, with a cube for its mass and the mass
beside it, and under it the family and the scientific name. The pin, top right, keeps the bird on
the page; **eBird**, bottom right, opens the species on eBird.

### What the numbers mean

Hover over a number to see what it measures and where it came from.

- **Length:** From the tip of the bill to the tip of the tail.
- **Bill:** From the tip of the bill to where it meets the skull.
- **Tail:** From where the tail leaves the body to the tip of its longest feather.
- **Wingspan:** From the tip of one wing to the tip of the other, across the body, with both wings fully extended.
- **Chord:** One folded wing, from the bend of the wing to its tip.
- **Inner:** The middle of the wingspan, between the bends of the two wings: the body and the inner wings.
  It is worked out as the wingspan less two chords, so it always carries a `~`.
- **Mass:** How much the bird weighs; the cube is the water that weighs the same.
- **Head, neck, and body**, on a bird's own page: The parts of the length between the bill and the tail.
  They are estimated, not measured.

### The figure

The figure is a **top-down view of a bird in flight**, head up. Solid lines are measured; dashed
lines are estimated.

| Part | What it is |
| --- | --- |
| **Bill** | measured, so solid |
| **Head** | estimated from mass, drawn hollow |
| **Neck** | estimated per family, dashed. Herons and pelicans fly with the neck folded, so theirs is an **S** |
| **Body** | estimated from mass, dashed |
| **Tail** | measured, so solid |
| **Wing crossbar** | the wingspan, at the same scale as the bird. The orchid ends are the measured wing chord, ending at the ticks. The emerald middle, **Inner** on the tile, is the wingspan less the two chords; it is dashed when the wingspan is estimated, and its number always carries a `~`, since it is worked out rather than measured. |
| **Cube** | a cube of water that weighs the same as the bird, at the same scale |

Legs are not drawn. **A `~` after a number means it is estimated**, as most lengths are. Hover
over any number to see where it came from: the dataset that measured it, or how it was estimated.

**Click any bird** for its own page: the same tile, larger, naming every part and its measurement,
with the source of each number below it, and a link to the species on **eBird** for photographs,
sounds, and a range map. A part's name is colored like the part: **Bill** amber, **Tail** white,
**Inner** emerald, **Chord** orchid, **Mass** blue. **Wingspan** names the whole crossbar, so it is
not colored, and the modeled head, neck, and body are gray.

---

## The settings

Every setting that can be all starts its choices with **All**, marked when it is chosen.

- **Birds:** **All**, or a kind of bird no single setting picks: **Shorebirds** (the shorebird
  families, on shores and in marshes, which leaves out American Woodcock), **Raptors** (hawks,
  eagles, Osprey, falcons, and vultures), or **Wading birds** (herons, egrets, ibises, spoonbills,
  storks, flamingos, Limpkin, and cranes). A choice fills in Family and Habitat for you and keeps
  your region, months, and order; change either afterwards and Birds reads *custom*.
- **Show:** **First** 100 (type another number), **All** the birds the settings match,
  **Pinned** for only your pins, or **Overlay** (appears at 2+ pins, active for 2–8) to stack
  pinned stick figures to one scale — align by **Wings**, **Bill**, **Tail**, or **Center**, toggle
  horizontal or vertical **Spread**, and select a bird below to highlight and drag it in any
  direction to compare parts directly. **Clear pins** unpins every bird; **Reset**, after the settings, returns every
  setting to its default and keeps the pins.
- **Order by:** **Frequency**, how often a bird is recorded, most often first (see
  [below](#sorting-by-how-often-a-bird-is-recorded)), or **Length**, **Wingspan**, **Mass**,
  **Bill**, or **Tail**, smallest first. Choose the order again to reverse it. A Northern Harrier
  and a Cooper's Hawk sort close together by length and mass, and far apart by wingspan.
- **Month:** **All**, the default, is every month; **Now** is this month, by your device's clock.
  A bird with too few records to tell is shown in every month, and says so.
- **Place:** states, provinces, islands, stretches of open sea, and (where enabled) counties. Type
  part of a name or postal code to find and add places, or open *Browse states, provinces, and
  seas*. A bird is listed in a region when at least 1 in a million of the region's bird records are
  of it. **Here** chooses the region you are in; your browser works it out, so your location never
  reaches the server. Here needs JavaScript.
- **Reporting frequency:** only the birds that are at least 1 in 100, 1 in 1,000, or 1 in 10,000 of the
  species observations in the regions and months you chose. Combined with an order such as
  **Length** or **Wingspan**, it lines up the familiar birds of a place and season by size, so a
  bird you know, a Herring Gull or a Red-tailed Hawk, shows how big the others are. Pinned birds
  stay on the page whatever it is set to.
- **Family:** grouped by taxonomic order, in field-guide sequence.
- **Habitat:** AVONET's habitats, a group to a line: **Shore and sea**, **Fresh water**, **Woods**,
  **Open country**, and towns and farmland. The group's name chooses all its habitats, or clears
  them when all are chosen, and each habitat can be chosen alone. A bird is shown when any of its
  habitats is chosen. At sea, **Sea near shore** is the birds you can see from land, and **Open
  ocean** the ones you mostly need a boat for; a tropicbird, watched at its nesting cliffs and far
  out at sea, is both ([how they are told apart](data.md#open-ocean-or-near-shore)).
- **Diet:** what a bird mostly eats, per species, from **AVONET**.
- For both, BirdView adds values where AVONET's single one hides where a birder sees the bird, and
  marks them as its own; [everything BirdView adds](/added) is listed in one place.
- **Units:** **Imperial**, inches and ounces, or **Metric**, centimeters and grams.
- **Names:** **North American** names, such as Dovekie and Rough-legged Hawk, or **World** names,
  AviList's: Little Auk, Rough-legged Buzzard.

Choosing one option selects only it, choosing more adds them, and choosing a selected option again
removes it. Nothing selected means all. The settings combine.

---

## A link to a bird BirdView no longer draws

Its page names the bird and says why it is not drawn. Try `/species/paspig`.

---

## Sorting by how often a bird is recorded

**Order by → Frequency** sorts by how much of what people record is that bird, most common first,
using the *1 in N* figure on every tile. The tiers are powers of ten: 1 in 10 to 1 in 99, then 1 in
100 to 1 in 999, and so on. Birds with no records in the selected regions come last.

---

## Some things to try

- **[The birds around you now](/#here-and-now).** The birds most often recorded where you are this
  month. Without sharing your location, try
  [New York in October](/?region=USA.33_1&month=Oct).
- **Compare some [tiny birds](/?by=length&pin=winwre3&pin=lucwar&pin=ruckin&pin=bubhum&pin=lesgol&pin=bushti&show=pinned),
  [small birds](/?by=length&pin=leasan&pin=houspa&pin=dowwoo&pin=houfin&pin=barswa&pin=easpho&show=pinned),
  [medium birds](/?by=length&pin=blujay&pin=amekes&pin=calthr&pin=moudov&pin=belkin1&pin=chwwid&show=pinned),
  [large birds](/?by=length&pin=turvul&pin=gbbgul&pin=greegr&pin=cangoo&pin=grecor&pin=rosspo1&show=pinned),
  [huge birds](/?by=length&pin=calcon&pin=amwpel&pin=mutswa&pin=magfri&pin=baleag&pin=bkfalb&show=pinned).**
  Each pins six birds and shows only them, by length.
  - *Tiny:* Winter Wren, Lucy's Warbler, Ruby-crowned Kinglet, Buff-bellied Hummingbird, Lesser
    Goldfinch, and Bushtit, all about 93 to 104 mm long. The hummingbird is the lightest, 4 g,
    against 9 g for the wren and the goldfinch, and its bill, 24 mm, is three times the Bushtit's.
  - *Small:* Least Sandpiper, House Sparrow, Downy Woodpecker, House Finch, Barn Swallow, and
    Eastern Phoebe, all 141 to 158 mm long. The swallow is the lightest, 18 g, yet has the widest
    wings, 325 mm against 234 mm for the finch.
  - *Medium:* Blue Jay, American Kestrel, California Thrasher, Mourning Dove, Belted Kingfisher,
    and Chuck-will's-widow, all 272 to 292 mm long. Their wingspans run from 307 mm for the
    thrasher to 655 mm for the nightjar, and their bills from 15 mm for the nightjar to 59 mm for
    the kingfisher.
  - *Large:* Turkey Vulture, Great Black-backed Gull, Great Egret, Canada Goose, Great Cormorant,
    and Roseate Spoonbill, all 614 to 728 mm long. The vulture, the shortest, has the widest
    wings, 1805 mm, against 1280 mm for the spoonbill, and the goose weighs more than three times
    as much as the egret.
  - *Huge:* California Condor, American White Pelican, Mute Swan, Magnificent Frigatebird, Bald
    Eagle, and Black-footed Albatross, all with wings over two meters. The albatross is the
    shortest, 709 mm, yet spans 2265 mm; the frigatebird weighs about a seventh of the swan.
- **Overlay [four shorebirds](/?by=length&pin=leasan&pin=baisan&pin=whrsan&pin=sander&show=overlay&spread=1&shift=1).**
  Least Sandpiper, Baird's Sandpiper, White-rumped Sandpiper, and Sanderling, overlaid to one
  scale by length with horizontal and vertical spread on. Baird's (176 mm) and White-rumped
  (177 mm) are nearly the same length yet out-span the longer, heavier Sanderling (190 mm, 52 g;
  352 mm wingspan against 380 mm and 370 mm), while Least Sandpiper (141 mm, 23 g, 295 mm
  modeled wingspan) is smaller in every part.
- **See the [open-country hunters](/?habitat=Grassland&habitat=Shrubland&habitat=Desert&habitat=Rock&niche=Vertivore).** Habitat set to Open country
  and Diet to Hunts animals: seventeen hawks, falcons, owls, an eagle, and Northern Shrike, a
  songbird that hunts like a hawk. The Golden Eagle weighs 67 times as much as the shrike, 4.25 kg
  against 63 g, and spans 2056 mm against 327 mm.
- **See all [herons and ducks](/?family=Ardeidae&family=Anatidae&month=all) together.** Similar
  lengths, different builds: herons are nearly all neck and leg, ducks nearly all body.
- **"Big" depends on the measure.** Order every bird by [length](/?by=length&month=all&show=all),
  then [wingspan](/?by=wingspan&month=all&show=all), then [mass](/?by=mass&month=all&show=all).

---

## What BirdView will not tell you

It is a size and proportion tool, not a field guide: no plumage, range maps, behavior, perched
view, or individual variation. For identification, use a field guide. For "wait, is a Merlin really
that small?", use this.

---

## Where the numbers come from

Every bird's page gives the source of each number. If one looks wrong, **Report a data issue** under
either table opens an issue on GitHub with the bird, its values, and the data's versions filled in;
add what is wrong. [How the data is made](data.md) describes each input, and [one diagram](pipeline.md) shows how they become the drawings. Escaped cage, aviary, and
farm birds are [listed separately](/excluded).
