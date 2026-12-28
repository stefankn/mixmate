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

function row(t) {
  const tr = element("tr");
  const title = element("td", t.title), artist = element("td", t.artist);
  title.title = t.title;
  artist.title = t.artist;

  const key = element("td"), code = element("span", t.camelot, t.keySure ? "key" : "key unsure");
  code.style.setProperty("--hue", (parseInt(t.camelot, 10) - 1) * 30);
  key.append(code, t.key + (t.keySure ? "" : "?"));
  if (!t.keySure) key.title = "Mixmate isn't sure about this key";

  const energy = element("td"), track = element("span", undefined, "energy"), fill = element("i");
  fill.style.width = Math.round(t.energy * 100) + "%";
  track.title = "Energy compared with your other tracks: " + Math.round(t.energy * 100) + " of 100";
  track.append(fill);
  energy.append(track);

  tr.append(title, artist, element("td", t.tempo ? t.tempo.toFixed(1) : "–", "number"), key, energy,
    element("td", clock(t.duration), "number"));
  return tr;
}

function progressText(s) {
  if (!s.busy) return "Stopped. The tracks below are ready to use.";
  if (!s.total) return "Looking for music…";
  if (!s.done) return "Getting ready to analyse " + plural(s.total, "track", "tracks") + "…";
  return "Analysed " + s.done.toLocaleString() + " of " + plural(s.total, "track", "tracks");
}

function show(s) {
  $("welcome").hidden = s.folder !== "";
  $("library").hidden = s.folder === "";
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
    const li = element("li", f.name + " "), why = element("span", f.reason);
    why.title = f.details;
    li.append(why);
    return li;
  }));

  $("tracks").hidden = !s.tracks.length;
  $("tracks").querySelector("tbody").replaceChildren(...s.tracks.map(row));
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

window.runtime.EventsOn("changed", changed);
changed();
