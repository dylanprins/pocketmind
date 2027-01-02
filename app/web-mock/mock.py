#!/usr/bin/env python3
"""Stand-in for the Pocketmind program, to look at the page without it.

    python3 mock.py [port] [mac|nvidia|none]        then open http://127.0.0.1:8765

The last word is what the computer tells about its graphics in /api/stats: a load (mac), a load and
its own memory (nvidia), or nothing (none). A chat with "long" in the message nearly fills the context.
With "askme" in it the model asks to open a made-up page ("askme long": a very long address, "askme twice": two pages).

Serves ../web and answers every route of SPEC.md with made-up data. Nothing on the drive changes.
Like the real program it makes a new key at every start, and Quit really ends it.
"""
import json
import math
import os
import pathlib
import re
import secrets
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import unquote

WEB = pathlib.Path(__file__).resolve().parent.parent / "web"
TOKEN = secrets.token_hex(16)
GB = 10**9
LOCK = threading.RLock()

# family, title, blurb, memory, speed here, speed on M4, recommended, packs: (id, engines, on drive, GB, GB missing)
FAMILIES = [
    ("qwen4", "Qwen4 35B", "Best all-round model: code, agents, questions. Reads images.", 25, 47, 47, True,
     [("qwen4-turbo", ["splash"], True, 24, 0), ("qwen4", ["llama"], True, 26, 0), ("qwen4-fast", ["omlx"], False, 20, 20)]),
    ("qwen4-uncensored", "Qwen4 35B Uncensored", "The same model with the refusals removed.", 25, 0, 42, False,
     [("qwen4-uncensored-turbo", ["splash", "llama"], True, 23, 0), ("qwen4-uncensored-fast", ["omlx"], False, 18, 18)]),
    ("lightning", "Nemotron 3.5 Lightning 30B", "A fast second opinion from another maker. Text only.", 20, 0, 35, False,
     [("lightning", ["llama"], False, 19, 11.4)]),
    ("medgemma", "MedGemma 2 26B", "Medical questions. Reads photos.", 20, 26, 26, False, [("medgemma", ["llama"], True, 17, 0)]),
    ("inkling", "Inkling 2 Mini", "A second opinion on code and reasoning. Slower.", 18, 0, 16, False, [("inkling", ["llama"], False, 17, 17)]),
    ("gptoss", "gpt-oss 20B", "Quick answers on a computer with 16 GB. Text only.", 13, 0, 36, False, [("gptoss", ["llama"], True, 12, 0)]),
    ("bolt", "Nemotron 3.5 Bolt E4B", "The best small all-rounder. Reads images.", 7.8, 0, 26, False, [("bolt", ["llama"], True, 6.1, 0)]),
    ("medgemma-small", "MedGemma 2 E4B", "Medical questions on a small laptop. Reads photos.", 6.9, 0, 26, False, [("medgemma-small", ["llama"], False, 5.4, 5.4)]),
    ("small", "Gemma 4 E4B", "Runs almost anywhere and saves battery. Reads photos.", 5.7, 30, 30, False, [("small", ["llama"], True, 5, 0)]),
    ("giant", "Qwen4 122B", "For computers with a lot of memory.", 78, 0, 0, False, [("giant", ["llama"], False, 71, 71)]),
]
LIBRARIES = [
    ["wikipedia_en_all_maxi_2026-08.zim", "Wikipedia, English, with pictures", 118, True],
    ["wikipedia_nl_all_maxi_2026-01.zim", "Wikipedia, Dutch, with pictures", 41, False],
    ["wikipedia_en_medicine_maxi_2026-10.zim", "Wikipedia, medicine", 2.1, True],
    ["wikivet.net_en_all_maxi_2026-07a.zim", "WikiVet, animal medicine", 2.4, True],
    ["ifixit_en_all_2026-12.zim", "iFixit repair guides", 3.6, True],
    ["wikivoyage_en_all_maxi_2026-12.zim", "Wikivoyage travel guide", 1.1, False],
    ["unix.stackexchange.com_en_all_2026-10.zim", "Unix questions and answers", 1.3, True],
    ["zimgit-knots_en_2024-08.zim", "Knots", 0.028, True],
]
GUIDES = pathlib.Path(__file__).resolve().parents[2] / "guides"
SAMPLE_GUIDE = "# Models\n\nWhich one for what.\n\n| I want to | Use |\n|---|---|\n| Write code | `qwen4` |\n| Save battery | `small` |\n"

