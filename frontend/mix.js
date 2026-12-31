"use strict";

// The mix screen plans a mix and lets the user change it. The app saves every
// change, so the mix is still there after a restart.
let mixOpen = false, mix = null, mixDrawn = "", mixTurn = 0;
let replacing = null; // the path of the track whose alternatives are shown

async function openMix() {
  mixOpen = true;
  showScreen();
  await loadMix(true);
}

// loadMix asks for the mix again, because corrections and new files
// change it.
async function loadMix(fillForm) {
  const turn = ++mixTurn, result = await app().Mix();
  if (turn !== mixTurn) return;
  mix = result;
  if (fillForm) {
    $("mix-minutes").value = number(mix.options.minutes, 0, 1);
    $("mix-part").value = number(mix.options.part);
    setMegamix(mix.options.megamix);
    mixError("");
  }
  drawMix();
}

// changeMix draws the mix that a call to the app returns. The buttons wait, so
// a second click never works on an old mix.
async function changeMix(call) {
  const turn = ++mixTurn;
  mixFocus = focusedAction(); // waiting takes the focus away
  $("mix").inert = true;
  $("mix").setAttribute("aria-busy", "true");
  mixError("");
  try {
    const result = await call();
    if (turn === mixTurn) mix = result;
  } catch (e) {
    mixError(text(String(e?.message ?? e)) || text("mix-tracks"));
  }
  $("mix").inert = false;
  $("mix").removeAttribute("aria-busy");
  drawMix();
  restoreFocus();
}

// After drawing the list again, the same button of the same track gets the focus,
// so moving a track with the arrow keys can go on.
let mixFocus = null;
function focusedAction() {
  const e = document.activeElement;
  if (e?.id === "mix-make" || e?.id === "mix-lock-all") return { id: e.id };
  return e?.closest("#mix-list") && e.dataset.action ? { path: e.closest("li[data-path]").dataset.path, action: e.dataset.action } : null;
}
function restoreFocus() {
  const e = mixFocus?.id ? $(mixFocus.id) : mixFocus && findMixRow(mixFocus.path)?.querySelector(`[data-action="${mixFocus.action}"]`);
  mixFocus = null;
  if (!e || (document.activeElement && document.activeElement !== document.body)) return;
  e.focus({ preventScroll: true });
  e.scrollIntoView({ block: "nearest" });
}

function mixError(message) {
  $("mix-error-text").textContent = message;
  $("mix-error").hidden = !message;
}

const isMegamix = () => document.querySelector("[data-megamix=true]").getAttribute("aria-pressed") === "true";

function setMegamix(on) {
  for (const b of document.querySelectorAll("[data-megamix]"))
    b.setAttribute("aria-pressed", (b.dataset.megamix === "true") === on);
  $("mix-part").parentElement.hidden = !on;
}

const typedNumber = id => Number($(id).value.trim().replace(",", ".") || NaN);

// typedOptions reads the form. The part of a normal mix is not visible, so a
// wrong value there does not count.
function typedOptions() {
  const megamix = isMegamix(), part = typedNumber("mix-part");
  return { minutes: typedNumber("mix-minutes"), megamix, part: megamix ? part : mix.options.part };
}

const sameOptions = o => ["minutes", "megamix", "part"].every(name => o[name] === mix.options[name]);

function drawMakeButton() {
  const again = mix.steps.length > 0 && sameOptions(typedOptions());
  setButton($("mix-make"), "wand-sparkles", text(again ? "mixAgain" : "mixMake"));
}

// mixTracks is the mix as the app wants it back.
const mixTracks = () => mix.steps.map(s => ({ path: s.match.track.path, locked: s.locked }));

// present leaves out the tracks that are not in the library now.
const present = steps => steps.filter(s => !s.missing);

// before is the last step ahead of position n that can be played.
const before = n => present(mix.steps.slice(0, n)).at(-1);

