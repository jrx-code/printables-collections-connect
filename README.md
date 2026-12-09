# JI-Collections for Connect Local

Keep personal collections of Printables model links in Prusa Connect Local. Select a model to open it on Printables or save a reference in the official Parts extension.

The interface is available in English, Polish, Czech and German. It follows the language selected in Connect.

## Use it

1. Open **JI-Collections** in Connect Local and choose **Import links**.
2. Enter a collection name and paste one HTTPS Printables model URL per line. Each import accepts up to 250 links.
3. An import adds model links to the named collection. Choose **Replace the model list in this collection** to set its full membership. Replacing with an empty list clears an existing collection. Parts entries are kept.
4. Choose **Save in Parts** to create a reference with a source link. Use **Open in Parts** to add a 3MF project or other files through Parts. Source IDs use the dedicated `printables-<id>` tag. Keep the tag on any Parts entry you want linked to its source model.

The extension takes user-supplied links. Automatic access to a Printables account and its collections would need a supported source interface. Model names are inferred from the URL slug when available. Model files, licences and author metadata stay on Printables.

## Compatibility and permissions

- Prusa Connect Local `0.1.0-beta.3` or later, with Connect UI library `>=0.1.0 <1.0.0`.
- Parts is optional for managing collections and required to save or open references in Parts. Enable Parts and approve the declared module call when installing this extension.
- The extension stores each Connect principal's catalogue in the data directory granted by Connect. Parts requests run as the signed-in person and follow Parts permissions. Saving an entry makes it available under the instance's existing Parts access controls.
- The process makes no external network requests and handles no Printables credentials. Clicking a model link opens the original site in the browser. The extension requests neither printer permissions nor direct access to print storage.
- A catalogue supports up to 100 collections and 2,000 memberships. Removing a model from a collection leaves any Parts entry intact.

## Build and test

Install Go 1.26.11, Node.js 22.13 or later and pnpm 11.3.0. `make check` runs Go vet, race-enabled tests, the UI build and Svelte type checks. The matching Connect checkout is pinned in the Makefile and kept in `.core/` for the UI packages. The Go SDK is pinned in `go.mod` and checked by `go.sum`.

On Linux, `make release-local` builds an unsigned archive for the current host and `make release` builds a six-platform test archive. To install on a dedicated test instance, use its own configuration and run the following command:

```sh
prusa-connect module add github.com/jrx-code/printables-collections-connect@0.1.2 \
  -from release/com.github.aux.jrx-code.printables-collections-connect-0.1.2-local.tar.gz \
  -config /path/to/test-connect/config.yaml -approve
```

Install and enable Parts on the same test instance. Import demo links, save a model, open the matching entry and repeat the import. The second import should leave the model and Parts entry counts unchanged. A source link with a query string or a file-tab suffix should resolve to the same model ID.

## Marketplace submission

Use the [Connect-specific publishing guide](https://plugin-marketplace.prusa3d.com/docs/connect/github-actions). The release workflow pins the official reusable builder. Manual runs use `dry-run` and upload nothing. A GitHub release invokes the publishing job.

In the Marketplace author console, register the author signing key's public half and add a trusted publisher for extension ID `com.github.aux.jrx-code.printables-collections-connect`, repository `jrx-code/printables-collections-connect`, workflow `release.yml` and environment `release`. Put the private key in that GitHub environment as `PRUSA_CONNECT_EXTENSION_SIGNING_KEY`. The public GitHub repository is needed for provenance attestations. Publish tag `v0.1.2` as a GitHub prerelease if you want the beta channel. Marketplace review follows the upload.
