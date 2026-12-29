"use strict";

// trail holds the paths of the tracks opened one after another, for Back.
const trail = [];
let chosen = null, options = null, asked = 0;

const matchesOpen = () => trail.length > 0;

async function openMatches(path) {
  if (path === trail[trail.length - 1]) return; // the second half of a double-click
  trail.push(path);
  showCorrection(false);
  options = options || await app().Options();
  drawOptions();
  await loadMatches(true);
}

async function goBack() {
  trail.pop();
  showCorrection(false);
  if (matchesOpen()) return loadMatches(true);
  chosen = null;
  showScreen();
  if (mixOpen) loadMix(false); // a correction may have changed it
}

async function loadMatches(fromTop) {
  const turn = ++asked, path = trail[trail.length - 1];
  const result = await app().Matches(path);
  if (turn !== asked || path !== trail[trail.length - 1]) return;
  if (!result.track.path) return goBack(); // the file is gone
  chosen = result.track;
  showScreen();
  $("chosen-title").textContent = fullName(chosen);
  $("chosen-about").replaceChildren(tempo(chosen) + " BPM · ", ...keyLabel(chosen),
    chosen.tempoCorrected || chosen.keyCorrected ? " · " + text("corrected") : "",
    ...["intro", "outro"].filter(edge => chosen[edge].seconds).map(edge => " · " + edgeAbout(chosen, edge)));
  $("chosen-about").title = $("chosen-about").textContent;
  drawCourse(result.waveform, result.vocals);
  $("list").replaceChildren(...result.matches.map(m => matchRow(m)));
  $("no-matches").hidden = result.matches.length > 0;
  $("no-matches").textContent = text(options.blendOnly ? "noneInTempo" : "noneAtAll");
  if (fromTop) $("matches").querySelector(".scroll").scrollTop = 0;
  drawPlayer();
}

// The height shows the level too, so it does not depend on colour alone.
const vocalLevels = [
  ["vocalsNone", "h-0.5 bg-base-content/20"],
  ["vocalsMaybe", "h-1/2 bg-base-content/35"],
  ["vocalsYes", "h-full bg-base-content/60"],
];

// drawCourse shows the waveform of the chosen track and which parts have vocals. A
// track that was analysed by an older version may miss them.
function drawCourse(levels, parts) {
  $("course").hidden = !parts.length;
  $("waveform").classList.toggle("hidden", !levels.length);
  $("waveform").setAttribute("viewBox", `0 -100 ${levels.length || 1} 200`);
  // Along the top and back along the bottom; the 1 leaves a thin line in silence.
  const edge = levels.map((level, i) => [i + 0.5, Math.max(1, level)]);
  $("waveform").firstElementChild.setAttribute("d", levels.length ?
    "M" + [...edge.map(([x, y]) => `${x} ${-y}`), ...edge.reverse().map(([x, y]) => `${x} ${y}`)].join("L") + "Z" : "");
  const about = p => clock(p.start) + "–" + clock(p.end) + ": " + text(vocalLevels[p.level][0]);
  $("vocals-bar").setAttribute("aria-label", parts.map(about).join(", "));
  $("vocals-bar").replaceChildren(...parts.map(p => {
    const holder = element("span", undefined, "flex h-full min-w-0 items-end"); // the full height is easier to point at
    holder.style.width = (p.end - p.start) / chosen.duration * 100 + "%";
    holder.title = about(p);
    holder.append(element("span", undefined, "w-full rounded-xs " + vocalLevels[p.level][1]));
    return holder;
  }));
}

const timeAt = e => {
  const box = $("timeline").getBoundingClientRect();
  return Math.max(0, Math.min(1, (e.clientX - box.left) / box.width)) * chosen.duration;
};
// The keyboard uses the play button and the slider of the player.
$("timeline").addEventListener("click", e => playFrom(chosen, timeAt(e)));
$("timeline").addEventListener("pointermove", e => { $("timeline").title = text("playFrom", clock(timeAt(e))); });

// drawPlayhead shows where the chosen track is in the player.
function drawPlayhead() {
  const s = chosen && player.sides.find(s => s.track.path === chosen.path);
  $("playhead").hidden = !s || s.failed;
  if (s) $("playhead").style.left = Math.min(1, positionOf(s) / chosen.duration) * 100 + "%";
}

// rowButton shows only its icon in a small window; its title explains it.
function rowButton(name, text, title) {
  const b = element("button", undefined, "btn btn-sm max-md:btn-square");
  b.title = title;
  b.append(icon(name), element("span", text, "max-md:hidden"));
  return b;
}

function playButton() {
  const b = element("button", undefined, "btn btn-circle btn-primary btn-soft [&_svg]:size-5 [&_svg]:fill-current");
  b.append(icon("play"));
  b.title = text("playMatch");
  b.setAttribute("aria-label", text("play"));
  return b;
}

