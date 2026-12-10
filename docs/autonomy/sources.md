# Source catalog and research provenance

This catalog identifies the public documentation used to qualify the integration and to locate engineering references. The live tool contract and observed DIALux behavior establish the supported scope.

## Evidence priority

1. Project contract, approving authority and the applicable approved edition establish requirements. Use the official catalog for edition/applicability checks and the authorized text or published source for numerical criteria.
2. Original vendor documentation explains version behavior. The running tool contract and scoped native tests establish what this integration can do on this machine.
3. Manufacturer documentation establishes product-specific facts. Professional tutorials explain methods; they do not provide normative limits unless independently sourced.
4. Estimates, examples, third-party articles and generated descriptions remain provisional. Keep raw sources, version labels and provenance in the project record. Do not put protected tables, vendor binaries or paid training content into the repository.

## DIALux and learning

- [DIALux Academy](https://www.dialux.com/en-GB/academy) and Essentials via the vendor are first choices for operator training. Practice in order: calibrated plan import, room surfaces/materials and usage, exact fixture data, scenes and workplanes, result inspection and report export. [DIALux trainer directory](https://www.dialux.com/de-DE/trainer) can help locate French or German training. Use local or commercial training as supplementary practice.
- [DIALux evo 14 release notes](https://www.dialux.com/en-GB/dialux/whats-new-in-dialux-evo-14) describe independent room calculation. Independently calculated rooms do not exchange light. [DIALux evo 14.1 IFC workflow](https://community.dialux.com/updates/post/dialux-evo-14-1-combine-ifc-models-and-create-custom-skies-5oiLQsvHOgChfsD) describes combining model parts.
- [Official DIALux downloads](https://www.dialux.com/en-GB/download) are useful for compatibility investigation. Do not switch builds without a new contract and native qualification. [Upstream MCP](https://github.com/FaintGhost/go-dialux-mcp) explains the starting architecture and its dependence on original private interfaces.

## Lighting and photometry

| Candidate family from the research | Scope to confirm |
| --- | --- |
| EN 12464-1:2021 | Indoor workplaces. Verify national adoption and edition. [AFNOR catalog](https://www.boutique.afnor.org/fr-fr/norme/nf-en-124641/lumiere-et-eclairage-eclairage-des-lieux-de-travail-partie-1-lieux-de-trava/fa187536/276724) |
| EN 12464-2:2024 | Outdoor workplaces. [AFNOR catalog](https://www.boutique.afnor.org/fr-fr/norme/nf-en-124642/lumiere-et-eclairage-eclairage-des-lieux-de-travail-partie-2-lieux-de-trava/fa205778/429028) |
| EN 1838:2024 | Emergency lighting; confirm applicable national adoption and project requirements. [AFNOR catalog](https://www.boutique.afnor.org/fr-fr/norme/nf-en-1838/eclairagisme-eclairage-de-secours-pour-les-batiments/fa202942/430558) |
| EN 17037:2018+A1:2021 | Daylight in buildings; use daylight-specific criteria and verification. [AFNOR catalog](https://www.boutique.afnor.org/fr-fr/norme/nf-en-17037-a1/lumiere-naturelle-dans-les-batiments/fa203822/318515) |
| ISO/CIE 8995-1:2025 | International indoor workplace lighting. [ISO catalog](https://www.iso.org/standard/76342.html) |
| ANSI/IES LM-63-19(R25) | Modern photometry exchange reference. This is distinct from the MCP's verified LM-63-2002 input. [IES catalog](https://lens.ies.org/contents) |
| INRS DO 50-2, December 2025 | Public excerpt for locating French office task references. Supply the applicable numerical criteria from an authorized source. [INRS Table 2, print p. 42](https://www.inrs.fr/dam/inrs/CataloguePapier/HST/TI-DO-50-2.pdf#page=3) |

Consult [CIE Division 3](https://www.cie.co.at/technical-work/divisions/division3/division-publication) for technical research. ERCO maintenance-factor or TRILUX glare guidance can clarify methods; verify governing criteria separately.

## Morocco

[IMANOR](https://www.imanor.gov.ma/collection-des-normes-marocaines/) is the Moroccan standards source. The catalog has indoor and outdoor workplace entries NM EN 12464-1 and NM EN 12464-2; NM ISO 8995-1 and NM ISO 30061 are additional candidates to check. Use the [IMANOR indoor workplace entry](https://www.imanor.gov.ma/Norme/nm-en-12464-1/) to locate the publication. Use the [IMANOR mandatory-standards information](https://www.imanor.gov.ma/rev-nm-app-oblg/) and governing authority/tender documentation to establish what applies to the specific project. A public consultation draft can explain a proposed adoption, but does not establish the governing published edition. Keep the applicable document numbers and status in the brief.