started = time.time()
S = {
    "mode": "normal", "pref": "auto", "dataDir": "/Volumes/SanDisk/Pocketmind",
    "model": {"state": "ready", "family": "qwen4", "name": "qwen4-turbo", "engine": "splash"},
    "ready_at": 0, "hermes": {"installed": False, "running": False}, "next": 2,
    "ctx": 0, "measured": {"medgemma": 65536},
    "jobs": [{"id": "1", "kind": "model", "target": "lightning", "label": "Nemotron 3.5 Lightning 30B", "state": "running",
              "doneBytes": 0, "totalBytes": int(11.4 * GB), "message": "", "_from": started - 60}],
}
GRAPHICS = sys.argv[2] if len(sys.argv) > 2 else "mac"
USE = {"busy": 0, "used": 0, "speed": 0, "written": 0, "model": ""}  # what the last answer used, for /api/stats
LOAD = {"cpu": 9.0, "gpu": 4.0, "at": 0}
HISTORY = {"everySeconds": 3, "cpu": [8 + i * 7 % 6 + 16 * (12 < i < 19) for i in range(40)],
           "gpu": [-1 if GRAPHICS == "none" else 1 + i * 5 % 4 + 88 * (12 < i < 19) for i in range(40)],
           "memory": [89 + i * 3 % 2 for i in range(40)], "context": [0] * 40}
CHATS = {}  # id -> the chat as the page sent it; only in memory
ASKS = {}  # id -> [event, answer]: pages the pretend model waits to open
SITES = []  # hosts that are always allowed
CHAT_ID = re.compile(r"^[A-Za-z0-9_-]{1,80}$")
SEES = {"qwen4", "qwen4-uncensored", "medgemma", "bolt", "medgemma-small", "small"}  # families that read pictures
PACKS = {p[0]: {"id": p[0], "engines": p[1], "onDrive": p[2], "sizeGB": p[3], "missingGB": p[4]} for f in FAMILIES for p in f[7]}

HERMES_STEPS = ["waiting for the model", "installing Hermes (about 6 GB, several minutes)",
                "installing Hermes: Downloading electron-v44.12.1-darwin-arm64.zip",
                "installing Hermes: Building apps/desktop", "starting Hermes's chat window"]


def tick():
    """Move the pretend work forward."""
    now = time.time()
    if S["model"]["state"] == "loading" and now > S["ready_at"]:
        S["model"]["state"] = "ready"
        for j in S["jobs"]:
            if j["kind"] == "start" and j["state"] == "running":
                j["state"] = "done"
    for j in S["jobs"]:
        if j["state"] == "running" and j["kind"] == "measure":
            measure_step(j, now - j["_from"])
        if j["state"] == "running" and j["kind"] in ("agent", "service"):
            work_step(j, now - j["_from"])
        if j["state"] != "running" or j["kind"] in ("start", "measure", "agent", "service"):
            continue
        j["doneBytes"] = min(j["totalBytes"], int((now - j["_from"]) * 55e6))
        if j["doneBytes"] >= j["totalBytes"]:
            j["state"] = "done"
            if j["target"] in PACKS:
                PACKS[j["target"]].update(onDrive=True, missingGB=0)
            for lib in LIBRARIES:
                if lib[0] == j["target"]:
                    lib[3] = True


def model_off():
    S["model"] = {"state": "off", "family": "", "name": "", "engine": ""}


def work_step(job, age):
    """Installing and opening Hermes takes 20 seconds, starting the library 8."""
    if age >= (20 if job["kind"] == "agent" else 8):
        job["state"] = "done"
        if job["kind"] == "agent":
            S["hermes"] = {"installed": True, "running": True}
    elif job["kind"] == "agent":
        job["message"] = HERMES_STEPS[int(age / 4)]
    else:
        job["message"] = f"indexing the library: {int(age) + 1} of 8 archives"


