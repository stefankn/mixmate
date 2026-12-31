"use strict";

// The projects screen lists the projects. Each has its own folders and mix.
let projectsOpen = false, projects = [], project = 0, projectsDrawn = "";
let editing = 0; // the project in the window for renaming or deleting

// drawProjects draws the list again only on a change, so a menu stays open.
function drawProjects() {
  const now = JSON.stringify([projects, language]);
  if (now === projectsDrawn) return;
  projectsDrawn = now;
  $("project-list").replaceChildren(...projects.map(projectRow));
}

function projectRow(p) {
  const li = element("li", undefined, "flex items-center gap-3 border-b border-base-300 px-5 py-3 even:bg-base-200"),
    about = element("div", undefined, "min-w-0 flex-1"),
    folders = element("p", (p.paths.length === 1 ? p.paths[0] : p.folders.join(", ")) || text("noFolders"), "truncate text-xs text-base-content/70"),
    size = element("p", undefined, "mt-1.5 flex flex-wrap gap-1.5");
  // The normal text colour, because the badge colours are too light to read in light mode.
  if (p.tracks) size.append(element("span", text("trackCount", p.tracks), "badge badge-soft badge-info badge-sm text-base-content"));
  size.append(p.length ? element("span", text("mixOf", clock(p.length)), "badge badge-soft badge-success badge-sm text-base-content")
    : element("span", text("noMix"), "badge badge-soft badge-warning badge-sm text-base-content"));
  folders.title = p.paths.join("\n");
  const title = element("h2", undefined, "flex text-base font-semibold"),
    name = element("button", p.name, "min-w-0 cursor-pointer truncate hover:underline");
  name.title = p.name;
  title.append(name);
  about.append(title, folders, size);
  const open = element("button", text("openProject"), "btn btn-primary btn-soft btn-sm");
  open.setAttribute("aria-label", text("openProjectLabel", p.name));
  for (const b of [name, open]) b.addEventListener("click", () => leaveProjects(b, () => app().OpenProject(p.id)));
  li.append(about, open, projectMenu(p));
  return li;
}

function projectMenu(p) {
  const menu = element("details", undefined, "project-menu dropdown dropdown-end"), summary = element("summary", undefined, "btn btn-sm btn-square"),
    list = element("ul", undefined, "menu dropdown-content z-10 mt-1 w-48 rounded-box border border-base-300 bg-base-100 p-2 shadow-lg");
  summary.append(icon("ellipsis"));
  summary.title = text("more");
  summary.setAttribute("aria-label", text("moreLabel", p.name));
  const choice = (name, label, onClick) => {
    const li = element("li"), b = element("button");
    b.append(icon(name), element("span", label));
    b.addEventListener("click", onClick);
    li.append(b);
    list.append(li);
  };
  choice("pencil", text("renameProject"), () => openRename(p));
  choice("copy", text("duplicateProject"), () => app().DuplicateProject(p.id).finally(changed));
  choice("trash", text("deleteProject"), () => {
    editing = p.id;
    $("delete-title").textContent = text("deleteTitle", p.name);
    $("delete").showModal();
  });
  menu.append(summary, list);
  return menu;
}

function openRename(p) {
  editing = p.id;
  $("rename-name").value = p.name;
  $("rename").showModal();
  $("rename-name").select();
}

// leaveProjects waits for a call that opens a project and then shows it. The app may
// first have to finish the tracks that it is analysing.
async function leaveProjects(button, call) {
  $("projects").inert = true;
  $("projects").setAttribute("aria-busy", "true");
  try {
    if (await call() !== false) projectsOpen = false;
    show(await app().State());
  } finally {
    $("projects").inert = false;
    $("projects").removeAttribute("aria-busy");
    if (projectsOpen) button.focus();
  }
}

// resetProject forgets what belonged to the project that was open before.
function resetProject() {
  trail.length = 0;
  asked++; // answers that are still under way no longer count
  mixTurn++;
  chosen = mix = replacing = mixFocus = null;
  mixOpen = false;
  mixDrawn = mapDrawn = placedFor = "";
  places = new Map();
  $("map-dots").replaceChildren();
  $("folders").close();
  $("search").value = "";
  for (const b of document.querySelectorAll("[data-edge]")) {
    wanted[b.dataset.edge] = false;
    b.setAttribute("aria-pressed", false);
  }
  $("list-view").scrollTop = 0;
  clearPlayer();
}

$("projects-open").addEventListener("click", () => {
  projectsOpen = true;
  showScreen();
});
$("project-new").addEventListener("click", () => leaveProjects($("project-new"), () => app().NewProject()));

$("name-edit").addEventListener("click", () => openRename(projects.find(p => p.id === project)));
$("rename-form").addEventListener("submit", async e => {
  const name = $("rename-name").value.trim();
  if (!name) return e.preventDefault(); // the window stays open
  await app().RenameProject(editing, name);
  changed();
});
$("delete-now").addEventListener("click", async () => {
  await app().DeleteProject(editing);
  changed();
});

// A menu closes after a choice, a click elsewhere and Escape.
document.addEventListener("click", e => {
  for (const menu of document.querySelectorAll(".project-menu[open]"))
    if (!menu.contains(e.target) || e.target.closest("li button")) menu.open = false;
});
$("project-list").addEventListener("keydown", e => {
  const menu = e.target.closest(".project-menu[open]");
  if (e.key !== "Escape" || !menu) return;
  menu.open = false;
  menu.querySelector("summary").focus();
});
