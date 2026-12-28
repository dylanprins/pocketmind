# The library and the maps

The library is knowledge that works without internet. The catalog (`catalog/libraries.tsv`) lists
52 archives, about 205 GB together. Download the ones you want on the **Library** page, or with
`pocketmind download-library NAME` (`pocketmind libraries` prints the list). They are kept as
`.zim` files in `knowledge/zim/` on the drive.

Three ways to use the library:

1. **In the browser.** On the **Library** page, turn on offline mode while a model is running:
   the link **Read the library in a new tab** appears. Without a model: `pocketmind menu`, then
   **Library**. Both start a small server on this computer and open http://localhost:8090 with
   every archive on the drive, each with its own search box.
2. **Through the AI.** Turn on offline mode (on the Library page), then ask in the chat page or
   open an agent. The AI searches the archives, reads the articles and answers with the article
   name as its source.
3. **In the Kiwix app**, without Pocketmind. This uses the least power. Open the `.zim` files in
   `knowledge/zim/` with it. The app is not on the drive: see "Reading apps" below.

## What is in the catalog

| Topic | Archives |
|---|---|
| General knowledge | Full English Wikipedia with pictures (127 GB), full Dutch Wikipedia with pictures, Wikibooks, Wikivoyage (English and Dutch), Dutch Wiktionary |
| Medical | WikiMed, MDWiki, LibreTexts medicine, military field medicine (FAS and the Borden textbooks), a medicine pack, medical books from Project Gutenberg |
| Cats and other animals | WikiVet (veterinary encyclopedia), Pets Q&A, Biology Q&A |
| Preparedness and survival | Ready.gov (US), Be Ready (UK), post-disaster, water, food preparation and knots packs, Dutch ScoutWiki, Appropedia and Energypedia (off-grid technology), agriculture books |
| Practical skills | iFixit repair guides, Q&A archives for DIY, gardening, outdoors and cooking |
| Computers | Ask Ubuntu, Super User, Unix Q&A, Arch Linux wiki |
| Programming | Offline documentation for Python, PyTorch, NumPy, pandas, Rust, JavaScript, C++, Bash, git, Docker, SQLite and the Linux manual pages |
| Science | LibreTexts chemistry and engineering |
| Maps | Netherlands, Belgium and Germany |

## Maps

- The three map archives (`maps_en_netherlands`, `maps_en_belgium`, `maps_en_germany`) are
  ordinary library archives: download them on the Library page and they open in the library like
  any other. They are zoomable maps. You can look around, but there is no route planning.
- For navigation on a phone, install an offline map app while there is internet, and download the
  regions you need inside the app. On iPhone: CoMaps or OsmAnd from the App Store.

## Reading apps

The Kiwix reading app is not on the drive. Get it while there is internet:

| System | Where |
|---|---|
| Mac, Windows, Linux | kiwix.org |
| iPhone / iPad | Kiwix from the App Store. Copy `.zim` files to it with the Files app |

## Limits

- Search matches words, not meaning. "feline hyperthyroidism" finds more than "my cat is thin".
  The AI rephrases its searches by itself.
- The archives are snapshots from 2024 to 2026. Nothing newer is in them.
- The AI reads only a few articles per question. For anything important, open the article yourself.