def running_job(kind):
    return next((j for j in S["jobs"] if j["kind"] == kind and j["state"] == "running"), None)


def measure_step(job, age):
    """A pretend measurement: two starts of the model, then a sentence with the result."""
    if S["model"]["state"] == "off":
        job.update(state="failed", message=f"{job['_pack']} did not start")
    elif age > 12:
        job.update(state="done", message=f"{job['target']}: context set to 64K tokens (65536), limited by this computer's memory. "
                   "The model's own maximum is 128K. At 64K it uses about 9.8 GB here; each 10,000 tokens cost about 310 MB.")
        if S["ctx"]:
            job["message"] += (" Note: a fixed context size is set in Settings, which overrides this; "
                               "set it to automatic to use the measured size.")
        S["measured"][job["_pack"]] = 65536
        model_off()
    elif age > 6:
        job["message"] = "2 of 2: checking 64K"


def add_job(kind, target, label, total=0, message=""):
    job = {"id": str(S["next"]), "kind": kind, "target": target, "label": label, "state": "running",
           "doneBytes": 0, "totalBytes": int(total), "message": message, "_from": time.time()}
    S["next"] += 1
    S["jobs"].insert(0, job)
    return {"ok": True, "job": job["id"]}


def pick_pack(packs, engine=None):
    order = [engine or (S["pref"] if S["pref"] != "auto" else None), "splash", "omlx", "llama"]
    here = [PACKS[p[0]] for p in packs]
    for want in filter(None, order):
        for p in here:
            if want in p["engines"] and p["onDrive"]:
                return p, want
    return here[0], here[0]["engines"][0]


def state():
    m = S["model"]
    on = m["state"] != "off"
    return {
        "version": "0.1-mock",
        "machine": {"os": "macOS 26.5", "chip": "Apple M4", "ramGB": 32, "gpu": "Apple M4", "vramGB": 0, "budgetGB": 26},
        "mode": S["mode"], "engine": {"pref": S["pref"], "running": m["engine"] if on else ""},
        "model": {"state": m["state"], "name": m["name"], "family": m["family"], "port": 8013 if on else 0, "ctx": (S["ctx"] or 65536) if on else 0,
                  "vision": m["state"] == "ready" and m["family"] in SEES},
        "ctxSetting": S["ctx"],
        "library": {"state": "off" if S["mode"] != "offline" else "loading" if running_job("service") else "ready", "count": sum(x[3] for x in LIBRARIES),
                    "port": 8090 if S["mode"] == "offline" else 0},
        "hermes": S["hermes"], "dataDir": S["dataDir"], "kitDir": "/Volumes/SanDisk/Pocketmind", "freeGB": 412.6, "recommended": "qwen4",
    }


