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

Under the find box are the settings, then **Reset**, and **Random** (which jumps to a random matching bird's page). Click a setting to change it. Under them, a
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
- **Compactness**, for passerines (order Passeriformes): A structural compactness proxy for passerines combining mass relative to tail and wing chord, not plumage fluffiness.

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
  setting to its default and keeps the pins; **Random** jumps to a random matching bird's detail page.
- **Order by:** **Frequency**, how often a bird is recorded, most often first (see
  [below](#sorting-by-how-often-a-bird-is-recorded)), or **Length**, **Wingspan**, **Mass**,
  **Bill**, or **Tail**, smallest first, **Taxonomy**, in AviList order, or **Compactness** for
  passerines, most compact first. Choose the order again to reverse it. A Northern Harrier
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
- **Compare some [tiny birds](/?by=length&pin=rthhum&pin=winwre3&pin=goldcr1&pin=lesgol&pin=zebfin2&pin=bushti&show=pinned),
  [small birds](/?by=length&pin=eurrob1&pin=leasan&pin=elfowl&pin=houspa&pin=barswa&pin=comkin1&show=pinned),
  [medium birds](/?by=length&pin=eurnig1&pin=hoopoe&pin=blujay&pin=amekes&pin=moudov&pin=atlpuf&show=pinned),
  [large birds](/?by=length&pin=nibkiw1&pin=toctou1&pin=turvul&pin=gbbgul&pin=greegr&pin=cangoo&show=pinned),
  [huge birds](/?by=length&pin=magfri&pin=royalb3&pin=calcon&pin=mutswa&pin=secret2&pin=emppen1&show=pinned).**
  Each pins six birds from six different families and shows only them, by length.
  - *Tiny:* Ruby-throated Hummingbird, Winter Wren, Goldcrest, Lesser Goldfinch, Zebra Finch,
    and Bushtit, all 80 to 104 mm long. The hummingbird is the lightest (3.1 g) with the longest
    bill (21 mm against the Bushtit's 8 mm), while the Zebra Finch is nearly four times as heavy
    (12 g).
  - *Small:* European Robin, Least Sandpiper, Elf Owl, House Sparrow, Barn Swallow, and Common
    Kingfisher, all tightly packed between 138 and 153 mm. The Elf Owl spans 373 mm and weighs
    41 g (more than twice the robin or swallow), while the kingfisher's 42 mm dagger bill is more
    than three times the swallow's.
  - *Medium:* Eurasian Nightjar, Common Hoopoe, Blue Jay, American Kestrel, Mourning Dove, and
    Atlantic Puffin, 256 to 324 mm long. The nightjar and hoopoe both weigh 67 g yet have opposite
    bills (19 mm vs. 56 mm), while the puffin weighs 593 g — nearly nine times as much.
  - *Large:* North Island Brown Kiwi, Toco Toucan, Turkey Vulture, Great Black-backed Gull, Great
    Egret, and Canada Goose, 516 to 728 mm long. The flightless kiwi (0 mm wingspan, 141 mm bill,
    2.3 kg) and Toco Toucan (181 mm bill, 748 mm span, 618 g) sit beside the soaring Turkey
    Vulture (1,804 mm span) and the 2.8 kg Canada Goose.
  - *Huge:* Magnificent Frigatebird, Northern Royal Albatross, California Condor, Mute Swan,
    Secretarybird, and Emperor Penguin, 941 to 1,283 mm long. The albatross spans 3,205 mm while
    the flightless Emperor Penguin has 574 mm flippers yet weighs 33.6 kg — 22 times as much as
    the frigatebird (1.5 kg) and more than three times the swan (10.7 kg).
- **Overlay [four shorebirds](/?by=wingspan&pin=leasan&pin=baisan&pin=whrsan&pin=sander&show=overlay&vspread=1).**
  Least Sandpiper, Baird's Sandpiper, White-rumped Sandpiper, and Sanderling, overlaid to one
  scale by wingspan with vertical shift on. Baird's (176 mm) and White-rumped
  (177 mm) are nearly the same length yet out-span the longer, heavier Sanderling (190 mm, 52 g;
  352 mm wingspan against 380 mm and 370 mm), while Least Sandpiper (141 mm, 23 g, 295 mm
  modeled wingspan) is smaller in every part.
- **Overlay global extremes:**
  - **[Three hummingbirds](/?by=length&hspread=1&pin=beehum1&pin=rthhum&pin=giahum1&show=overlay&vspread=1):**
    Bee Hummingbird (60 mm, 2.2 g), Ruby-throated Hummingbird (80 mm, 3.1 g), and Giant
    Hummingbird (200 mm, 20.2 g, 303 mm measured wingspan). The giant is more than three times as
    long and nine times as heavy as the bee.
  - **[Four giant soarers](/?by=wingspan&hspread=1&pin=royalb3&pin=calcon&pin=andcon1&pin=baleag&show=overlay&vspread=1):**
    Northern Royal Albatross (3,205 mm measured wingspan, 8.9 kg), California Condor (2,800 mm,
    8.4 kg), Andean Condor (2,530 mm, 11.2 kg), and Bald Eagle (2,059 mm modeled wingspan,
    4.7 kg).
- **Explore a country, province, or county.** Open **Place** to search across countries,
  states/provinces, seas, and (in the US and Canada) individual counties — or click the dropdown
  arrow on any selected Place chip to drill into its subregions. Try
  [Costa Rica](/?region=CRI) (847 species), [Kenya](/?region=KEN) (1,035 species),
  [Japan in April](/?region=JPN&month=Apr), or zoom all the way down to a single county like
  [Kings County (Brooklyn), NY in May](/?region=USA.33.24_1&month=May).
- **Go pelagic on any sea.** BirdView includes 101 ocean and sea regions worldwide. Try
  [the Southern Ocean](/?region=MRGID:1907) (66 species of penguins, albatrosses, and petrels) or
  [the Gulf of Mexico](/?region=MRGID:4288) (597 species).
- **Filter the whole grid by name (`q=`).** Type into the *Find a bird* box and press Enter (or
  click **Filter list**) to pull out a named group that subsets a family or cuts across families,
  combinable with any other filter. Try
  [all gulls by length](/?q=gull&by=length) (52 species, subsetting *Laridae* without terns or
  skimmers), [all vultures by wingspan](/?q=vulture&by=wingspan) (21 species, joining New World
  and Old World vultures across two families),
  [all robins by length](/?q=robin&by=length) (107 species across four families, from European
  and Australasian robins to American Robin), or
  [warblers in New York in May](/?q=warbler&region=USA.33_1&month=May).
- **See the [open-country hunters](/?habitat=Grassland&habitat=Shrubland&habitat=Desert&habitat=Rock&niche=Vertivore).** Habitat set to Open country
  and Diet to Hunts animals: hawks, falcons, owls, eagles, and shrikes — songbirds that hunt like
  hawks.
- **See all [herons and ducks](/?family=Ardeidae&family=Anatidae&month=all) together.** Similar
  lengths, different builds: herons are nearly all neck and leg, ducks nearly all body.
- **"Big" depends on the measure.** Order every bird by [length](/?by=length&month=all&show=all)
  (Common Ostrich, 2,722 mm), then [wingspan](/?by=wingspan&month=all&show=all) (Northern Royal
  Albatross, 3,205 mm), then [mass](/?by=mass&month=all&show=all) (Common Ostrich, 111 kg).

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
