# Connector logo assets added December 2026

`web/public/brands/README.md` lists the source and checksum of the original
logo set. It is kept byte-for-byte unchanged, so this file records the logos
added on 10 December 2026 for the workspace connectors under Connections.

## Source

Simple Icons, `develop` branch, one SVG per brand from
`https://raw.githubusercontent.com/simple-icons/simple-icons/develop/icons/<name>.svg`.
Simple Icons releases its SVG data under CC0 1.0. The trademarks remain with
their owners, and the marks identify implemented connectors, not connected
accounts, as with the rest of the set.

## Processing

Each SVG is single-colour and path-only; it was checked for scripts and links
before use. It was given its brand colour as the fill and a one-unit margin
(`viewBox="-1 -1 26 26"`), then rasterised with
`rsvg-convert -w 128 -h 128`. The PNGs are served locally like the others.

Zoom and Box are wordmarks in Simple Icons, so they read smaller than the
other marks in the square slot.

| File | Fill | SHA-256 |
| --- | --- | --- |
| `asana.png` | `#F06A6A` | `f7af0bdb72645dd73683f53d1b69f87d8cb695bc4e9af9e17708fb649bb8a0a3` |
| `clickup.png` | `#7B68EE` | `7a3ce3849303e26d164ef172f82544c43cd4e26f90cf8947582044616f684685` |
| `trello.png` | `#0052CC` | `bb345841ba957aea23e2ec22d56858bb36469738dba0e5af7c0d6641c8b43332` |
| `zoom.png` | `#0B5CFF` | `aadaac6b0e550e9b9855736a93e253d8199755069a0d97c9b607770b27aad371` |
| `calendly.png` | `#006BFF` | `4825cf4783f8ca81e1dc4e98fd9e8e842f3da4035218fc416e55560988a71f13` |
| `zendesk.png` | `#03363D` | `ba41dec3f90ba953cf4eb60fb072b86db21a73cab2defb169af6a633e8bfa982` |
| `hubspot.png` | `#FF7A59` | `3b7b119a635001845dd8b5b8d4a838648418349c4a77da8eb5df85563c8c5994` |
| `airtable.png` | `#18BFFF` | `d9412be6a26bd62d522e2ea69e1e87817cc73a0f0aff1d47cce72f4d08759f42` |
| `box.png` | `#0061D5` | `b2669bc6edfcb65516f5a59d5c18e3d1d88ddfc968bd9ff2b2a8d6d3da320698` |
| `figma.png` | `#F24E1E` | `210eaf0da3bd2c6fa6b4601cf0ea6500fddc7a11127ea00a7cdff3961d0e61ec` |
| `miro.png` | `#050038` | `69d2db126c0449bca7a70eb46a238e3e6321299ff276ee09d96ec31e21fc6c1e` |

## Wiring

Each file has an entry in `internal/branding/catalog.json` whose `connectors`
value is the connector kind from `internal/connector/workspace_services.go`.
`TestCatalogMatchesImplementedAdapters` in `internal/branding` checks that
every one of these kinds resolves to a brand.
