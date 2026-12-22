# Review a fictional medicine pack · 21 December 2026

Use the repository root and Go toolchain. Only the compiled fictional catalog and authored development checks are available to the running application. These local tools accept operator-prepared files and have no download, activation or publishing step. Do not obtain a real source for this rehearsal.

```sh
src=internal/medicines/testdata
mkdir -p build/v1
work=$(mktemp -d "$PWD/build/v1/medicine.XXXXXX")
go build -trimpath -o "$work/medpack" ./cmd/medpack
"$work/medpack" cdci "$src/cdci.json" "$src/cdci.csv" "$work/india.json"
"$work/medpack" onc "$src/onc.json" "$src/onc.csv" "$work/pairs.json"
"$work/medpack" dailymed "$src/dailymed.json" "$src/dailymed.csv" "$src/dailymed.xml" "$work/label.json"
go test -race -count=1 ./cmd/medpack ./internal/medicines
```

Outputs require fresh paths. On a parse or source error, retain the original, fix the operator mapping against the authorized source and rerun to a new file. A successful parse leaves clinical suitability, coverage, licensing and version approval unresolved.

## Prepare and inspect the inputs

- The [India](../../internal/medicines/testdata/cdci.json), [pair](../../internal/medicines/testdata/onc.json) and [label](../../internal/medicines/testdata/dailymed.json) metadata examples follow the same source, version, attribution and development-review structure. Check territory, date, rights and reassessment with a named reviewer. Record a new version for any content change. Keep original source files, rights records and their digests separately. An entered license name alone proves nothing about rights.
- **India.** Use the explicit [coded table](../../internal/medicines/testdata/cdci.csv) after mapping an authorized export to the [documented columns](../operator-guide.md#local-development-dictionary). Each row requires a distinct code and an explicit composition. Supply reviewed ingredient spellings. Lowercasing cannot establish identity or interchangeability. Inspect the first two alternatives and retained source line numbers before considering any wider test. No claim of compatibility with an unexamined CDCI release.
- **ONC.** A reviewer must transcribe a [pair table](../../internal/medicines/testdata/onc.csv) with one named ingredient on each side, explicit severity, citation and verbatim source words. The example exercises two invented pairs. The tool rejects duplicate reversed pairs. It cannot verify the authority or accuracy of a manual transcription. No real priority list, class expansion or clinical coverage is included.
- **DailyMed.** Supply one local [fictional XML document](../../internal/medicines/testdata/dailymed.xml) and a separate [editorial mapping](../../internal/medicines/testdata/dailymed.csv). Use the section ID from the document, a unique verbatim excerpt within that narrative, and an explicit human mapping. The reader uses the [DailyMed XML structure](https://www.dailymed.nlm.nih.gov/dailymed/webservices-help/v2/spls_setid_api.cfm) and three identifiers from the [FDA section table](https://www.fda.gov/media/165785/download#page=63) for boxed warnings, contraindications and interactions. It records the document and table digests, set ID, version, section ID, section code and half-open byte range in the extracted UTF-8 narrative. Inline emphasis preserves text. Block breaks add newlines. Reject unsupported markup or a quote spanning cells. This is a constrained reader, with no full SPL schema validation or inference from a passage.
- Metadata is limited to 64 KiB, formulary input to 32 MiB, pair tables to 4 MiB and 10,000 entries, XML to 16 MiB and depth 80. The fixtures cover the supported subset. The tool does not follow stylesheet or network references. The review format keeps both US imports quarantined. A clinician and source reviewer must independently reconcile both ingredients, direction, severity, applicability, exact wording and revision before any future activation decision.

## Evidence and handoff

RX03–04 in the [engineering log](runs.md) cover the three fixture commands, rejection paths, output permissions, reproducibility and the unchanged catalog and query hashes. The local results were three coded products including two compositions of one fictional brand, two manually mapped pairs and three mapped label passages. The existing [India regression](india.md) uses the compiled examples only.

The maintainer still owns source acquisition and source-specific permission. Legal and clinical reviewers must settle permitted use, territory, redistribution, attribution, freshness, alternatives under a shared name, supported consumers and review thresholds. No outside clinical tables were acquired, incorporated or licensed in this work. No changes to checks, advice to people using the app or medicine selection follow from staging a file.
