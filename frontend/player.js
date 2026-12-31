"use strict";

// The player holds one or two tracks and switches between them. Each keeps its
// own position, so going back and forth compares the same two moments.
const player = { sides: [], active: 0, turn: 0 };

const sideNow = () => player.sides[player.active];

// playTracks loads the tracks and starts the one at position active.
async function playTracks(list, active) {
  const same = list.length === player.sides.length && list.every((t, i) => t.path === player.sides[i].track.path);
  if (!same) {
    const old = player.sides;
    player.sides = list.map(t => old.find(s => s.track.path === t.path) || side(t));
    for (const s of old) if (!player.sides.includes(s)) discard(s);
  }
  await switchTo(active);
}

// playFrom plays a track from a moment. If it is already in the player, the other
// track stays there too.
function playFrom(track, seconds) {
  const at = player.sides.findIndex(s => s.track.path === track.path);
  const playing = at < 0 ? playTracks([track], 0) : switchTo(at);
  const s = sideNow();
  s.start = seconds; // for when it is still loading
  if (s.audio.readyState) s.audio.currentTime = seconds;
  drawPlayer();
  return playing;
}

const positionOf = s => s.audio.readyState ? s.audio.currentTime : s.start;

function side(track) {
  const s = { track, audio: new Audio(), url: "", failed: false, start: track.highlight };
  s.audio.addEventListener("timeupdate", drawPlayer);
  s.audio.addEventListener("play", drawPlayer);
  s.audio.addEventListener("pause", drawPlayer);
  s.ready = load(s);
  return s;
}

// The file is loaded into memory, because the window can't stream it from the
// app and still jump around in it.
async function load(s) {
  try {
    const response = await fetch("/audio?path=" + encodeURIComponent(s.track.path));
    if (!response.ok) throw new Error(response.status);
    const blob = await response.blob();
    if (s.discarded) return;
    s.url = URL.createObjectURL(blob);
    await new Promise((resolve, reject) => {
      s.audio.addEventListener("loadedmetadata", resolve, { once: true });
      s.audio.addEventListener("error", reject, { once: true });
      s.audio.src = s.url;
    });
    s.audio.currentTime = s.start;
  } catch {
    s.failed = true;
  }
}

function discard(s) {
  s.discarded = true;
  s.audio.pause();
  s.audio.removeAttribute("src");
  if (s.url) URL.revokeObjectURL(s.url);
}

function clearPlayer() {
  player.turn++;
  player.sides.forEach(discard);
  player.sides = [];
  player.active = 0;
  drawPlayer();
}

async function switchTo(active) {
  const turn = ++player.turn; // a later click wins from a slow load
  player.sides.forEach((s, i) => { if (i !== active) s.audio.pause(); });
  player.active = active;
  drawPlayer();
  const s = sideNow();
  await s.ready;
  if (turn !== player.turn || s.discarded) return;
  if (!s.failed) await s.audio.play().catch(() => {});
  drawPlayer();
}

function togglePlay() {
  const s = sideNow();
  if (!s) return;
  if (s.audio.paused) switchTo(player.active);
  else s.audio.pause();
}

function drawPlayer() {
  const s = sideNow();
  $("player").hidden = !s;
  if (!s) return;
  // Replacing the icon during a click would lose the click, so only do it on a change.
  const toggle = $("toggle"), action = s.audio.paused ? "play" : "pause";
  if (toggle.dataset.icon !== action) {
    toggle.dataset.icon = action;
    toggle.replaceChildren(icon(action));
  }
  toggle.title = text(action);
  toggle.setAttribute("aria-label", text(action));
  document.querySelectorAll("#sides button").forEach((b, i) => {
    const other = player.sides[i];
    b.hidden = !other;
    if (!other) return;
    b.textContent = fullName(other.track);
    b.title = b.textContent;
    b.setAttribute("aria-pressed", i === player.active);
  });
  $("seek").max = s.audio.duration || s.track.duration;
  $("seek").value = s.audio.currentTime;
  $("time").textContent = s.failed ? text("cantPlay") : clock(s.audio.currentTime) + " / " + clock(s.track.duration);
  drawPlayhead();
  for (const li of document.querySelectorAll("#list > li, #mix-list > li"))
    li.classList.toggle("playing", player.sides.length === 2 && li.dataset.path === player.sides[1].track.path);
}

$("toggle").addEventListener("click", togglePlay);
$("sides").addEventListener("click", e => {
  const b = e.target.closest("button");
  if (b) switchTo(Number(b.dataset.side));
});
$("seek").addEventListener("input", () => { sideNow().audio.currentTime = Number($("seek").value); });

document.addEventListener("keydown", e => {
  if (e.metaKey || e.ctrlKey || e.altKey || !player.sides.length || e.target.matches("select, input:not([type=range], [type=checkbox])")) return;
  if (e.code === "Space" && !e.target.closest("button, input[type=checkbox], summary")) togglePlay();
  else if (e.key === "s" && player.sides.length === 2) switchTo(1 - player.active);
  else return;
  e.preventDefault();
});
