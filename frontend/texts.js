"use strict";

// All text in the interface. Both languages must have the same names. Go sends
// codes, such as "no-music", that are looked up here.
const texts = {
  nl: {
    language: "Taal",
    welcomeTitle: "Vind nummers die bij elkaar passen",
    welcomeText: "Kies de map met je muziek. Mixmate luistert naar elk nummer en bepaalt het tempo, de toonsoort, de energie en de klank. Je muziek blijft op deze computer en wordt nooit aangepast.",
    chooseFolder: "Kies muziekmap",
    scan: "Zoek nieuwe muziek",
    changeFolder: "Andere map",
    ready: n => count(n, "nummer", "nummers") + " klaar",

    stopped: "Gestopt. De nummers hieronder kun je al gebruiken.",
    looking: "Muziek zoeken…",
    preparing: n => "Analyse van " + count(n, "nummer", "nummers") + " voorbereiden…",
    analysed: (done, total) => number(done) + " van " + count(total, "nummer", "nummers") + " geanalyseerd",
    cancel: "Annuleren",
    resume: "Doorgaan",
    skipped: n => count(n, "bestand", "bestanden") + " overgeslagen",

    searchHint: "Zoek op titel, artiest of toonsoort",
    searchLabel: "Zoek in je nummers",
    clickHint: "Klik op een nummer om te zien wat erbij past",
    mapHint: "Wat op elkaar lijkt, staat dicht bij elkaar. Kleur is de toonsoort; een open rondje is onzeker.",
    mapWait: "Kaart maken…",
    viewLabel: "Weergave",
    list: "Lijst",
    map: "Kaart",
    nothingFound: "Geen nummers gevonden.",
    title: "Titel",
    artist: "Artiest",
    bpm: "BPM",
    key: "Toonsoort",
    energy: "Energie",
    length: "Duur",
    major: "majeur",
    minor: "mineur",
    keyUnsure: "Mixmate is niet zeker van deze toonsoort",
    energyOf: n => "Energie vergeleken met je andere nummers: " + n + " van 100",

    back: "Terug",
    play: "Afspelen",
    pause: "Pauze",
    showFile: "Toon bestand",

    correct: "Corrigeer",
    correctTitle: "Klopt het tempo of de toonsoort niet? Pas het hier aan",
    corrected: "gecorrigeerd",
    correctedTitle: "Door jou gecorrigeerd",
    tempoBpm: "Tempo (BPM)",
    half: "Helft",
    double: "Dubbel",
    save: "Bewaar",
    useMeasured: "Gebruik gemeten waarden",
    measuredAs: key => "Gemeten: " + key,
    tempoRange: "Vul een tempo in van 30 tot 300 BPM.",
    "correction-save": "Mixmate kan je correctie niet opslaan. Probeer het opnieuw.",

    sound: "Klank",
    tempo: "Tempo",
    hideTempoChanges: "Verberg tempowissels",
    reset: "Herstel",
    optionsLabel: "Wat het zwaarst telt",
    helpTitle: "Zo werken de schuifregelaars",
    helpIntro: "Elke match krijgt een score voor vier onderdelen. Met de schuifregelaars bepaal je hoe zwaar elk onderdeel telt. De lijst wordt meteen opnieuw gesorteerd. Bij 0% telt een onderdeel niet mee.",
    helpSound: "hoeveel de nummers op elkaar lijken, zoals in stijl en instrumenten.",
    helpKey: "hoe goed de toonsoorten samengaan, zodat melodieën niet botsen.",
    helpTempo: "hoe weinig je hoeft te versnellen of vertragen.",
    helpEnergy: "hoe dicht ze bij elkaar liggen in volume, helderheid en ritme.",
    helpBars: "De balkjes bij elke match tonen de vier scores. Hoe langer het balkje, hoe beter het past.",

    noneInTempo: "Geen enkel nummer ligt dicht genoeg bij dit tempo. Zet ‘Verberg tempowissels’ uit om de andere te zien.",
    noneAtAll: "Er is nog niets om mee te vergelijken. Voeg meer muziek toe aan je map.",
    tempoUnknown: "Tempo onbekend",
    transition: (blends, percent, from, to) => (blends ? "Vloeiend" : "Tempowissel") + `, ${percent}%: ${from} naar ${to} BPM`,
    halfOf: tempo => ` (helft van ${tempo})`,
    doubleOf: tempo => ` (dubbele van ${tempo})`,
    semitoneUp: "½ toon hoger",
    semitoneDown: "½ toon lager",
    soundScore: "Hoeveel ze op elkaar lijken, vergeleken met je andere nummers",
    keyScore: "Hoe goed de toonsoorten samengaan",
    tempoScore: "Hoe weinig het tempo hoeft te veranderen",
    energyScore: "Hoe dicht ze bij elkaar liggen in energie",
    playMatch: "Speel dit nummer af, klaar om te wisselen met het gekozen nummer",
    matches: "Matches",
    openMatches: "Bekijk wat bij dit nummer past",
    worksWell: "Past goed",
    worksBadly: "Past niet",

    player: "Speler",
    switchTracks: "Wissel tussen de twee nummers",
    position: "Positie",
    cantPlay: "Speelt niet af",
    details: "Details",

    "library-open": "Mixmate kan de bibliotheek niet openen. Start de app opnieuw op, of je computer als dat niet helpt.",
    "library-read": "Mixmate kan de bibliotheek niet lezen.",
    "ratings-read": "Mixmate kan je beoordelingen niet lezen.",
    "folder-dialog": "Het venster om een map te kiezen kon niet worden geopend. Probeer het opnieuw.",
    "folder-save": "Mixmate kan je keuze voor deze map niet opslaan.",
    "folder-closed": "Mixmate kan deze map niet openen. Controleer of de map nog bestaat en of Mixmate erin mag kijken.",
    "folder-missing": "Deze map is niet te vinden. Staat de map op een externe schijf? Sluit die dan aan en probeer het opnieuw.",
    "no-music": "Er staat geen muziek in deze map. Mixmate werkt met MP3-, WAV- en FLAC-bestanden.",
    "app-incomplete": "Er ontbreekt een onderdeel van Mixmate, waardoor muziek analyseren niet lukt. Installeer de app opnieuw.",
    "results-save": "Mixmate kan de resultaten niet opslaan. Controleer of je schijf niet vol is.",
    "file-damaged": "Het bestand is beschadigd of geen echt muziekbestand.",
    "file-closed": "Het bestand kon niet worden geopend.",
    "file-short": "Het nummer is te kort.",
  },

  en: {
    language: "Language",
    welcomeTitle: "Find tracks that fit together",
    welcomeText: "Choose the folder with your music. Mixmate listens to every track and works out its tempo, key, energy and sound. Your music stays on this computer and is never changed.",
    chooseFolder: "Choose music folder",
    scan: "Check for new music",
    changeFolder: "Change folder",
    ready: n => count(n, "track", "tracks") + " ready",

    stopped: "Stopped. The tracks below are ready to use.",
    looking: "Looking for music…",
    preparing: n => "Getting ready to analyse " + count(n, "track", "tracks") + "…",
    analysed: (done, total) => "Analysed " + number(done) + " of " + count(total, "track", "tracks"),
    cancel: "Cancel",
    resume: "Continue",
    skipped: n => count(n, "file was", "files were") + " skipped",

    searchHint: "Search by title, artist or key",
    searchLabel: "Search your tracks",
    clickHint: "Click a track to see what fits with it",
    mapHint: "Tracks that sound alike are close together. Colour is the key; an open dot is uncertain.",
    mapWait: "Making the map…",
    viewLabel: "View",
    list: "List",
    map: "Map",
    nothingFound: "No tracks match your search.",
    title: "Title",
    artist: "Artist",
    bpm: "BPM",
    key: "Key",
    energy: "Energy",
    length: "Length",
    major: "major",
    minor: "minor",
    keyUnsure: "Mixmate isn't sure about this key",
    energyOf: n => "Energy compared with your other tracks: " + n + " of 100",

    back: "Back",
    play: "Play",
    pause: "Pause",
    showFile: "Show file",

    correct: "Correct",
    correctTitle: "Is the tempo or key wrong? Change it here",
    corrected: "corrected",
    correctedTitle: "Corrected by you",
    tempoBpm: "Tempo (BPM)",
    half: "Half",
    double: "Double",
    save: "Save",
    useMeasured: "Use measured values",
    measuredAs: key => "Measured: " + key,
    tempoRange: "Enter a tempo from 30 to 300 BPM.",
    "correction-save": "Mixmate can't save your correction. Please try again.",

    sound: "Sound",
    tempo: "Tempo",
    hideTempoChanges: "Hide tempo changes",
    reset: "Reset",
    optionsLabel: "What matters most",
    helpTitle: "How the sliders work",
    helpIntro: "Each match gets a score for four things. The sliders set how much each one counts, and the list is sorted again as you drag. At 0% it doesn't count at all.",
    helpSound: "how alike the tracks sound, such as their style and instruments.",
    helpKey: "how well the keys go together, so melodies don't clash.",
    helpTempo: "how little you need to speed up or slow down.",
    helpEnergy: "how close they are in loudness, brightness and rhythm.",
    helpBars: "The bars next to each match show its four scores. A longer bar is a better fit.",

    noneInTempo: "No track is close enough in tempo. Turn off “Hide tempo changes” to see the others.",
    noneAtAll: "There is nothing to compare with yet. Add more music to your folder.",
    tempoUnknown: "Tempo unknown",
    transition: (blends, percent, from, to) => (blends ? "Blend" : "Tempo change") + `, ${percent}%: ${from} to ${to} BPM`,
    halfOf: tempo => ` (half of ${tempo})`,
    doubleOf: tempo => ` (double of ${tempo})`,
    semitoneUp: "try a semitone up",
    semitoneDown: "try a semitone down",
    soundScore: "How alike they sound, compared with your other tracks",
    keyScore: "How well the keys go together",
    tempoScore: "How little the tempo has to change",
    energyScore: "How close they are in energy",
    playMatch: "Play this track, ready to switch to the chosen one",
    matches: "Matches",
    openMatches: "See what fits with this track",
    worksWell: "Works well",
    worksBadly: "Doesn't work",

    player: "Player",
    switchTracks: "Switch between the two tracks",
    position: "Position",
    cantPlay: "Can't play",
    details: "Details",

    "library-open": "Mixmate can't open its library. Restart the app, or restart your computer if that doesn't help.",
    "library-read": "Mixmate can't read its library.",
    "ratings-read": "Mixmate can't read your ratings.",
    "folder-dialog": "The folder window could not be opened. Please try again.",
    "folder-save": "Mixmate can't save your choice of folder.",
    "folder-closed": "Mixmate can't open this folder. Check that it still exists and that Mixmate may read it.",
    "folder-missing": "This folder can't be found. If it's on an external drive, connect it and try again.",
    "no-music": "There is no music in this folder. Mixmate can use MP3, WAV and FLAC files.",
    "app-incomplete": "A part of Mixmate is missing, so it can't analyse music. Install the app again.",
    "results-save": "Mixmate can't save its results. Check that your disk isn't full.",
    "file-damaged": "The file is damaged or not a real music file.",
    "file-closed": "The file could not be opened.",
    "file-short": "The track is too short.",
  },
};

let language = ""; // set by the first State

// text returns a text in the current language.
function text(name, ...values) {
  const found = texts[language || "en"][name];
  return typeof found === "function" ? found(...values) : found;
}

// number writes a number as the language does: 104,0 in Dutch, 104.0 in English.
function number(n, decimals = 0, most = decimals) {
  return n.toLocaleString(language || "en", { minimumFractionDigits: decimals, maximumFractionDigits: most });
}

const count = (n, one, many) => number(n) + " " + (n === 1 ? one : many);

// setLanguage fills in the fixed text of the page. An icon in front stays.
function setLanguage(name) {
  language = name;
  document.documentElement.lang = name;
  for (const e of document.querySelectorAll("[data-text]"))
    e.replaceChildren(...e.querySelectorAll(":scope > svg"), text(e.dataset.text));
  for (const e of document.querySelectorAll("[data-label]")) e.setAttribute("aria-label", text(e.dataset.label));
  for (const e of document.querySelectorAll("[data-title]")) e.title = text(e.dataset.title);
  $("search").placeholder = text("searchHint");
  for (const e of document.querySelectorAll("select[data-language]")) e.value = name;
}
