# JI-Collections for Connect Local

Keep personal collections of Printables model links in Prusa Connect Local. Select a model to open it on Printables or save a reference in the official Parts extension.

The interface is available in English, Polish, Czech and German. It follows the language selected in Connect.

## Import public collections from a profile

Open **Import links** and enter a Printables profile URL, an exact @handle or a numeric user ID. Select **Load**. Only public collections belonging to that account appear. Search requires an exact match among the first 50 results. Use the numeric ID if the handle is missing from those results.

New collections are selected by default. Choose all, new only, or clear the selection and pick individual rows. Each imported collection keeps its source. Importing it again adds missing memberships while retaining local names, links, saved projects and estimates. Separate collections can share a model. A different collection with the same name receives a suffix.

Public profiles are fetched anonymously. The profile list comes from userCollections and each selected collection is read in pages of 50. No model files are downloaded on import. The library holds 100 collections and 2,000 memberships in total. The counter counts a shared model once per collection. Select a smaller batch if the estimate exceeds available space. Actual limits are checked again before each write.

Stop after a collection and resume in the same view. A failed transfer pauses the queue. Resume rereads the library and retries the interrupted collection. After leaving the page, reopen the profile and select new collections to continue. Earlier successful writes remain in your personal library.

## Import a collection

Paste the URL of a public Printables collection and select **Load**. The module fills in the name and model links for review. Select **Save collection** to keep it. The direct lookup uses Printables' unauthenticated GraphQL endpoint, which has no published API stability guarantee.

The individual collection editor supports up to 250 models. You can also paste one HTTPS Printables model URL per line. A second import from the same source updates the linked collection. Choose **Save in Parts** to create a reference or **Open in Parts** to add files and versions there.

## Saved projects and thumbnails

**Save** keeps a separate reference to a model under **Saved projects** for the signed-in person. The reference stays available when the model is removed from an imported collection. Choose **Save in Parts** to keep a reference in the Parts extension.

Model thumbnails come from Printables. A collection cover uses the first available thumbnail among its first three models. Thumbnails load as their rows approach the visible area.

## Model details

Select the model name or thumbnail to see its public description, author, license, and STL or 3MF files. Open Printables using the separate link. The last estimate shows its source file and the exact print settings used for that slice.

## Prepare a print

Open a model in your collection and select **Prepare print**. Pick a model file, a tool with PLA or PETG and a 0.4 mm nozzle, the filament profile, build plate and print preset. The initial workflow supports one tool on the four-tool CORE One/+ INDX setup per print. If Printables requires a browser verification for the download, open **Files on Printables**, download the file, then choose the local STL or 3MF in the form. Geometry files are limited to 32 MiB.

**Calculate estimate** creates a fresh project using the chosen local presets. Settings and toolpaths from the author's 3MF are discarded. The result shows the estimated print time and filament usage. **Print** requires a printer marked ready. **Add to queue** uses the official Print Queue extension. The temporary preview is available for two hours and until the module restarts. The project and G-code are written under `JI-Collections` in the configured storage.

### Connect administrator setup

- Install the official **Server Slicing** and **Print Queue** extensions and approve the declared module calls.
- Add an absolute path to PrusaSlicer 2.9.7 to Server Slicing's `local_binaries`. Configure JI-Collections's `slicer_binary` with that path.
- Set `profiles_dir` to an administrator-managed directory containing flattened PrusaSlicer INI files. Export each configuration with PrusaSlicer's `--save` using the CORE One INDX 4T HF0.4 machine preset and all four material slots set to the chosen profile. Name the files `<preset>-<plate>-<brand>-<material>.ini`. Supported values are `draft` or `hq`, `standard` or `cryogrip`, `generic` or `prusament`, and `PLA` or `PETG`. Use the intended Draft and HQ print profiles and plate-specific filament temperatures.
- Set `print_storage` to a Connect storage permitting STL, 3MF and BGCODE. Grant operators read and write access to that storage and operate access to the printer.

## Compatibility and permissions

- Prusa Connect Local `0.1.0-beta.3` or later, with Connect UI library `>=0.1.0 <1.0.0`.
- Parts is optional for managing collections and required to save or open references in Parts. Enable Parts and approve the declared module call when installing this extension.
- The extension stores each Connect principal's catalogue in the data directory granted by Connect. Parts requests run as the signed-in person and follow Parts permissions. Saving an entry makes it available under the instance's existing Parts access controls.
- Public lookups send collection, model and file identifiers to Printables. Print preparation uses the signed-in person’s storage and printer permissions. The downloaded model and PrusaSlicer's working files stay in a `scratch` folder inside the data directory and are removed after each preparation.
- A catalogue supports up to 100 collections and 2,000 memberships. Removing a model from a collection leaves any Parts entry intact.

## Build and test

Install Go 1.26.11, Node.js 22.13 or later and pnpm 11.3.0. `make check` runs Go vet, race-enabled tests, the UI build and Svelte type checks. The matching Connect checkout is pinned in the Makefile and kept in `.core/` for the UI packages. The Go SDK is pinned in `go.mod` and checked by `go.sum`.

On Linux, `make release-local` builds an unsigned archive for the current host and `make release` builds a six-platform test archive. To install on a dedicated test instance, use its own configuration and run the following command:

```sh
prusa-connect module add github.com/jrx-code/printables-collections-connect@0.6.1 \
  -from release/com.github.aux.jrx-code.printables-collections-connect-0.6.1-local.tar.gz \
  -config /path/to/test-connect/config.yaml -approve
```

Install and enable Parts on the same test instance. Import demo links, save a model, open the matching entry and repeat the import. The second import should leave the model and Parts entry counts unchanged. A source link with a query string or a file-tab suffix should resolve to the same model ID.

## Marketplace submission

Use the [Connect-specific publishing guide](https://plugin-marketplace.prusa3d.com/docs/connect/github-actions). The release workflow pins the official reusable builder. Manual runs use `dry-run` and upload nothing. A GitHub release invokes the publishing job.

In the Marketplace author console, register the author signing key's public half and add a trusted publisher for extension ID `com.github.aux.jrx-code.printables-collections-connect`, repository `jrx-code/printables-collections-connect`, workflow `release.yml` and environment `release`. Put the private key in that GitHub environment as `PRUSA_CONNECT_EXTENSION_SIGNING_KEY`. The public GitHub repository is needed for provenance attestations. Publish tag `v0.6.1` as a GitHub prerelease if you want the beta channel. Marketplace review follows the upload.

## Marketplace artwork

[Download the cover](marketplace/cover.jpg) (1280 × 800 JPEG). Local release builds
copy it to `release/cover.jpg`. The release workflow also saves a
`marketplace-cover` Actions artifact and attaches the image to published GitHub
releases. The Prusa publisher does not submit listing images. Set the image
separately in the author console and verify the card after review. Keep it
outside the signed extension archive.
