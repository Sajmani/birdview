package ebirdterms

# ebird-terms — transcribed requirements

Tier: **mandatory**. Scope: BirdView's use of the eBird platform, which consists entirely of
outbound hyperlinks to species and map pages (`https://ebird.org/species/<code>` and
`https://ebird.org/map/<code>`).

BirdView contributes nothing to eBird: no observations, no checklists, no media, no account. It
calls no eBird API directly at runtime. Most of what these terms govern therefore cannot reach it,
and recording that explicitly is the point of this file.

See [PROVENANCE.md](PROVENANCE.md) for origin and vendored hash details.

---

## The finding this adoption rests on

**Linking to eBird pages without framing or mirroring is expressly permitted, while copying or
reproducing content without written authorization is prohibited.**

In Section II item 4, the terms expressly instruct users:
> "To refrain from framing or mirroring any portion of the Site, and to link to the Services. If there are questions regarding linking our pages, please contact us."
> — Terms of Use, Section II. Intellectual Property Issues, item 4

BirdView complies strictly:
1. It creates standard outbound hyperlinks (`<a href="...">`) opening directly in the user's browser;
   it never embeds, frames, or mirrors eBird pages.
2. It displays destination names in plain text ("eBird") rather than embedding proprietary logos.
3. It copies no photographs, audio, text, or maps from eBird; the user visits eBird directly to view
   media, where all contributor credits and licenses reside.

Any use beyond plain outbound links (e.g., API integration, embedding media, or data redistribution)
is gated by separate agreements identified in `RelatedAgreements`.

---

## ScopeOfServices

**Terms govern birds.cornell.edu and affiliate sites including ebird.org**

> "THESE TERMS AND CONDITIONS OF SERVICE (the "Terms") ARE A LEGAL AND BINDING AGREEMENT BETWEEN YOU AND CORNELL LAB OF ORNITHOLOGY governing your use of this site... and any of its affiliate sites and mobile apps such as: www.allaboutbirds.org, ebird.org, Merlin Bird ID app (the "Services")."
> — Terms of Use, Section I. Acceptance of Terms

**Scope confirmation.** Confirms that Cornell Lab's Terms of Use directly govern `ebird.org`.

## RelatedAgreements

**Specific terms govern eBird APIs, raw data, and Status and Trends products**

> "The terms of use for eBird APIs... can be found here: https://www.birds.cornell.edu/home/ebird-api-terms-of-use/ The terms of use for raw eBird data... can be found here: https://www.birds.cornell.edu/home/ebird-data-access-terms-of-use/ The terms of use for use for accessing eBird Status and Trends Products (eBird Status Visualizations, eBird Status Data Products, and Modified eBird Status Data Products) can be found here: https://ebird.org/science/status-and-trends/products-access-terms-of-use"
> — Terms of Use, Section I. Acceptance of Terms

**Gate for future work.** BirdView currently uses plain links and does not call eBird APIs or ingest
raw eBird data files directly. Any future feature that queries eBird APIs or downloads raw eBird
datasets must review and adopt these specific terms before implementation.

## ServicesAndContentOwned

**Cornell Lab owns or licenses all Services and Content**

> "The Services are owned by Cornell Lab of Ornithology. All of the content featured or displayed on the Services, including, but not limited to, still images, text, pictorial works, video images, still images of video, graphic designs, audio recordings, multimedia combinations, and computer programs, including web-based programs ("Content") is owned or licensed by Cornell Lab of Ornithology."
> — Terms of Use, Section II. Intellectual Property Issues

**Compliance.** BirdView claims no ownership or rights in eBird Services or Content.

## PersonalNoncommercialDownloadOnly

**Content downloads are limited to personal, noncommercial use**

> "That you may only download Content that Cornell Lab of Ornithology designates as offered for download to any single computer a single copy of any Content for personal and noncommercial use."
> — Terms of Use, Section II. Intellectual Property Issues, item 1

**Not applicable.** BirdView downloads no Content from `ebird.org`.

## NoReproductionOrRepostingWithoutPermission

**No reproduction, redistribution, or reposting without written authorization**

> "To not reproduce, distribute, modify, re-post on another site (regardless of the server on which the Content is stored), or sell any Content without specific written authorization from Cornell Lab of Ornithology, unless such use is pursuant to Educational Use."
> — Terms of Use, Section II. Intellectual Property Issues, item 2

**Compliance.** BirdView does not reproduce, modify, or re-post photos, sounds, or text from eBird.
A user clicking an eBird link navigates to eBird itself.

## RefrainFromFramingAndMirroring

**Users must refrain from framing or mirroring, and link to the Services**

> "To refrain from framing or mirroring any portion of the Site, and to link to the Services. If there are questions regarding linking our pages, please contact us."
> — Terms of Use, Section II. Intellectual Property Issues, item 4

**Core linking rule.** Outbound hyperlinks (`https://ebird.org/species/<code>` and
`https://ebird.org/map/<code>`) are explicitly permitted. BirdView never frames (`<iframe>`) or
mirrors eBird content.

## CitizenScienceContributions

**Contributor permissions for citizen-science projects**

> "Our citizen-science projects are designed to benefit the entire scientific research community, which in turn benefits the larger public. Therefore, if you participate in any Cornell Lab citizen-science projects, you grant the Cornell Lab and its collaborators permission to use your contributions in any way to further this goal."
> — Terms of Use, Section IV. Liability, Citizen Science and eBird

**Not applicable.** BirdView submits no observations or contributions to eBird.

## UserConduct

**Services must be used for lawful purposes without interfering with operations**

> "All users shall use the Services for lawful purposes only. You agree not to post or transmit through the Services any material that is unlawful, threatening, abusive, defamatory, invasive of privacy or publicity rights, vulgar, obscene, profane, which encourages criminal conduct, or that may give rise to civil liability."
> — Terms of Use, Section V. User Conduct

**Compliance.** BirdView transmits no material through eBird Services and operates solely via
standard browser navigation initiated by the user.

## Indemnification

**Indemnification against losses resulting from violation of Terms**

> "You agree to indemnify, defend, and hold harmless Cornell Lab of Ornithology; its affiliates and partners; and their respective officers, directors, employees, agents, members, licensors, representatives, and third party providers to the Services from and against all losses, expenses, damages, and costs, including reasonable attorneys' fees, resulting from any violation of these Terms."
> — Terms of Use, Section VI. Indemnification

**Noted.** BirdView complies with all applicable terms, ensuring no violation arises from its plain
linking implementation.

---

## Not adopted

Provisions regarding account registration, user submissions, educational bulk downloads,
commercial solicitations, and arbitration are binding on interactive users and contributors of the
platform and unreachable by a static client providing plain outbound links.
