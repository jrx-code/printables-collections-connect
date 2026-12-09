# JI-Collections for Connect Local

Keep personal collections of Printables model links in Prusa Connect Local. Select a model to open it on Printables or save a reference in the official Parts extension.

The interface is available in English, Polish, Czech and German. It follows the language selected in Connect.

## Import a collection

Paste the URL of a public Printables collection and select **Load collection data**. The module fills in the name and model links for review. Select **Save collection** to keep it. The direct lookup uses Printables' unauthenticated GraphQL endpoint, which has no published API stability guarantee.

### Collections from a signed-in browser

1. In JI-Collections, choose **Import links** and **Download the Chrome helper**. Extract the ZIP, open `chrome://extensions`, enable Developer mode, select **Load unpacked** and choose the extracted helper folder. The `browser-helper` folder in a source checkout also works.
2. Open **JI-Collections** in Connect, choose **Import links**, and click the browser helper's toolbar icon on that tab. This grants access to the Connect tab for the current page.
3. Paste the URL of a Printables collection or the **Collections** tab of a profile and choose **Load collection data**. Public collection pages work without a Printables sign-in. Choose **My Printables collections** to list collections visible to the account already signed in to Printables in that browser.
4. Review the links and choose **Save collection**. Subsequent imports from the same source reuse that collection. Select **Replace the model list in this collection** to replace its membership. Entries already saved in Parts are kept.

The helper reads rendered Printables pages when asked. If Printables requires sign-in or a browser check, it opens its regular page for you to finish. Return to JI-Collections and retry afterward. The helper does not read or forward passwords or cookies. A change to Printables' page layout can require an update to the helper. Each browser import supports up to 250 models.

You can also paste one HTTPS Printables model URL per line without the helper. Choose **Save in Parts** to create a reference or **Open in Parts** to add files and versions there.

## Compatibility and permissions

- Prusa Connect Local `0.1.0-beta.3` or later, with Connect UI library `>=0.1.0 <1.0.0`.
- Parts is optional for managing collections and required to save or open references in Parts. Enable Parts and approve the declared module call when installing this extension.
- The extension stores each Connect principal's catalogue in the data directory granted by Connect. Parts requests run as the signed-in person and follow Parts permissions. Saving an entry makes it available under the instance's existing Parts access controls.
- For a public collection preview, Connect sends only its numeric collection ID and page cursor to `api.printables.com`. The browser helper opens Printables in the user’s browser for account-based imports. The extension requests neither printer permissions nor direct access to print storage.
- A catalogue supports up to 100 collections and 2,000 memberships. Removing a model from a collection leaves any Parts entry intact.

## Build and test

Install Go 1.26.11, Node.js 22.13 or later and pnpm 11.3.0. `make check` runs Go vet, race-enabled tests, the UI build and Svelte type checks. The matching Connect checkout is pinned in the Makefile and kept in `.core/` for the UI packages. The Go SDK is pinned in `go.mod` and checked by `go.sum`.

On Linux, `make release-local` builds an unsigned archive for the current host and `make release` builds a six-platform test archive. To install on a dedicated test instance, use its own configuration and run the following command:

```sh
prusa-connect module add github.com/jrx-code/printables-collections-connect@0.2.1 \
  -from release/com.github.aux.jrx-code.printables-collections-connect-0.2.1-local.tar.gz \
  -config /path/to/test-connect/config.yaml -approve
```

Install and enable Parts on the same test instance. Import demo links, save a model, open the matching entry and repeat the import. The second import should leave the model and Parts entry counts unchanged. A source link with a query string or a file-tab suffix should resolve to the same model ID.

## Marketplace submission

Use the [Connect-specific publishing guide](https://plugin-marketplace.prusa3d.com/docs/connect/github-actions). The release workflow pins the official reusable builder. Manual runs use `dry-run` and upload nothing. A GitHub release invokes the publishing job.

In the Marketplace author console, register the author signing key's public half and add a trusted publisher for extension ID `com.github.aux.jrx-code.printables-collections-connect`, repository `jrx-code/printables-collections-connect`, workflow `release.yml` and environment `release`. Put the private key in that GitHub environment as `PRUSA_CONNECT_EXTENSION_SIGNING_KEY`. The public GitHub repository is needed for provenance attestations. Publish tag `v0.2.1` as a GitHub prerelease if you want the beta channel. Marketplace review follows the upload.