const saveMix = (list, removed = mix.removed) => changeMix(() => app().ChangeMix(list, removed));

function drawMix() {
  if (!mix) return;
  drawMakeButton();
  const now = JSON.stringify([mix, language, replacing]);
  if (now === mixDrawn) return; // keeps focus and scrolling steady
  mixDrawn = now;
  const { steps, removed } = mix, some = steps.length > 0, there = present(steps);
  if (!steps.some(s => s.match.track.path === replacing)) replacing = null;

  $("mix-about").textContent = some ? text("mixAbout", there.length, clock(mix.length)) +
    (there.length < steps.length ? " · " + text("mixMissingCount", steps.length - there.length) : "") : text("mixHint");
  $("mix-short").hidden = !mix.short;
  $("mix-tools").hidden = !some && !removed.length;
  $("mix-lock-all").hidden = !some;
  const allLocked = steps.every(s => s.locked);
  setButton($("mix-lock-all"), allLocked ? "lock-open" : "lock", text(allLocked ? "unlockAll" : "lockAll"));
  $("mix-restore").hidden = !removed.length;
  setButton($("mix-restore"), "rotate-ccw", text("mixRestore", removed.length));
  $("mix-curve-box").hidden = !there.length;
  $("mix-curve").replaceChildren(...there.map(curveBar));
  $("mix-story-box").hidden = !there.length;
  $("mix-story").replaceChildren(...mixStory(there).map(line => element("p", line)));

  mixFocus = mixFocus || focusedAction();
  $("mix-list").replaceChildren(...steps.map(mixRow));
  $("mix-empty").hidden = some;
  if (replacing) showChoices(replacing);
  restoreFocus();
  drawPlayer();
}

const findMixRow = path => [...$("mix-list").children].find(li => li.dataset.path === path);

// curveBar is one track in the build-up: as wide as it plays, as high as its
// energy and tempo. Its tooltip points inwards near the sides, to stay in the window.
function curveBar(step, n, all) {
  const place = (n + 0.5) / all.length;
  const side = place < 1 / 3 ? "tooltip-start" : place > 2 / 3 ? "tooltip-end" : "tooltip-center";
  const bar = element("span", undefined, "tooltip tooltip-bottom pointer-events-auto min-w-px rounded-t-xs bg-primary/60 hover:bg-primary " + side);
  bar.style.flex = step.played + " 1 0";
  bar.style.height = Math.round(8 + step.drive * 92) + "%";
  bar.dataset.tip = clock(step.start) + " " + fullName(step.match.track);
  bar.addEventListener("click", () => findMixRow(step.match.track.path).scrollIntoView({ block: "center", behavior: "smooth" }));
  return bar;
}

// mixStory describes the mix in a few sentences: how it runs, and which
// transitions stand out. It only says what the measurements show.
function mixStory(steps) {
  if (!steps.length) return [];
  const highest = (list, value) => list.reduce((best, s) => value(s) > value(best) ? s : best);
  const track = s => s.match.track, song = s => text("quoted", track(s).title);
  const first = steps[0], last = steps[steps.length - 1], peak = highest(steps, s => s.drive);

  const course = [text("storyStart", song(first), track(first).artist, first.drive < 0.35, track(first).intro.seconds > 0)];
  const tempos = steps.map(s => track(s).tempo).filter(Boolean);
  if (tempos.length > 1) course.push(text("storyTempo", number(Math.min(...tempos)), number(Math.max(...tempos))));
  if (peak !== first && peak !== last) course.push(text("storyPeak", song(peak), clock(peak.start)));
  if (last !== first) course.push(text("storyEnd", song(last), track(last).artist, last === peak, track(last).outro.seconds > 0));
  if (steps.length < 3) return [course.join(" ")];

  const transitions = steps.slice(1).map((s, n) => ({ ...s, before: steps[n] })), score = s => s.match.score;
  const best = highest(transitions, score), worst = highest(transitions, s => -score(s));
  const pair = s => [song(s.before), song(s), Math.round(score(s) * 100)];
  const known = transitions.filter(s => s.match.from && s.match.to), about = [];
  if (known.length) about.push(text("storyBlends", known.filter(s => s.match.blends).length, known.length));
  about.push(text("storyBest", ...pair(best)));
  if (score(worst) < score(best)) {
    const m = worst.match, change = m.from && m.to && !m.blends ? Math.round(m.stretch * 100) : 0;
    about.push(text("storyWorst", ...pair(worst), clock(worst.start), change));
  }
  return [course.join(" "), about.join(" ")];
}