def stats():
    """Figures that drift and follow the pretend model."""
    m, now = S["model"], time.time()
    row = next((f for f in FAMILIES if f[0] == m["family"]), None)
    on, busy = m["state"] != "off" and row, USE["busy"] > 0
    size = (S["ctx"] or 65536) if on else 0
    holds = PACKS[m["name"]]["sizeGB"] * 0.94 if on else 0
    if m["state"] == "loading":
        holds *= min(1, max(0, 1 - (S["ready_at"] - now) / 6))
    if not on or USE["model"] != m["name"]:
        USE.update(used=0, speed=0, model=m["name"])
    if now - LOAD["at"] >= 1:
        LOAD["at"] = now
        for key, aim in (("cpu", 22 if busy else 41 if m["state"] == "loading" else 8), ("gpu", 92 if busy else 3)):
            LOAD[key] += (aim + math.sin(now / 5) * 3 + math.sin(now * 2) * 3 - LOAD[key]) * 0.8
    used = min(32, 6.1 + math.sin(now / 20) * 0.4 + holds)
    load = {k: min(100, max(0, round(LOAD[k]))) for k in ("cpu", "gpu")}
    gpu = {"name": "Apple M4", "percent": load["gpu"]}
    if GRAPHICS == "nvidia":
        gpu.update(name="NVIDIA GeForce RTX 5090", vramUsedGB=round(1.2 + holds, 1), vramTotalGB=32)
    elif GRAPHICS == "none":
        gpu = {"name": "", "percent": -1}
    context = round(100 * USE["used"] / size, 1) if size else 0
    if now - HISTORY.get("_at", 0) >= 3:
        HISTORY["_at"] = now
        for key, value in (("cpu", load["cpu"]), ("gpu", gpu["percent"]), ("memory", int(100 * used / 32)), ("context", context)):
            HISTORY[key] = (HISTORY[key] + [value])[-40:]
    return {
        "busy": busy, "mode": S["mode"],
        "model": {"state": m["state"], "name": m["name"], "title": row[1] + (" turbo (Mac)" if "turbo" in m["name"] else "") if on else "",
                  "engine": m["engine"], "engineTitle": {"splash": "Splash", "omlx": "oMLX", "llama": "llama.cpp"}.get(m["engine"], ""),
                  "ctx": size, "memoryGB": round(holds, 1)},
        "context": {"used": USE["used"], "size": size, "percent": context},
        "speed": {"tokensPerSecond": USE["speed"], "tokensWritten": USE["written"]},
        "memory": {"percent": int(100 * used / 32), "totalGB": 32, "usedGB": round(used, 1)},
        "cpu": {"percent": load["cpu"]}, "gpu": gpu,
        "history": {k: v for k, v in HISTORY.items() if k[0] != "_"},
    }


def models():
    out = []
    for fam, title, blurb, mem, here, m4, rec, packs in FAMILIES:
        pack, engine = pick_pack(packs)
        fit = "missing" if not pack["onDrive"] else "big" if mem > 26 else "tight" if mem > 23.4 else "fits"
        out.append({
            "family": fam, "runsAs": pack["id"], "engine": engine, "title": title, "blurb": blurb, "memGB": mem, "fit": fit,
            "onDrive": pack["onDrive"], "missingGB": pack["missingGB"], "speedHere": here, "speedM4": m4,
            "stats": {"coding": "8/8", "knowledge": "40/40", "reasoning": "22/22", "dutch": "5/5", "images": "3/3", "library": "correct, 55 s"},
            "running": S["model"]["state"] != "off" and S["model"]["family"] == fam, "recommended": rec,
            "ctx": S["ctx"] or S["measured"].get(pack["id"], 0) or 32768, "ctxMeasured": S["measured"].get(pack["id"], 0),
            "canMeasure": engine == "llama",
            "packs": [PACKS[p[0]] for p in packs]})
    return out


def engines():
    run = S["model"]["engine"] if S["model"]["state"] != "off" else ""
    rows = [("auto", "Automatic", True, "Picks the fastest one that works on this computer."),
            ("splash", "Splash", True, "The fastest on newer Macs. Needs an M3 or newer."),
            ("omlx", "oMLX", True, "For Macs, when Splash does not work."),
            ("llama", "llama.cpp", True, "Works on every computer.")]
    return [{"id": i, "title": t, "supported": s, "running": i == run, "chosen": i == S["pref"], "note": n} for i, t, s, n in rows]


def software():
    rows = [("llama", "llama.cpp (engine)", True, True, 38), ("kiwix", "Kiwix (library server)", False, True, 24),
            ("claude", "Claude Code", False, False, 190), ("pi", "Pi", False, False, 61),
            ("splash", "Splash (engine)", True, True, 85), ("omlx", "oMLX (engine)", False, False, 310),
            ("hermes", "Hermes Agent (installed by its own installer)", S["hermes"]["installed"], False, 6000)]
    return [{"id": i, "title": t, "installed": n, "onDrive": d, "sizeMB": mb} for i, t, n, d, mb in rows]


