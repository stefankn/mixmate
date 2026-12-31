"use strict";

const $ = id => document.getElementById(id);
const app = () => window.go.main.App;

const clock = s => Math.floor(Math.round(s) / 60) + ":" + String(Math.round(s) % 60).padStart(2, "0");

// element makes a tag with text; names from files are never treated as HTML.
function element(tag, text, className) {
  const e = document.createElement(tag);
  if (text !== undefined) e.textContent = text;
  if (className) e.className = className;
  return e;
}

// icon makes one of the Lucide icons in icons.js.
function icon(name) {
  const holder = document.createElement("template");
  holder.innerHTML = '<svg class="size-4 shrink-0" viewBox="0 0 24 24" fill="none" stroke="currentColor" ' +
    'stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + iconShapes[name] + "</svg>";
  return holder.content.firstChild;
}

// setButton changes a button's icon and text. It leaves an unchanged button
// alone, because replacing its contents during a click would lose the click.
function setButton(button, name, text) {
  if (button.textContent === text && button.dataset.icon === name) return;
  button.dataset.icon = name;
  button.replaceChildren(icon(name), text);
}

for (const e of document.querySelectorAll("[data-icon]")) e.prepend(icon(e.dataset.icon));

// translateKey translates "F# minor".
const translateKey = key => key.replace(/major|minor/, word => text(word));
const keyName = t => translateKey(t.key);

const hue = t => (parseInt(t.camelot, 10) - 1) * 30;

function keyLabel(t) {
  // Codes get the Camelot wheel's colours, so neighbouring keys look alike.
  const code = element("span", t.camelot, "badge badge-sm mr-2 w-10 align-top tabular-nums " +
    (t.keySure ? "border-transparent bg-[hsl(var(--hue)_65%_82%)] text-black" : "badge-outline border-base-content/30"));
  code.style.setProperty("--hue", hue(t));
  if (t.keyCorrected) code.title = text("correctedTitle");
  else if (!t.keySure) code.title = text("keyUnsure");
  return [code, keyName(t) + (t.keySure ? "" : "?")];
}

// meter shows a value from 0 to 1 as a bar. It is grey, so that the buttons stand out.
function meter(value, title) {
  const track = element("span", undefined, "block h-1.5 overflow-hidden rounded-full bg-base-300"),
    fill = element("span", undefined, "block h-full rounded-full bg-base-content/50");
  fill.style.width = Math.round(value * 100) + "%";
  track.title = title;
  track.setAttribute("role", "meter");
  track.setAttribute("aria-label", title);
  track.setAttribute("aria-valuenow", Math.round(value * 100));
  track.append(fill);
  return track;
}

// edgeAbout describes a quiet start or end in a few words.
const edgeAbout = (t, edge) => text(edge + "About", clock(t[edge].seconds));

const edgeColors = {
  intro: "badge-primary",
  outro: "badge-secondary",
};

// edgeBadges marks tracks that suit the start or end of a mix.
function edgeBadges(t) {
  return ["intro", "outro"].filter(edge => t[edge].seconds).map(edge => {
    const badge = element("span", text(edge), "badge badge-soft badge-sm shrink-0 align-top " + edgeColors[edge]);
    badge.title = text(edge + "Title", clock(t[edge].seconds), Math.round(t[edge].quieter)) +
      (t[edge].beat ? " " + text("beatFrom", clock(t[edge].beat)) : "");
    return badge;
  });
}

const tempo = t => t.tempo ? number(t.tempo, 1) : "–";
const fullName = t => t.artist ? t.artist + " – " + t.title : t.title;