function scoreBadge(score, title, className) {
  const badge = element("span", Math.round(score * 100) + "%",
    "flex items-center justify-center rounded-field bg-[hsl(var(--hue)_75%_75%)] font-semibold text-black tabular-nums " + className);
  badge.style.setProperty("--hue", scoreHue(score));
  badge.title = title;
  return badge;
}

// mixButton is a small button with only an icon.
function mixButton(action, name, label, onClick) {
  const b = element("button", undefined, "btn btn-sm btn-square aria-pressed:btn-neutral");
  b.append(icon(name));
  b.title = label;
  b.setAttribute("aria-label", label);
  b.dataset.action = action;
  b.addEventListener("click", onClick);
  return b;
}

function mixRow(step, n) {
  const m = step.match, t = m.track, previous = before(n), li = element("li", undefined,
    "relative border-b border-base-300 not-[.playing]:even:bg-base-200 [&.playing]:bg-primary/15 [&.moving]:opacity-40 " +
    "[&.drop-before]:shadow-[inset_0_3px_var(--color-primary)] [&.drop-after]:shadow-[inset_0_-3px_var(--color-primary)]");
  li.dataset.path = t.path;
  const line = element("div", undefined,
    "grid grid-cols-[1.5rem_2.75rem_minmax(0,1fr)_auto] items-center gap-x-3 px-5 py-2.5 md:grid-cols-[1.5rem_3rem_2.75rem_minmax(0,1fr)_6rem_auto]");

  const grip = element("button", undefined, "flex h-9 cursor-grab touch-none items-center justify-center text-base-content/50 hover:text-base-content");
  grip.append(icon("grip-vertical"));
  grip.title = text("mixMove");
  grip.setAttribute("aria-label", text("mixMoveLabel", n + 1, t.title));
  grip.dataset.action = "move";
  grip.addEventListener("pointerdown", e => startDrag(e, li, n));
  grip.addEventListener("keydown", e => {
    const to = n + (e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0);
    if (to === n) return;
    e.preventDefault();
    moveTrack(n, to);
  });

  const score = previous && !step.missing ? scoreBadge(m.score, text("mixScoreTitle"), "h-9") : element("span");
  const song = element("div"), name = element("p", undefined, "truncate"),
    about = element("p", undefined, "truncate text-base-content/70");
  name.append(element("b", t.title, "font-semibold"), t.artist ? " " + t.artist : "", ...(step.missing ? [] : edgeBadges(t).flatMap(badge => [" ", badge])));
  name.title = fullName(t);
  if (step.missing) {
    about.append(text("mixMissing"));
    about.title = text("mixMissingTitle");
    song.classList.add("opacity-60");
  } else {
    about.append(...keyLabel(t), " · ", previous ? transition(m) : tempo(t) + " BPM");
    if (previous && m.shift) about.append(" · " + text(m.shift > 0 ? "semitoneUp" : "semitoneDown"));
    about.title = about.textContent;
  }
  song.append(name, about);

  const energy = element("div", step.missing ? "" : text("energy"), "text-xs text-base-content/70 max-md:hidden");
  if (!step.missing) energy.append(meter(t.energy, text("energyOf", Math.round(t.energy * 100))));

  const actions = element("div", undefined, "flex items-center gap-1.5"), play = playButton();
  play.title = text(previous ? "mixPlay" : "play");
  play.dataset.action = "play";
  play.addEventListener("click", () => previous ? playTracks([previous.match.track, t], 1) : playTracks([t], 0));
  const lock = mixButton("lock", step.locked ? "lock" : "lock-open", text("mixLock"), () => {
    const list = mixTracks();
    list[n].locked = !list[n].locked;
    saveMix(list);
  });
  lock.setAttribute("aria-pressed", step.locked);
  const replace = mixButton("replace", "replace", text("mixReplace"), () => {
    replacing = replacing === t.path ? null : t.path;
    drawMix();
  });
  replace.setAttribute("aria-expanded", replacing === t.path);
  const matches = mixButton("matches", "list-music", text("openMatches"), () => openMatches(t.path));
  actions.append(...(step.missing ? [lock] : [play, lock, replace, matches]),
    mixButton("remove", "x", text("mixRemove"), () => saveMix(mixTracks().toSpliced(n, 1), [...mix.removed, t.path])));

  line.append(grip, element("span", step.missing ? "" : clock(step.start), "text-right text-base-content/70 tabular-nums max-md:hidden"), score, song, energy, actions);
  li.append(line);
  return li;
}

