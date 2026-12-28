# A Mac with 8 GB

With 8 GB of memory only the smallest models run. Use **`tiny`** or `small`. Each uses about 5 GB,
which is tight next to macOS, so Pocketmind marks them "tight" and starts them with a smaller
context. The big models need a computer with more memory.

This guide was not tested on a Mac with 8 GB. The one figure in it was measured on a Mac mini M4
with 32 GB.

## Best use of a small Mac: the library

Reading the library uses very little power and memory. Download the archives you want first, on
the **Library** page.

- In Terminal: `/Volumes/YOUR-DRIVE/Pocketmind/bin/pocketmind-mac menu` (with the name of your
  drive), then **Library**. This starts the library server without a model and opens it in your
  browser.
- Or open the `.zim` files in `knowledge/zim/` directly with the Kiwix app. This uses the least
  battery. The app is not on the drive: get it from kiwix.org while there is internet.

## The AI on a Mac with 8 GB

Double-click **Pocketmind** on the drive. In the page: **Models**, then start `tiny`. Then go to
**Chat**.

- `tiny` is fine for explaining things, translating, rewriting text, short scripts and describing
  photos. It makes more factual mistakes than the big models: check facts in the library.
- Use the chat page. Claude Code needs more context than 8 GB of memory allows; on the 32 GB test
  Mac, `tiny` did answer a library question through Claude Code in 72 seconds.
- Close other apps first.
- The AI drains the battery far faster than reading. Use it, then stop the model.
