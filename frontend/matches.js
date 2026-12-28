"use strict";

// trail holds the paths of the tracks opened one after another, for Back.
const trail = [];
let chosen = null, options = null, asked = 0;

const matchesOpen = () => trail.length > 0;

async function openMatches(path) {
  if (path === trail[trail.length - 1]) return; // the second half of a double-click
  trail.push(path);
  options = options || await app().Options();
  drawOptions();
  await loadMatches(true);
}

async function goBack() {
  trail.pop();
  if (matchesOpen()) return loadMatches(true);
  chosen = null;
  $("matches").hidden = true;
  $("library").hidden = false;
}

async function loadMatches(fromTop) {
  const turn = ++asked, path = trail[trail.length - 1];
  const result = await app().Matches(path);
  if (turn !== asked || path !== trail[trail.length - 1]) return;
  if (!result.track.path) return goBack(); // the file is gone
  chosen = result.track;
  $("library").hidden = true;
  $("matches").hidden = false;
  $("chosen-title").textContent = fullName(chosen);
  $("chosen-about").replaceChildren(tempo(chosen) + " BPM · ", ...keyLabel(chosen));
  $("list").replaceChildren(...result.matches.map(matchRow));
  $("no-matches").hidden = result.matches.length > 0;
  $("no-matches").textContent = options.blendOnly
    ? "No track is close enough in tempo. Turn off “Hide tempo changes” to see the others."
    : "There is nothing to compare with yet. Add more music to your folder.";
  if (fromTop) $("matches").querySelector(".scroll").scrollTop = 0;
  drawPlayer();
}

// rowButton shows only its icon in a small window; its title explains it.
function rowButton(name, text, title) {
  const b = element("button", undefined, "btn btn-sm max-md:btn-square");
  b.title = title;
  b.append(icon(name), element("span", text, "max-md:hidden"));
  return b;
}

function thumbButton(value, label, m) {
  const b = element("button", undefined, "thumb btn btn-sm btn-square aria-pressed:btn-primary");
  b.append(icon(value > 0 ? "thumbs-up" : "thumbs-down"));
  b.title = label;
  b.setAttribute("aria-label", label);
  b.dataset.value = value;
  b.addEventListener("click", async () => {
    const next = m.rating === value ? 0 : value; // a second click takes it back
    try {
      await app().Rate(chosen.path, m.track.path, next);
      m.rating = next;
    } catch { /* the buttons keep showing what is saved */ }
    for (const other of b.parentElement.querySelectorAll(".thumb"))
      other.setAttribute("aria-pressed", Number(other.dataset.value) === m.rating);
  });
  b.setAttribute("aria-pressed", m.rating === value);
  return b;
}

function matchRow(m, i) {
  const t = m.track, li = element("li", undefined,
    "grid grid-cols-[1.75rem_minmax(0,1fr)_auto] items-center gap-x-4 gap-y-1 border-b border-base-300 px-5 py-2.5 md:grid-cols-[1.75rem_minmax(0,1fr)_13.5rem_auto] not-[.playing]:even:bg-base-200 [&.playing]:bg-primary/15");
  li.dataset.path = t.path;

  const song = element("div"), name = element("p", undefined, "truncate"),
    about = element("p", undefined, "truncate text-base-content/70");
  name.append(element("b", t.title, "font-semibold"), t.artist ? " " + t.artist : "");
  name.title = fullName(t);
  const how = m.how[0].toUpperCase() + m.how.slice(1);
  about.append(...keyLabel(t), " · ", element("span", how, m.blends ? "" : "text-base-content"));
  if (m.shift) about.append(" · try a semitone " + (m.shift > 0 ? "up" : "down"));
  about.title = about.textContent;
  song.append(name, about);

  const parts = element("div", undefined, "grid grid-cols-4 gap-2 text-xs text-base-content/70 max-md:col-[2/-1] max-md:row-start-2");
  for (const [label, value, title] of [
    ["Sound", m.sound, "How alike they sound, compared with your other tracks"],
    ["Key", m.key, "How well the keys go together"],
    ["Tempo", m.tempo, "How little the tempo has to change"],
    ["Energy", m.energy, "How close they are in energy"],
  ]) {
    const part = element("div", label);
    part.append(meter(value, title));
    parts.append(part);
  }

  const actions = element("div", undefined, "flex gap-1.5"), 
    play = rowButton("play", "Play", "Play this track, ready to switch to the chosen one"),
    open = rowButton("list-music", "Matches", "See what fits with this track");
  play.addEventListener("click", () => playTracks([chosen, t], 1));
  open.addEventListener("click", () => openMatches(t.path));
  actions.append(play, thumbButton(1, "Works well", m), thumbButton(-1, "Doesn't work", m), open);

  li.append(element("span", i + 1, "text-right text-base-content/70 tabular-nums"), song, parts, actions);
  return li;
}

function drawOptions() {
  const sliders = [...document.querySelectorAll("[data-weight]")];
  const total = sliders.reduce((sum, s) => sum + options[s.dataset.weight], 0);
  for (const s of sliders) {
    const weight = options[s.dataset.weight];
    s.value = Math.round(weight * 100);
    s.parentElement.querySelector("output").textContent = Math.round(total ? weight / total * 100 : 0) + "%";
  }
  $("blend-only").checked = options.blendOnly;
  $("help").open = !options.hideHelp;
}

let saving = 0;
function optionsChanged() {
  drawOptions();
  clearTimeout(saving);
  saving = setTimeout(async () => {
    await app().SetOptions(options);
    await loadMatches(false);
  }, 60);
}

$("options").addEventListener("input", e => {
  if (e.target.dataset.weight) options[e.target.dataset.weight] = Number(e.target.value) / 100;
  else options.blendOnly = $("blend-only").checked;
  optionsChanged();
});
$("reset").addEventListener("click", async () => {
  options = { ...await app().DefaultOptions(), hideHelp: options.hideHelp };
  optionsChanged();
});

// The explanation stays open or collapsed, also after a restart.
$("help").addEventListener("toggle", () => {
  if (!options || options.hideHelp === !$("help").open) return; // not changed by the user
  options.hideHelp = !$("help").open;
  app().SetOptions(options);
});

$("back").addEventListener("click", goBack);
$("chosen-play").addEventListener("click", () => playTracks([chosen], 0));
$("chosen-reveal").addEventListener("click", () => app().Reveal(chosen.path).catch(() => {}));

// Last, because drawing uses all three scripts.
window.runtime.EventsOn("changed", changed);
changed();