// moveTrack puts the track at position from at position to. It is locked there,
// so that a new plan does not undo it.
function moveTrack(from, to) {
  const list = mixTracks();
  if (to < 0 || to >= list.length || to === from) return;
  const [track] = list.splice(from, 1);
  list.splice(to, 0, { ...track, locked: true });
  saveMix(list);
}

// startDrag follows the pointer until it is released. Dragging as browsers do it
// themselves differs between the windows of Mac and Windows.
function startDrag(e, li, from) {
  if (e.button) return;
  const grip = e.currentTarget, list = $("mix-list"), scroll = $("mix-scroll");
  let gap = from, y = e.clientY, moved = false; // gap is the number of rows above the line
  const clear = () => { for (const row of list.children) row.classList.remove("drop-before", "drop-after"); };
  const draw = () => {
    const rows = [...list.children];
    gap = rows.filter(row => {
      const box = row.getBoundingClientRect();
      return y > box.top + box.height / 2;
    }).length;
    clear();
    if (gap === from || gap === from + 1) return; // it would stay where it is
    if (gap < rows.length) rows[gap].classList.add("drop-before");
    else rows[gap - 1].classList.add("drop-after");
  };
  const move = e => {
    if (!moved && Math.abs(e.clientY - y) < 4) return; // a click, not a drag
    moved = true;
    y = e.clientY;
    li.classList.add("moving");
    draw();
  };
  const timer = setInterval(() => { // scrolls near the edges, also when the pointer rests
    if (!moved) return;
    const box = scroll.getBoundingClientRect(), edge = 50;
    const by = y < box.top + edge ? -12 : y > box.bottom - edge ? 12 : 0;
    if (!by) return;
    scroll.scrollTop += by;
    draw();
  }, 16);
  const stop = done => {
    clearInterval(timer);
    clear();
    li.classList.remove("moving");
    for (const [name, listener] of Object.entries(listeners)) grip.removeEventListener(name, listener);
    if (done && moved) moveTrack(from, gap > from ? gap - 1 : gap);
  };
  const listeners = {
    pointermove: move,
    pointerup: () => stop(true),
    pointercancel: () => stop(false),
    lostpointercapture: () => stop(false), // also when the list is drawn again
  };
  for (const [name, listener] of Object.entries(listeners)) grip.addEventListener(name, listener);
  grip.setPointerCapture(e.pointerId);
}