ANSWER = """A **half hitch** is the simplest knot, and two of them make a good one.

### How to tie it

1. Pass the rope around the post.
2. Take the short end over and under the *long* part.
   - Keep it loose at first.
   - Leave about 10 cm at the end.
3. Do the same again, then pull tight.

| Knot | Good for |
|---|---|
| Two half hitches | Tying to a post |
| Bowline | A loop that does not slip |

If you want a reminder, here it is as code:

```python
def tie(rope, post):
    for _ in range(2):          # <b>twice</b> & done
        rope.half_hitch(post)
    return "tight"
```

Use `rope.untie()` to undo it. More at [Animated Knots](https://www.animatedknots.com).
"""


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *args):
        pass

    def reply(self, data, code=200, kind="application/json"):
        body = data if isinstance(data, bytes) else json.dumps(data).encode()
        self.send_response(code)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        self.send_header("Cache-Control", "no-store")
        if kind.startswith("text/html"):
            self.send_header("Set-Cookie", f"pm_token={TOKEN}; Path=/; SameSite=Strict")
        try:
            self.end_headers()
            self.wfile.write(body)
        except (BrokenPipeError, ConnectionResetError):
            pass  # the page did not wait for it

    def fail(self, text, code=400):
        self.reply({"error": text}, code)

    def allowed(self):
        if self.headers.get("X-PM-Token") == TOKEN or f"pm_token={TOKEN}" in self.headers.get("Cookie", ""):
            return True
        self.fail("This page is no longer signed in. Close it and open Pocketmind again.", 401)
        return False

    def do_GET(self):
        path = unquote(self.path.split("?")[0])
        if not path.startswith("/api/"):
            name = {"/": "index.html"}.get(path, path.lstrip("/"))
            kinds = {"index.html": "text/html; charset=utf-8", "app.js": "text/javascript; charset=utf-8",
                     "style.css": "text/css; charset=utf-8", "mark.svg": "image/svg+xml"}
            return self.reply((WEB / name).read_bytes(), 200, kinds[name]) if name in kinds else self.fail("Not found.", 404)
        if not self.allowed():
            return
        with LOCK:
            tick()
            what = path[5:]
            if what == "state":
                return self.reply(state())
            if what == "stats":
                return self.reply(stats())
            if what == "models":
                return self.reply(models())
            if what == "engines":
                return self.reply(engines())
            if what == "libraries":
                return self.reply([{"id": a, "name": b, "sizeGB": c, "onDrive": d} for a, b, c, d in LIBRARIES])
            if what == "software":
                return self.reply(software())
            if what == "jobs":
                return self.reply([{**{k: v for k, v in j.items() if k[0] != "_"}, "started": int(j["_from"] * 1000)} for j in S["jobs"]])
            if what == "allowed-sites":
                return self.reply({"sites": SITES})
            if what == "chats":
                rows = [{"id": i, "title": c.get("title", ""), "updated": c.get("updated", 0)} for i, c in CHATS.items()]
                return self.reply(sorted(rows, key=lambda c: -c["updated"]))
            if what.startswith("chats/"):
                chat = CHATS.get(what[6:])
                return self.reply(chat) if chat else self.fail("That chat is not on the drive.", 404)
        names = sorted(p.name for p in GUIDES.glob("*.md") if not p.name.startswith(".")) if GUIDES.is_dir() else ["MODELS.md"]
        if what == "guides":
            return self.reply([{"name": n, "title": n[:-3].replace("-", " ").capitalize()} for n in names])
        if what.startswith("guides/"):
            name = what[7:]
            if name not in names:
                return self.fail("That guide does not exist.", 404)
            text = (GUIDES / name).read_bytes() if GUIDES.is_dir() else SAMPLE_GUIDE.encode()
            return self.reply(text, 200, "text/markdown; charset=utf-8")
        self.fail("Not found.", 404)

    def pdf_text(self, raw, name):
        """Pretend to take the text out of a PDF. The name decides: "scan" and "locked" fail, "long" is cut off."""
        time.sleep(1)
        if len(raw) > 40 * 2**20:
            return self.fail("This PDF is too big. It can be up to 40 MB.", 413)
        if not raw.startswith(b"%PDF"):
            return self.fail("This is not a PDF.")
        if "scan" in name:
            return self.fail("This PDF has no text in it (it is probably a scan of pages).", 422)
        if "locked" in name:
            return self.fail("This PDF is protected with a password.", 422)
        text = "Mooring a small boat\n\nUse two lines and leave slack for the tide."
        self.reply({"name": name, "text": text, "pages": 3, "truncated": "long" in name})

    def one_chat(self):
        """The id in the address of a PUT or DELETE, or None when it was refused."""
        self.raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        path = unquote(self.path)
        if not self.allowed():
            return None
        if not path.startswith("/api/chats/") or not CHAT_ID.match(path[11:]):
            return self.fail("That is not a valid chat name.")
        return path[11:]

    def do_PUT(self):
        name = self.one_chat()
        if not name:
            return
        try:
            chat = json.loads(self.raw)
        except ValueError:
            return self.fail("The chat could not be read.")
        with LOCK:
            CHATS[name] = chat
        self.reply({"ok": True})

    def do_DELETE(self):
        name = self.one_chat()
        if name:
            with LOCK:
                CHATS.pop(name, None)
            self.reply({"ok": True})

    def do_POST(self):
        raw = self.rfile.read(int(self.headers.get("Content-Length") or 0))
        if not self.allowed():
            return
        if self.path == "/api/files/text":
            return self.pdf_text(raw, unquote(self.headers.get("X-File-Name", "")))
        try:
            body = json.loads(raw or b"{}")
        except ValueError:
            return self.fail("The request could not be read.")
        what = self.path[5:]
        if what == "chat":
            return self.chat(body)
        if what == "chat/approve":
            allow = {True: "once", False: "no"}.get(body.get("allow"), body.get("allow"))
            if allow not in ("once", "chat", "always", "no"):
                return self.fail("Choose once, chat, always or no.")
            with LOCK:
                asked = ASKS.pop(body.get("id"), None)
            if not asked:
                return self.fail("That question has expired.", 404)
            asked[1] = allow
            asked[0].set()
            return self.reply({"ok": True})
        if what == "location/pick":
            time.sleep(1.5)
        if what == "folders/pick":
            time.sleep(1)
            return self.reply({"path": "/Users/you/Documents/Boat notes"})
        if what in ("hermes/remove", "models/remove", "libraries/remove", "stop"):
            time.sleep(2)  # long enough to see the busy button
        with LOCK:
            tick()
            self.change(what, body)

    def change(self, what, body):
        ok = {"ok": True}
        if what == "models/start":
            row = next((f for f in FAMILIES if f[0] == body.get("family")), None)
            if not row:
                return self.fail("That model does not exist.", 404)
            pack, engine = pick_pack(row[7], body.get("engine"))
            if not pack["onDrive"]:
                return self.fail(f"{row[1]} is not on the drive yet. Download it first.", 409)
            S["model"] = {"state": "loading", "family": row[0], "name": pack["id"], "engine": engine}
            S["ready_at"] = time.time() + 6
            ok = add_job("start", row[0], f"Starting {row[1]}", 0, "Reading the model from the drive.")
        elif what == "stop":
            model_off()
            for j in S["jobs"]:
                if j["kind"] == "start" and j["state"] == "running":
                    j["state"] = "done"
        elif what == "models/measure":
            row = next((f for f in FAMILIES if f[0] == body.get("family")), None)
            if not row:
                return self.fail("That model does not exist.", 404)
            pack, engine = pick_pack(row[7])
            S["model"] = {"state": "loading", "family": row[0], "name": pack["id"], "engine": engine}
            S["ready_at"] = time.time() + 4
            ok = add_job("measure", row[0], f"Measuring the context for {row[0]}", 0, "1 of 2: loading the model and reading its memory use")
            S["jobs"][0]["_pack"] = pack["id"]
        elif what in ("models/download", "models/remove"):
            pack = PACKS.get(body.get("pack"))
            if not pack:
                return self.fail("That model does not exist.", 404)
            if what.endswith("remove"):
                if S["model"]["name"] == pack["id"]:
                    return self.fail("This model is running. Stop it first.", 409)
                pack.update(onDrive=False, missingGB=pack["sizeGB"])
            else:
                title = next(f[1] for f in FAMILIES if any(p[0] == pack["id"] for p in f[7]))
                ok = add_job("model", pack["id"], title, pack["missingGB"] * GB)
        elif what in ("libraries/download", "libraries/remove"):
            lib = next((x for x in LIBRARIES if x[0] == body.get("id")), None)
            if not lib:
                return self.fail("That library does not exist.", 404)
            if what.endswith("remove"):
                lib[3] = False
            else:
                ok = add_job("library", lib[0], lib[1], lib[2] * GB)
        elif what == "engine":
            if body.get("pref") not in ("auto", "llama", "splash", "omlx"):
                return self.fail("That engine does not exist.")
            S["pref"] = body["pref"]
        elif what == "mode":
            if body.get("mode") not in ("normal", "offline"):
                return self.fail("Choose normal or offline.")
            S["mode"] = body["mode"]
            job = running_job("service")
            if S["mode"] == "normal" and job:
                job["state"] = "done"
            elif S["mode"] == "offline" and not job and S["model"]["state"] == "ready":
                ok = add_job("service", "library", "Starting the library", 0, "indexing the library: 1 of 8 archives")
        elif what == "context":
            value = str(body.get("value", ""))
            S["ctx"] = int(value) if value.isdigit() and int(value) >= 4096 else 0
        elif what == "allowed-sites/remove":
            if body.get("host") in SITES:
                SITES.remove(body["host"])
        elif what == "hermes/remove":
            S["hermes"] = {"installed": False, "running": False}
        elif what == "quit":
            if body.get("stop"):
                model_off()
            threading.Timer(0.3, os._exit, [0]).start()
        elif what == "agents/open":
            if body.get("agent") not in ("claude", "pi", "hermes", "hermes-chat"):
                return self.fail("That agent does not exist.")
            if S["model"]["state"] != "ready":
                return self.fail("Start a model first. The agent uses it.", 409)
            if body["agent"] == "hermes-chat" and not S["hermes"]["installed"]:
                job = running_job("agent")
                ok = {"ok": True, "job": job["id"]} if job else add_job("agent", "hermes-chat", "Opening Hermes chat", 0, HERMES_STEPS[0])
        elif what == "location":
            S["dataDir"] = "/Volumes/SanDisk/Pocketmind" if body.get("path") == "default" else body.get("path", S["dataDir"])
        elif what == "location/pick":
            S["dataDir"] = "/Users/you/Models"
            ok = {"ok": True, "path": S["dataDir"]}
        elif what == "jobs/cancel":
            job = next((j for j in S["jobs"] if j["id"] == body.get("id")), None)
            if not job:
                return self.fail("That download is no longer there.", 404)
            job.update(state="failed", message="Cancelled.")
        else:
            return self.fail("Not found.", 404)
        self.reply(ok)

    def chat(self, body):
        """Two steps and then an answer; plain text without tools. "fail" in the message shows an error halfway."""
        if S["model"]["state"] != "ready":
            return self.fail("No model is running. Start one first.", 409)
        messages = body.get("messages") or []
        if not messages or any(m.get("role") not in ("user", "assistant") or not m.get("content") for m in messages):
            return self.fail("The message could not be read.")
        content = messages[-1]["content"]
        parts = [{"type": "text", "text": content}] if isinstance(content, str) else content
        said = "\n".join(p["text"] for p in parts if p["type"] == "text")
        pictures = sum(p["type"] == "image_url" for p in parts)
        S["last_chat"] = body
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-store")
        self.end_headers()

        def line(data):
            self.wfile.write(f"data: {json.dumps(data)}\n\n".encode())
            self.wfile.flush()

        def event(delta):
            line({"object": "chat.completion.chunk", "choices": [{"index": 0, "delta": delta, "finish_reason": None}]})
            time.sleep(0.02)

        def think(text):
            for word in text.split(" "):
                event({"reasoning_content": word + " "})

        def write(text):
            for i in range(0, len(text), 6):
                event({"content": text[i:i + 6]})

        def step(number, name, label, summary, ok=True):
            line({"pm": {"type": "tool_start", "id": f"t{number}", "name": name, "label": label}})
            time.sleep(1.2)
            line({"pm": {"type": "tool_end", "id": f"t{number}", "ok": ok, "summary": summary}})

        allowed = set(body.get("sites") or [])

        def ask_step(number, address):
            host = address.split("/")[2]
            line({"pm": {"type": "tool_start", "id": f"t{number}", "name": "web_read", "label": f"Reading {host}"}})
            time.sleep(0.6)
            allow = "once"
            if host not in allowed and host not in SITES:
                name, asked = secrets.token_hex(8), [threading.Event(), "no"]
                with LOCK:
                    ASKS[name] = asked
                try:
                    line({"pm": {"type": "ask", "id": name, "step": f"t{number}", "address": address, "host": host}})
                    for _ in range(60):
                        if asked[0].wait(1):
                            break
                        self.wfile.write(b": waiting\n\n")  # fails when the reader pressed stop
                        self.wfile.flush()
                finally:
                    with LOCK:
                        ASKS.pop(name, None)
                allow = asked[1]
            if allow in ("chat", "always"):
                allowed.add(host)
                if allow == "always":
                    SITES.append(host)
                line({"pm": {"type": "site_allowed", "host": host, "scope": allow}})
            if allow != "no":
                time.sleep(1)
            line({"pm": {"type": "tool_end", "id": f"t{number}", "ok": allow != "no", "summary": "not allowed" if allow == "no" else "read"}})

        USE["busy"] += 1
        try:
            think("They want a simple knot. Two half hitches is a good first one.")
            if body.get("tools", True):
                write("I will look that up.")
                if S["mode"] == "offline":
                    step(1, "library_search", 'Searching the library for "half hitch"', "12 results")
                    step(2, "library_read", "Reading Two half-hitches", "Two half-hitches, 6,200 characters")
                else:
                    step(1, "web_search", 'Searching the web for "two half hitches"', "8 results")
                    step(2, "web_read", "Reading www.animatedknots.com/two-half-hitches", "Two Half Hitches, 6,200 characters")
                for folder in body.get("folders") or []:
                    step(3, "list_files", f"Looking in {folder.split('/')[-1]}", "14 files")
                if "askme" in said:
                    more = "&session=" + "Zk3x9QmT" * 60 if "long" in said else ""
                    ask_step(5, "https://knots.example.org/guides/half-hitch?from=chat" + more)
                    if "twice" in said:
                        ask_step(6, "https://rope.example.net/care")
                if "fail" in said:
                    step(4, "web_read", "Reading www.example.com/knots", "the page did not answer", ok=False)
                    line({"error": {"message": "The model ran out of memory."}})
                    self.wfile.write(b"data: [DONE]\n\n")
                    return
                think("That is enough to answer.")
            if pictures or "Attached file" in said:
                write(f"I got {pictures} picture(s) and {said.count('Attached file')} text file(s).\n\n")
            write(ANSWER)
            USE.update(used=58600 if "long" in said else len(json.dumps(messages)) // 4 + 7400, model=S["model"]["name"],
                       speed=round(44 + math.sin(time.time()) * 5, 1), written=USE["written"] + 380)
            self.wfile.write(b"data: [DONE]\n\n")
        except (BrokenPipeError, ConnectionResetError):
            pass  # the reader pressed stop
        finally:
            USE["busy"] -= 1


if __name__ == "__main__":
    port = int(sys.argv[1]) if len(sys.argv) > 1 else 8765

    def keep_history():
        while True:
            with LOCK:
                tick()
                stats()
            time.sleep(1)
    threading.Thread(target=keep_history, daemon=True).start()
    print(f"Pretend Pocketmind on http://127.0.0.1:{port} (Ctrl+C to stop)", flush=True)
    try:
        ThreadingHTTPServer(("127.0.0.1", port), Handler).serve_forever()
    except KeyboardInterrupt:
        pass