function row(t) {
  const tr = element("tr", undefined, "hover:bg-base-300!");
  tr.dataset.path = t.path;
  const title = element("td", undefined, "truncate pl-5 font-medium"), artist = element("td", t.artist, "truncate"),
    key = element("td"), keyLine = element("div", undefined, "flex items-center"), energy = element("td", undefined, "max-md:hidden");
  const name = element("div", undefined, "flex items-center gap-2");
  const badges = element("span", undefined, "flex shrink-0 gap-1 max-md:hidden"); // a small window needs the room for titles
  badges.append(...edgeBadges(t));
  name.append(element("button", t.title, "min-w-0 truncate"), badges); // a button, so the keyboard can open it too
  title.append(name);
  title.title = t.title;
  artist.title = t.artist;
  const [code, keyText] = keyLabel(t);
  code.classList.add("shrink-0");
  keyLine.append(code, element("span", keyText, "truncate"));
  key.append(keyLine);
  energy.append(meter(t.energy, text("energyOf", Math.round(t.energy * 100))));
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

// wanted is which of the intro and outro filters are on. With both on, either
// will do.
const wanted = { intro: false, outro: false };

function found(t, words) {
  if ((wanted.intro || wanted.outro) && !(wanted.intro && t.intro.seconds) && !(wanted.outro && t.outro.seconds)) return false;
  const text = plain([t.title, t.artist, t.key, keyName(t), t.camelot].join(" "));
  return words.every(w => text.includes(w));
}

const searchWords = () => plain($("search").value).split(/\s+/).filter(Boolean);

function drawTracks() {
  const words = searchWords();
  const visible = sorted(tracks.filter(t => found(t, words)));
  const now = JSON.stringify([visible, sorting]);
  if (now === drawn) return; // keeps focus and scrolling steady
  drawn = now;
  for (const th of document.querySelectorAll("th[data-sort]")) {
    th.querySelector("svg")?.remove();
    if (th.dataset.sort === sorting.by) {
      th.setAttribute("aria-sort", sorting.up ? "ascending" : "descending");
      th.querySelector("button").append(icon(sorting.up ? "arrow-up" : "arrow-down"));
    } else {
      th.removeAttribute("aria-sort");
    }
  }
  $("tracks").querySelector("tbody").replaceChildren(...visible.map(row));
  $("nothing").hidden = !tracks.length || visible.length > 0;
}

function progressText(s) {
  if (!s.busy) return text("stopped");
  if (!s.total) return text("looking");
  if (!s.done) return text("preparing", s.total);
  return text("analysed", s.done, s.total);
}

// showScreen shows the projects, or the matches, the mix or the library of the open
// project. The matches of a track in the mix lie on top of it, so Back returns to the
// mix. Without projects there is only the welcome screen.
function showScreen() {
  const list = projects.length > 0 && (projectsOpen || !project), inside = project !== 0 && !list;
  $("welcome").hidden = list || inside;
  $("projects").hidden = !list;
  $("matches").hidden = !inside || !matchesOpen() || !chosen;
  $("mix").hidden = !inside || !mixOpen || !$("matches").hidden;
  $("library").hidden = !inside || mixOpen || !$("matches").hidden;
}

// drawFolders lists the folders in their window. The rows stay while the folders are
// the same, so an analysis that counts on does not disturb a click.
let foldersDrawn = "";
function drawFolders(folders) {
  const list = $("folder-list"), now = JSON.stringify([folders.map(f => f.path), language]);
  if (now !== foldersDrawn) {
    foldersDrawn = now;
    list.replaceChildren(...folders.map(f => {
      const li = element("li", undefined, "flex items-center gap-3 border-b border-base-300 py-3 last:border-0"),
        about = element("div", undefined, "min-w-0 flex-1"), remove = element("button", undefined, "btn btn-sm");
      setButton(remove, "x", text("removeFolder"));
      remove.setAttribute("aria-label", text("removeFolderLabel", f.name));
      remove.addEventListener("click", async () => {
        remove.disabled = true; // it may wait for the tracks in progress
        try {
          await app().RemoveFolder(f.path);
        } finally {
          remove.disabled = false;
          changed();
        }
      });
      const path = element("p", f.path, "text-xs wrap-anywhere text-base-content/70 select-text");
      about.append(element("p", f.name, "truncate font-semibold"), path, element("p", undefined, "mt-1"));
      li.append(about, remove);
      return li;
    }));
  }
  folders.forEach((f, n) => {
    const status = list.children[n].querySelector("div > p:last-child");
    status.textContent = f.problem.code ? text(f.problem.code) : text("ready", f.tracks);
    status.title = f.problem.details;
    status.classList.toggle("text-error", f.problem.code !== "");
  });
}

// drawUpdate shows the links to a newer version, if there is one.
function drawUpdate(update) {
  for (const link of document.querySelectorAll("[data-update]")) {
    link.hidden = !update.version;
    if (link.hidden) continue;
    link.href = update.url;
    link.title = text("updateTitle");
    link.querySelector("span").textContent = text("update", update.version);
    link.setAttribute("aria-label", text("update", update.version));
  }
}

function show(s) {
  if (s.language !== language) {
    setLanguage(s.language);
    drawn = ""; // draw the list again
    if (matchesOpen()) loadMatches(false);
    if (mixOpen) loadMix(false);
    drawPlayer();
  }
  if (s.project !== project) resetProject();
  project = s.project;
  projects = s.projects;
  drawProjects();
  drawUpdate(s.update);
  showScreen();
  const some = s.folders.length > 0, trouble = s.folders.filter(f => f.problem.code);
  $("name").textContent = $("name").title = s.name;
  $("no-folders").hidden = some;
  // One folder shows its path, several only their names.
  $("folder").textContent = s.folders.map(f => s.folders.length === 1 ? f.path : f.name).join(", ");
  $("folder").title = s.folders.map(f => f.path).join("\n");
  $("summary").textContent = s.tracks.length ? text("ready", s.tracks.length) : "";
  $("folder-trouble").hidden = !trouble.length;
  $("folder-trouble").textContent = text("folderTrouble", trouble.length);
  $("folders-progress").textContent = s.problem.code ? text(s.problem.code) : s.busy || s.halted ? progressText(s) : "";
  drawFolders(s.folders);

  $("scan").hidden = !some || s.busy || s.halted;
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
  setButton(cancel, s.busy ? "x" : "play", text(s.busy ? "cancel" : "resume"));
  cancel.dataset.do = s.busy ? "Cancel" : "Scan";

  // With tracks to use, the header and the window with folders are enough to show that
  // a folder has a problem.
  const problem = s.problem.code || s.tracks.length || !trouble.length ? s.problem : trouble[0].problem;
  $("problem").hidden = !problem.code;
  $("problem-text").textContent = problem.code ? text(problem.code) : "";
  $("problem-details").textContent = problem.details;
  $("problem").querySelector("details").hidden = !problem.details;

  $("failures").hidden = !s.failures.length;
  $("failures-title").textContent = text("skipped", s.failures.length);
  $("failures").querySelector("ul").replaceChildren(...s.failures.map(f => {
    const li = element("li", f.name + " "), why = element("span", text(f.reason), "text-base-content/70");
    why.title = f.details;
    li.append(why);
    return li;
  }));

  $("tracks").hidden = $("find").hidden = !s.tracks.length;
  if (mixOpen && JSON.stringify(tracks) !== JSON.stringify(s.tracks)) loadMix(false);
  tracks = s.tracks;
  busy = s.busy;
  drawTracks();
  drawView();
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

for (const select of document.querySelectorAll("select[data-language]"))
  select.addEventListener("change", async () => {
    await app().SetLanguage(select.value).catch(() => {}); // it still changes until a restart
    show(await app().State());
  });

for (const b of document.querySelectorAll("[data-folders]"))
  b.addEventListener("click", () => $("folders").showModal());

for (const b of document.querySelectorAll("[data-about]"))
  b.addEventListener("click", async () => {
    const { version, licenses } = await app().About();
    $("about-version").textContent = version ? text("version", version) : text("testVersion");
    $("about-licenses").hidden = !licenses;
    $("about-licenses").open = false;
    $("about-licenses").querySelector("pre").textContent = licenses;
    $("about").showModal();
  });

for (const b of document.querySelectorAll("[data-close]"))
  b.addEventListener("click", () => b.closest("dialog").close());

// Links open in the browser; in the app they would replace the page.
document.addEventListener("click", e => {
  const link = e.target.closest("a[href]");
  if (!link) return;
  e.preventDefault();
  window.runtime.BrowserOpenURL(link.href);
});

$("search").addEventListener("input", () => {
  drawTracks();
  drawView();
});

for (const b of document.querySelectorAll("[data-edge]"))
  b.addEventListener("click", () => {
    const edge = b.dataset.edge;
    wanted[edge] = !wanted[edge];
    b.setAttribute("aria-pressed", wanted[edge]);
    drawTracks();
    drawView();
  });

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
