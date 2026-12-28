"use strict";

const $ = id => document.getElementById(id);
const app = () => window.go.main.App;

const plural = (n, one, many) => n.toLocaleString() + " " + (n === 1 ? one : many);
const clock = s => Math.floor(Math.round(s) / 60) + ":" + String(Math.round(s) % 60).padStart(2, "0");

// element makes a tag with text; names from files are never treated as HTML.
function element(tag, text, className) {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (className) e.className = className;
  return e;
}

function keyLabel(t) {
  // Codes get the Camelot wheel's colours, so neighbouring keys look alike.
  const code = element("span", t.camelot, "badge badge-sm mr-2 w-10 tabular-nums " +
    (t.keySure ? "border-transparent bg-[hsl(var(--hue)_65%_82%)] text-black" : "badge-outline border-base-content/30"));
  code.style.setProperty("--hue", (parseInt(t.camelot, 10) - 1) * 30);
  if (!t.keySure) code.title = "Mixmate isn't sure about this key";
  return [code, t.key + (t.keySure ? "" : "?")];
}

// meter shows a value from 0 to 1 as a bar.
function meter(value, title) {
  const track = element("span", undefined, "block h-1.5 overflow-hidden rounded-full bg-base-300"),
    fill = element("span", undefined, "block h-full rounded-full bg-primary");
  fill.style.width = Math.round(value * 100) + "%";
  track.title = title;
  track.append(fill);
  return track;
}

const tempo = t => t.tempo ? t.tempo.toFixed(1) : "–";
const fullName = t => t.artist ? t.artist + " – " + t.title : t.title;

function row(t) {
  const tr = element("tr", undefined, "hover:bg-base-200");
  tr.dataset.path = t.path;
  const title = element("td", undefined, "truncate pl-5 font-medium"), artist = element("td", t.artist, "truncate"),
    key = element("td", undefined, "truncate"), energy = element("td", undefined, "max-md:hidden");
  title.append(element("button", t.title)); // so the keyboard can open it too
  title.title = t.title;
  artist.title = t.artist;
  key.append(...keyLabel(t));
  energy.append(meter(t.energy, "Energy compared with your other tracks: " + Math.round(t.energy * 100) + " of 100"));
  tr.append(title, artist, element("td", tempo(t), "text-right tabular-nums"), key, energy,
    element("td", clock(t.duration), "pr-5 text-right tabular-nums"));
  return tr;
}

const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });
const sorting = { by: "artist", up: true };
let tracks = [], drawn = "";

// sorted compares text as people expect and numbers by size. Camelot codes sort
// as 1A, 1B, 2A, so neighbouring keys end up together.
function sorted(list) {
  const { by, up } = sorting;
  const compare = (a, b) => typeof a[by] === "number" ? a[by] - b[by] : collator.compare(a[by], b[by]);
  return [...list].sort((a, b) => (up ? 1 : -1) * compare(a, b) || collator.compare(a.title, b.title));
}

const plain = s => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase(); // é finds e

function found(t, words) {
  const text = plain([t.title, t.artist, t.key, t.camelot].join(" "));
  return words.every(w => text.includes(w));
}

function drawTracks() {
  const words = plain($("search").value).split(/\s+/).filter(Boolean);
  const visible = sorted(tracks.filter(t => found(t, words)));
  const now = JSON.stringify([visible, sorting]);
  if (now === drawn) return; // keeps focus and scrolling steady
  drawn = now;
  for (const th of document.querySelectorAll("th[data-sort]")) {
    if (th.dataset.sort === sorting.by) th.setAttribute("aria-sort", sorting.up ? "ascending" : "descending");
    else th.removeAttribute("aria-sort");
  }
  $("tracks").querySelector("tbody").replaceChildren(...visible.map(row));
  $("nothing").hidden = !tracks.length || visible.length > 0;
}

function progressText(s) {
  if (!s.busy) return "Stopped. The tracks below are ready to use.";
  if (!s.total) return "Looking for music…";
  if (!s.done) return "Getting ready to analyse " + plural(s.total, "track", "tracks") + "…";
  return "Analysed " + s.done.toLocaleString() + " of " + plural(s.total, "track", "tracks");
}

function show(s) {
  $("welcome").hidden = s.folder !== "";
  $("library").hidden = s.folder === "" || matchesOpen();
  $("name").textContent = s.name;
  $("name").title = s.folder;
  $("summary").textContent = s.tracks.length ? plural(s.tracks.length, "track", "tracks") + " ready" : "";

  $("scan").hidden = s.busy || s.halted;
  $("progress").hidden = !(s.busy || s.halted);
  $("progress-text").textContent = progressText(s);
  $("bar").hidden = !s.busy;
  if (s.total) {
    $("bar").max = s.total;
    $("bar").value = s.done;
  } else {
    $("bar").removeAttribute("value"); // moves without showing an amount
  }
  const cancel = $("cancel");
  cancel.textContent = s.busy ? "Cancel" : "Continue";
  cancel.dataset.do = s.busy ? "Cancel" : "Scan";

  $("problem").hidden = !s.problem.message;
  $("problem-text").textContent = s.problem.message;
  $("problem-details").textContent = s.problem.details;
  $("problem").querySelector("details").hidden = !s.problem.details;

  $("failures").hidden = !s.failures.length;
  $("failures-title").textContent = plural(s.failures.length, "file was", "files were") + " skipped";
  $("failures").querySelector("ul").replaceChildren(...s.failures.map(f => {
    const li = element("li", f.name + " "), why = element("span", f.reason, "text-base-content/70");
    why.title = f.details;
    li.append(why);
    return li;
  }));

  $("tracks").hidden = $("find").hidden = !s.tracks.length;
  tracks = s.tracks;
  drawTracks();
}

// Changes can come many times a second; redraw at most twice a second.
let waiting = false, last = 0;
function changed() {
  if (waiting) return;
  waiting = true;
  setTimeout(async () => {
    waiting = false;
    last = Date.now();
    show(await app().State());
  }, Math.max(0, last + 500 - Date.now()));
}

$("search").addEventListener("input", drawTracks);

$("tracks").addEventListener("click", e => {
  const th = e.target.closest("th[data-sort]"), tr = e.target.closest("tr[data-path]");
  if (th) {
    // The first click on energy shows the highest first, on others A to Z.
    sorting.up = sorting.by === th.dataset.sort ? !sorting.up : th.dataset.sort !== "energy";
    sorting.by = th.dataset.sort;
    drawTracks();
  } else if (tr) {
    openMatches(tr.dataset.path);
  }
});

document.addEventListener("click", async e => {
  const button = e.target.closest("button[data-do]");
  if (!button) return;
  button.disabled = true; // cancelling waits for the tracks in progress
  try {
    await app()[button.dataset.do]();
  } finally {
    button.disabled = false;
    changed();
  }
});
