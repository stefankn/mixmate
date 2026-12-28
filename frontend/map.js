"use strict";

// The map shows each track as a dot, with similar tracks close together.
let view = "list", busy = false;
let places = new Map(); // by path; from 0 to 1
let placedFor = "", placing = false;

function setView(name) {
  view = name;
  drawView();
}

function drawView() {
  for (const b of document.querySelectorAll("[data-view]")) b.setAttribute("aria-pressed", b.dataset.view === view);
  $("list-view").hidden = view !== "list";
  $("map").hidden = view !== "map" || !tracks.length;
  $("hint").title = $("hint").textContent = text(view === "map" ? "mapHint" : "clickHint");
  if (view !== "map") return;
  drawMap();
  loadPlaces();
}

// loadPlaces asks for a new map if the tracks have changed. During an analysis
// it waits, because every new track would move all the others.
async function loadPlaces() {
  const now = JSON.stringify(tracks.map(t => [t.path, t.energy]));
  if (placing || now === placedFor || !tracks.length || (busy && places.size)) return;
  placing = true;
  try {
    places = new Map((await app().Map()).map(p => [p.path, p]));
    placedFor = now;
  } finally {
    placing = false;
  }
  drawView(); // also looks for changes made in the meantime
}

let mapDrawn = "";
function drawMap() {
  const map = $("map"), { width, height } = map.getBoundingClientRect();
  $("map-wait").hidden = places.size > 0;
  const words = searchWords(), shown = tracks.filter(t => places.has(t.path));
  const now = JSON.stringify([shown, [...places.values()], words, wanted, width, height, language]);
  if (now === mapDrawn || !width || !height) return; // keeps focus and hovering steady
  mapDrawn = now;
  hideCard();

  const margin = 28, dots = shown.map(t => {
    const p = places.get(t.path);
    return { track: t, x: margin + p.x * (width - 2 * margin), y: margin + p.y * (height - 2 * margin), hit: found(t, words) };
  });
  separate(dots, margin, width, height);

  const holder = $("map-dots");
  holder.replaceChildren(...dots.map(d => {
    const t = d.track, b = element("button", undefined, "absolute size-3.5 -translate-1/2 rounded-full hover:z-1 hover:scale-150 focus-visible:z-1 " +
      (t.keySure ? "bg-[hsl(var(--hue)_60%_55%)]" : "border-2 border-base-content/50 bg-base-100") + (d.hit ? "" : " opacity-15"));
    b.style.setProperty("--hue", hue(t));
    b.style.left = d.x + "px";
    b.style.top = d.y + "px";
    b.dataset.path = t.path;
    b.setAttribute("aria-label", fullName(t));
    return b;
  }));
  drawNames(holder, dots, width, height);
}

// separate moves dots apart that would cover each other.
function separate(dots, margin, width, height) {
  const gap = 16;
  for (let round = 0; round < 30; round++) {
    let moved = false;
    for (let i = 0; i < dots.length; i++)
      for (let j = 0; j < i; j++) {
        const a = dots[i], b = dots[j];
        let dx = a.x - b.x, dy = a.y - b.y;
        if (Math.abs(dx) >= gap || Math.abs(dy) >= gap) continue;
        if (!dx && !dy) dx = 0.01;
        const distance = Math.hypot(dx, dy);
        if (distance >= gap) continue;
        const push = (gap - distance) / 2 / distance;
        a.x += dx * push; a.y += dy * push;
        b.x -= dx * push; b.y -= dy * push;
        moved = true;
      }
    if (!moved) break;
  }
  for (const d of dots) {
    d.x = Math.min(Math.max(d.x, margin / 2), width - margin / 2);
    d.y = Math.min(Math.max(d.y, margin / 2), height - margin / 2);
  }
}

// drawNames writes titles next to the dots where there is room. The others show
// when pointing at a dot.
function drawNames(holder, dots, width, height) {
  const names = dots.filter(d => d.hit).slice(0, 400).map(d => {
    const e = element("span", d.track.title, "pointer-events-none absolute max-w-40 truncate text-xs text-base-content/80");
    holder.append(e);
    return { ...d, element: e };
  });
  for (const n of names) [n.width, n.height] = [n.element.offsetWidth, n.element.offsetHeight];
  const taken = dots.map(d => [d.x - 8, d.y - 8, d.x + 8, d.y + 8]);
  for (const n of names) {
    const spots = [[n.x + 10, n.y - n.height / 2], [n.x - 10 - n.width, n.y - n.height / 2],
      [n.x - n.width / 2, n.y + 9], [n.x - n.width / 2, n.y - 9 - n.height]];
    const free = spots.find(([x, y]) => x >= 4 && y >= 2 && x + n.width <= width - 4 && y + n.height <= height - 2 &&
      taken.every(([left, top, right, bottom]) => x >= right || x + n.width <= left || y >= bottom || y + n.height <= top));
    if (!free) {
      n.element.remove();
      continue;
    }
    n.element.style.left = free[0] + "px";
    n.element.style.top = free[1] + "px";
    taken.push([free[0], free[1], free[0] + n.width, free[1] + n.height]);
  }
}

function hideCard() { $("map-card").hidden = true; }

function showCard(e) {
  const dot = e.target.closest("[data-path]"), t = dot && tracks.find(t => t.path === dot.dataset.path);
  if (!t) return hideCard();
  const card = $("map-card"), about = element("p", undefined, "mt-1 text-base-content/70");
  about.append(tempo(t) + " BPM · ", ...keyLabel(t));
  const edges = element("p", undefined, "mt-1 flex gap-1 empty:hidden");
  edges.append(...edgeBadges(t));
  card.replaceChildren(element("p", t.title, "font-semibold"), element("p", t.artist), about, edges);
  card.hidden = false;
  const x = parseFloat(dot.style.left), y = parseFloat(dot.style.top), below = y + 14;
  card.style.left = Math.max(4, Math.min(x - card.offsetWidth / 2, $("map").clientWidth - card.offsetWidth - 4)) + "px";
  card.style.top = (below + card.offsetHeight < $("map").clientHeight ? below : y - 14 - card.offsetHeight) + "px";
}

for (const b of document.querySelectorAll("[data-view]")) b.addEventListener("click", () => setView(b.dataset.view));
$("map").addEventListener("pointerover", showCard);
$("map").addEventListener("focusin", showCard);
$("map").addEventListener("pointerleave", hideCard);
$("map").addEventListener("focusout", hideCard);
$("map").addEventListener("click", e => {
  const dot = e.target.closest("[data-path]");
  if (dot) openMatches(dot.dataset.path);
});
new ResizeObserver(() => { if (view === "map") drawMap(); }).observe($("map"));