// showChoices lists tracks that could replace one, below its row.
async function showChoices(path) {
  const li = findMixRow(path), n = mix.steps.findIndex(s => s.match.track.path === path);
  const box = element("div", undefined, "border-t border-base-300 bg-base-100 px-5 py-3 md:pl-14");
  const search = element("input"), field = element("label", undefined, "input input-sm w-72 max-w-full");
  search.type = "search";
  search.placeholder = text("mixChoose", mix.steps[n].match.track.title);
  search.setAttribute("aria-label", search.placeholder);
  search.dataset.action = "search";
  field.append(icon("search"), search);
  const list = element("ul", undefined, "mt-2");
  box.append(field, list);
  li.append(box);
  const choices = await app().MixChoices(path), known = new Map(tracks.map(t => [t.path, t]));
  if (!box.isConnected) return;

  const draw = () => {
    const words = plain(search.value).split(/\s+/).filter(Boolean);
    const hits = choices.filter(c => {
      const t = known.get(c.path);
      return t && words.every(w => plain([t.title, t.artist, t.key, keyName(t), t.camelot].join(" ")).includes(w));
    });
    list.replaceChildren(...hits.slice(0, 8).map(c => choiceRow(c, known.get(c.path), n)));
    if (!hits.length) list.append(element("li", text("nothingFound"), "py-2 text-base-content/70"));
  };
  search.addEventListener("input", draw);
  search.addEventListener("keydown", e => {
    if (e.key !== "Escape") return;
    replacing = null;
    drawMix();
  });
  draw();
  search.focus({ preventScroll: true });
  li.scrollIntoView({ block: "nearest" });
}

function choiceRow(c, t, n) {
  const li = element("li", undefined, "flex items-center gap-3 border-b border-base-300 py-1.5 last:border-0"),
    song = element("div", undefined, "min-w-0 flex-1"), about = element("p", undefined, "truncate text-base-content/70"),
    name = element("p", undefined, "truncate"), scores = element("div", undefined, "flex shrink-0 gap-1.5 text-xs");
  const previous = before(n);
  if (previous) scores.append(scoreBadge(c.before, text("mixBefore"), "h-7 w-11"));
  if (present(mix.steps.slice(n + 1)).length) scores.append(scoreBadge(c.after, text("mixAfter"), "h-7 w-11"));
  name.append(element("b", t.title, "font-semibold"), t.artist ? " " + t.artist : "", ...edgeBadges(t).flatMap(badge => [" ", badge]));
  name.title = fullName(t);
  about.append(...keyLabel(t), " · " + tempo(t) + " BPM");
  song.append(name, about);
  const play = playButton(), choose = element("button", text("mixUse"), "btn btn-sm");
  play.classList.add("btn-sm");
  play.title = text(previous ? "mixPlay" : "play");
  play.addEventListener("click", () => previous ? playTracks([previous.match.track, t], 1) : playTracks([t], 0));
  choose.addEventListener("click", () => {
    const list = mixTracks();
    list[n] = { path: t.path, locked: true }; // the user picked it, so a new plan keeps it
    replacing = null;
    saveMix(list, mix.removed.filter(path => path !== t.path));
  });
  li.append(scores, song, play, choose);
  return li;
}

$("mix-open").addEventListener("click", openMix);
$("mix-back").addEventListener("click", () => {
  mixOpen = false;
  showScreen();
});
$("mix-form").addEventListener("click", e => {
  const b = e.target.closest("[data-megamix]");
  if (!b) return;
  setMegamix(b.dataset.megamix === "true");
  drawMakeButton();
});
$("mix-form").addEventListener("input", drawMakeButton);
$("mix-form").addEventListener("submit", e => {
  e.preventDefault();
  const o = typedOptions();
  if (!(o.minutes >= 5 && o.minutes <= 600) || !(o.part >= 40 && o.part <= 600)) return mixError(text("mix-options"));
  replacing = null;
  changeMix(() => app().MakeMix(o));
});
$("mix-lock-all").addEventListener("click", () => {
  const locked = !mix.steps.every(s => s.locked);
  saveMix(mixTracks().map(t => ({ ...t, locked })));
});
$("mix-restore").addEventListener("click", () => saveMix(mixTracks(), []));
