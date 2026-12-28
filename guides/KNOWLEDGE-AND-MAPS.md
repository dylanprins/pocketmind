# The library and the maps

About 200 GB of knowledge that works without internet. Three ways to use it:

1. **In the browser** (in the Pocketmind page: **Library**, then **Read the library in a new tab**).
   Starts a small server on this computer and opens http://localhost:8090 with every archive, each
   with its own search box.
2. **Through the AI.** Turn on offline mode (on the Library page), then ask in the chat page or
   open an agent. The AI searches the archives, reads the articles and answers with the article
   name as its source.
3. **In the Kiwix app**, without Pocketmind. Lowest power use. Open the `.zim` files in
   `knowledge/zim/` with it. The app is not on the drive: see "Reading apps" below.

## What is in it

Archives are `.zim` files in `knowledge/zim/` (49 files) and `maps/kiwix-maps/` (3 files).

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

## Dutch websites

Saved copies in `knowledge/dutch-websites/`. Open a site's `index.html` file in a browser.

| Site | What |
|---|---|
| `www.denkvooruit.nl` | The Dutch government's crisis preparedness site: emergency kit, power, water and internet outages, evacuation |
| `www.thuisarts.nl` | Advice from Dutch GPs: symptoms, self-care, when to call a doctor. 5,286 pages |
| `www.rodekruis.nl/ehbo` | Dutch Red Cross first aid |

The site search boxes and videos do not work offline. Use the page links, or ask an agent in
offline mode: it searches these folders directly.

## Maps

- `maps/kiwix-maps/`: zoomable maps of the Netherlands, Belgium and Germany. They open in the
  library like any other archive. You can look around, but there is no route planning.
- For navigation on a phone, install an offline map app now, while there is internet, and download
  the Benelux and Germany inside the app. On iPhone: CoMaps or OsmAnd from the App Store.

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