function thumbButton(value, label, m) {
  const b = element("button", undefined, "thumb btn btn-sm btn-square aria-pressed:btn-neutral");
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

// transition describes how the tempos meet.
function transition(m) {
  if (!m.from || !m.to) return text("tempoUnknown");
  const own = tempo(m.track);
  return text("transition", m.blends, Math.round(m.stretch * 100), number(m.from, 1), number(m.to, 1)) +
    (m.factor === 0.5 ? text("halfOf", own) : m.factor === 2 ? text("doubleOf", own) : "");
}

// scoreHue runs from red at 40% through orange at 60% to green at 80%. Real scores
// mostly lie in that range; spread over 0 to 100%, nearly all would look green.
function scoreHue(score) {
  const s = Math.max(0.4, Math.min(0.8, score));
  return Math.round(s < 0.6 ? (s - 0.4) / 0.2 * 32 : 32 + (s - 0.6) / 0.2 * 98);
}

function matchRow(m) {
  const t = m.track, li = element("li", undefined,
    "grid grid-cols-[2.75rem_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-1 border-b border-base-300 px-5 py-2.5 md:grid-cols-[2.75rem_minmax(0,1fr)_14rem_auto] not-[.playing]:even:bg-base-200 [&.playing]:bg-primary/15");
  li.dataset.path = t.path;

  const song = element("div"), name = element("p", undefined, "truncate"),
    about = element("p", undefined, "truncate text-base-content/70");
  name.append(element("b", t.title, "font-semibold"), t.artist ? " " + t.artist : "", ...edgeBadges(t).flatMap(badge => [" ", badge]));
  name.title = fullName(t);
  about.append(...keyLabel(t), " · ", element("span", transition(m), m.blends ? "" : "text-base-content"));
  if (m.shift) about.append(" · " + text(m.shift > 0 ? "semitoneUp" : "semitoneDown"));
  about.title = about.textContent;
  song.append(name, about);

  const parts = element("div", undefined, "grid grid-cols-[1fr_1.25fr_1fr_1fr] gap-2 text-xs text-base-content/70 max-md:col-[2/-1] max-md:row-start-2");
  for (const [label, value, title] of [
    ["sound", m.sound, "soundScore"],
    ["key", m.key, "keyScore"],
    ["tempo", m.tempo, "tempoScore"],
    ["energy", m.energy, "energyScore"],
  ]) {
    const part = element("div", text(label));
    part.append(meter(value, text(title)));
    parts.append(part);
  }

  const actions = element("div", undefined, "flex items-center gap-1.5"),
    play = playButton(),
    open = rowButton("list-music", text("matches"), text("openMatches"));
  play.addEventListener("click", () => playTracks([chosen, t], 1));
  open.addEventListener("click", () => openMatches(t.path));
  actions.append(play, thumbButton(1, text("worksWell"), m), thumbButton(-1, text("worksBadly"), m), open);

  li.append(scoreBadge(m.score, text("scoreTitle"), "self-stretch"), song, parts, actions);
  return li;
}

function drawOptions() {
  $("blend-only").checked = options.blendOnly;
  $("help").open = !options.hideHelp;
}

$("blend-only").addEventListener("change", async () => {
  options.blendOnly = $("blend-only").checked;
  await app().SetOptions(options);
  await loadMatches(false);
});

// The explanation stays open or collapsed, also after a restart.
$("help").addEventListener("toggle", () => {
  if (!options || options.hideHelp === !$("help").open) return; // not changed by the user
  options.hideHelp = !$("help").open;
  app().SetOptions(options);
});

// The 24 keys as Go writes them, in the order of the Camelot wheel.
const wheel = ["Ab minor", "B major", "Eb minor", "F# major", "Bb minor", "C# major", "F minor", "Ab major",
  "C minor", "Eb major", "G minor", "Bb major", "D minor", "F major", "A minor", "C major",
  "E minor", "G major", "B minor", "D major", "F# minor", "A major", "C# minor", "E major"];

const tempoField = n => n ? number(n, 1, 2) : "";

function fillCorrection(tempo, key) {
  $("correct-tempo").value = tempoField(tempo);
  const option = (value, label) => {
    const o = element("option", label);
    o.value = value;
    return o;
  };
  $("correct-key").replaceChildren(
    option("", text("measuredAs", translateKey(chosen.measuredKey) + (chosen.measuredKeySure ? "" : "?"))),
    ...wheel.map((k, i) => option(k, Math.floor(i / 2) + 1 + "AB"[i % 2] + " · " + translateKey(k))));
  $("correct-key").value = key;
  correctionError("");
}

function correctionError(message) {
  $("correct-error-text").textContent = message;
  $("correct-error").hidden = !message;
}

function showCorrection(open) {
  $("correction").hidden = !open;
  $("correct").setAttribute("aria-expanded", open);
  if (!open) return;
  fillCorrection(chosen.tempo, chosen.keyCorrected ? chosen.key : "");
  $("correct-tempo").select();
}

// typedTempo reads 87.9 and 87,9; NaN if it is not a number.
const typedTempo = () => Number($("correct-tempo").value.trim().replace(",", "."));

$("correct").addEventListener("click", () => showCorrection($("correction").hidden));
$("correct-cancel").addEventListener("click", () => showCorrection(false));
$("correct-measured").addEventListener("click", () => fillCorrection(chosen.measuredTempo, ""));
$("correction").addEventListener("click", e => {
  const times = Number(e.target.closest("[data-times]")?.dataset.times);
  if (times && typedTempo()) $("correct-tempo").value = tempoField(typedTempo() * times);
});
$("correction").addEventListener("keydown", e => {
  if (e.key === "Escape") showCorrection(false);
});
$("correction").addEventListener("submit", async e => {
  e.preventDefault();
  // The measured tempo has more decimals than the field, so compare as text.
  const measured = $("correct-tempo").value.trim() === tempoField(chosen.measuredTempo);
  const value = measured ? 0 : typedTempo();
  if (value !== 0 && !(value >= 30 && value <= 300)) return correctionError(text("tempoRange"));
  try {
    await app().Correct(chosen.path, value, $("correct-key").value);
  } catch {
    return correctionError(text("correction-save"));
  }
  showCorrection(false);
  await loadMatches(false);
});

$("back").addEventListener("click", goBack);
$("chosen-play").addEventListener("click", () => playTracks([chosen], 0));
$("chosen-reveal").addEventListener("click", () => app().Reveal(chosen.path).catch(() => {}));

// Last, because drawing uses all the scripts.
window.runtime.EventsOn("changed", changed);
changed();
