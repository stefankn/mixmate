# Mixmate

A Go desktop app that analyses local music folders and shows which tracks fit
together in a megamix. Mixing itself stays in Ableton. It is for Stefan and
friends, not for sale.

The full plan, with six build steps, is a private document:
https://claude.ai/artifact/NMXt3wVdpuDSbHfY269PCb. Work through the steps in
order and stop after each one so Stefan can check the result. Record decisions
and findings here; keep the plan in line with them.

## Status (31 December 2026)

- Step 1, prove the model in Go: done, on macOS and Windows.
- Step 2, find good matches: done. Stefan agreed on 28 December 2026 that the
  listening test is good enough, although the known pairs are not all in the
  top 10. Ratings from the app are the next source for tuning.
- Step 3, build the app: done. Stefan confirmed on 28 December 2026 that the
  preview, "Show file", the corrections and the map work.
- Step 4, package for friends: done. Version 0.1.0 is on GitHub since 29 December
  2026, and Stefan confirmed that it works on macOS and Windows.
- Extra, requested by Stefan before step 5: plan a mix automatically. The planner, its
  commands and the screen in the app are built. Stefan still has to try the screen.
- Extra, requested by Stefan on 29 December 2026: show where a track has vocals. Built,
  above the matches of a track, with a waveform. Stefan likes the vocals; the
  waveform still has to be tried. Matching and planning do not
  use it yet.
- Extra, requested by Stefan on 31 December 2026: several folders used together. Done;
  Stefan checked the window with folders.
- Extra, requested by Stefan on 31 December 2026: projects. Built; Stefan still has to try
  the screen and see how it looks.
- Extra, requested by Stefan on 31 December 2026: show that a newer version is available.
  Built; Stefan still has to see how it looks.

## Commands

The commands are in the `justfile`; `just` lists them. The Wails version is pinned
there and in `go.mod`; keep them the same.

```
just setup              # download the models and ONNX Runtime
just run                # build the app and open it; just build only builds
just package            # zip the app for this computer in dist/
just release 0.1.0      # tag and push; GitHub then makes a draft release
just test               # vet and all tests
just css                # rebuild frontend/style.css
just icons              # rebuild frontend/icons.js after adding an icon
just logo               # rebuild the app icons after changing frontend/logo.svg
just analyze <folder>   # print the top 10 per track; default testdata/tracks
just pairs <folder>     # ranks of known pairs
just listen <folder>    # blind listening test in .mixmate/
just plan <folder> 60   # plan a mix of 60 minutes
just megamix <folder> 60 90  # the same with 90 seconds of each song
just vocals <folder>    # where each track has vocals, checked against stems
just reference-setup    # Essentia, a developer tool only; needs Python 3.14
just reference          # spectrograms, embeddings, tempo and key from Essentia
```

## Rules

- Raise `AnalysisVersion` in `internal/library` when a change alters stored
  results. Scoring happens on demand and does not need it.
- After making changes, end the reply with a commit message that covers everything
  uncommitted. Stefan commits; do not commit or push unless asked.
- Never write to music files, and never commit music or anything made from it
  (`testdata/tracks`, `testdata/reference/local`). No audio leaves the computer.
- The packages in `internal/` must not depend on the interface.
- A damaged file is recorded and skipped; it never stops a scan.
- `onnxruntime_go`, the library in `tools/fetch` and the Python package must use
  the same ONNX Runtime version. Now: wrapper v1.38.1 with runtime 1.31.0.
- Cosine similarity is not a percentage; never show it as one. The percentage in the
  match list is the total score.

## Decisions

- **The interface is HTML and JavaScript with Tailwind CSS and DaisyUI**, in
  `frontend/`, without npm or a JavaScript framework. Stefan asked for both on
  28 December 2026. `app.go` holds the logic and knows nothing about windows, so
  it is tested without one; `main.go` connects it to Wails.
- **`frontend/style.css` is generated; do not edit it.** Use classes in the HTML
  and JavaScript, and change colours in `styles/app.css`. `tools/css` builds it
  with the standalone Tailwind program and DaisyUI's plugin file, both pinned by
  checksum. `wails build` runs it too. Commit the result, so that tests and GitHub
  work without Tailwind. Write class names out in full, or Tailwind misses them.
- **Pink (primary) is for actions, neutral for what is switched on**, such as the kind of
  mix, a lock or a filter: `aria-pressed:btn-neutral`. `styles/app.css` sets
  neutral to a grey, because DaisyUI's is too heavy in light mode and invisible in dark. The
  bars in rows are grey too; only the build-up of a mix is pink. Intros are pink and outros
  blue (secondary), in their labels and in the waveform.
- **Use DaisyUI's components** where they fit, following the skill in `.claude/skills`:
  `alert` for messages, `collapse` for sections that open and close. The scale of the
  percentages and the colours of the keys are fixed on purpose.
- **Icons come from Lucide** (https://lucide.dev), which Stefan chose. Add a name
  in `tools/icons`, run it, and use `icon("name")` or `data-icon="name"`. The
  generated `frontend/icons.js` is committed. Buttons keep their text, except in
  match rows in a small window. Play buttons are larger, round and only have an
  icon, at Stefan's request; their label is in `title` and `aria-label`. The same goes for the back
  buttons, which are square. `frontend/lucide-license.txt` must ship with the
  app; the About window credits Lucide too.
- **The logo is `frontend/logo.svg`**: a waveform in the shape of an M, in which
  one track blends into the next. `tools/logo` makes `build/appicon.png` (Mac, with
  a margin) and `build/windows/icon.ico` from it; do not edit those.
- **Releases are made by GitHub Actions, without GoReleaser.** Each system builds its
  own package, because of cgo, and GoReleaser only combines those in its paid
  version. `tools/package` does the work, also for `just package`. The version comes
  from the tag; `wails.json` says 0.0.0. Only numbers are allowed (0.1.0), because
  Windows won't start an app with another version in its manifest. The release stays
  a draft until Stefan publishes it. If GitHub has no Mac free, the Mac job fails after
  15 minutes without running; rerun only that job (`gh run rerun <id> --failed`). The repository is public since 28 December 2026.
- **The Mac app is signed and notarised** with the secrets `MACOS_SIGN_P12`,
  `MACOS_SIGN_PASSWORD`, `MACOS_NOTARY_KEY`, `MACOS_NOTARY_KEY_ID` and
  `MACOS_NOTARY_ISSUER_ID`, the same as in `stefankn/runway`. Windows is not signed.
- **The Windows app is one file.** The build tag `packaged` embeds the models, ONNX
  Runtime and four Visual C++ libraries that not every PC has. `packed.go` writes them
  to the local app data. On the Mac they are in the app's `Resources`.
- **The window opens as it was closed**: its size and whether it was maximised, from the
  setting `window`, limited to the current screen. It is always centred; the position is not
  saved. `window.go` sets the size again at the start, because on a Mac it is created
  without counting the title bar and would grow every time.
- **`Mixmate -check`** looks for the licences and runs the model without a window. `tools/package` uses it on every
  finished package, outside the project folder.
- **The About window** gets its version from `wails.json`, which is embedded; 0.0.0 shows
  as "Test version". Its links open in the browser through Wails. "All licences" is
  hidden during development, because only packages have `licenses.txt`.
- **The app shows when a newer version is available** (`updates.go`, `internal/update`): a
  badge in the header and a link in the About window, which open the release page. It asks
  GitHub at the start and once a day. A failure only goes to the log. It installs nothing,
  and Stefan agreed that there is no setting to turn it off. Test versions never look; to
  try it, build with an old version such as 0.1.0 in `wails.json` and change that back.
- **Every package contains `licenses.txt`**, made by `tools/package`, in `assets/` next to
  the model; the Windows zip also has it next to the app. The model may only
  be shared unchanged, with credit and non-commercially: its website says CC BY-NC-SA
  4.0, the licence file next to it CC BY-NC-ND 4.0.
- **A project is a name, its folders and one mix** (`projects.go`, `frontend/projects.js`).
  The analysis, ratings, corrections and options are shared by all projects. There is one mix
  per project; for another version the user duplicates the project. Only the open project is
  analysed. The app opens the project used last, and the first folder makes the first
  project, so someone with one project hardly notices them. The number of tracks and the
  length of the mix in the list are saved when a project was last open. A pencil next to the
  name in the header, visible on hover and keyboard focus, renames the open project. The
  list shows the tracks and the mix in coloured badges, at Stefan's request: blue for tracks,
  green for a mix and yellow without one.
- **The settings `folder`, `folders` and `mix` are from before projects.** The migration that
  makes the table `projects` turns them into one project, once. They no longer count.
- **All folders of a project are one collection** for the matches, the map and the planner.
  Removing a folder keeps everything in the database. There is no switch to turn a folder
  off, because removing and adding it again does the same; Stefan agreed. `cmd/analyze` still
  takes one folder.
- **A folder that gives no music does not stop the others.** Its row in the window with
  folders says why and the header links to it. The page only shows an alert if there are no
  tracks at all.
- **The full folder path shows if a project has one folder**, at Stefan's request: under the
  name of the project in the header, and in the list of projects. With more folders both show
  only their names, and the window with folders has the paths. These are the exceptions to
  the plan's rule of showing no file paths.
- **English is the default language, Dutch the other**, chosen by Stefan. All text
  is in `frontend/texts.js`, in both languages; HTML refers to it with
  `data-text`, `data-label` and `data-title`, JavaScript with `text("name")`. Go
  sends codes and numbers, never sentences; only the title of the folder dialog is
  in `app.go`. The choice is the setting `language`.
- **One `State` for the whole interface.** The backend only signals that something
  changed, and the page then asks for `State` at most twice a second.
- **The app keeps its own database** in the user's app data folder, under
  `Mixmate`. `cmd/analyze` uses `.mixmate/` in the project.
- **Database changes** go in a new entry of `migrations` in `internal/store`.
- **Preview loads the whole file into memory** (`frontend/player.js`) from
  `/audio`, which only serves files in the library. It starts at the loudest
  30-second section. Each track keeps its own position when switching.
- **Ratings have a direction:** the second track after the first. They are stored
  by track id and do not change the ranking yet.
- **Corrections can no longer be made in the app.** Stefan had the button removed on 29
  December 2026, because it would not be used much. Earlier ones still count and show as
  "corrected". `App.Correct` and the storage are still there.
- **Corrections are stored apart from measurements**, by track id, so they survive
  a new analysis and can be undone. They are applied in `shelved` in `matches.go`
  and count as fully certain. Choosing the measured key by name confirms it, which
  removes the question mark. They are also material for checking the key detection.
- **The map uses t-SNE** on the whole-track embeddings, in `internal/layout`,
  written in Go without a dependency. The same files give the same map, but adding
  a track can move the others, so during an analysis the page keeps the old map.
  Distances between far groups mean little; do not present them as a score.
- **Intro and outro labels** were added at Stefan's request before step 4. The
  analysis stores a curve per track (loudness, bass and beat, every 2 seconds);
  the rules in `internal/features/curve.go` run on demand, so tuning them needs no
  new analysis. An intro is at least 16 seconds, 6 dB quieter on average. An outro
  must lose its beat or bass: a fade-out does not count. They describe the build-up,
  not the mood.
- **Vocals** come from Essentia's `voice_instrumental-discogs-effnet-1`, which runs on the
  raw patches of the style model and takes under a millisecond per track. The raw scores
  are stored, about one per second; `VocalSpans` in `internal/features` turns them into
  yes, maybe and none on demand, so tuning needs no new analysis. "Maybe" is shown as
  such, because for mixing a missed vocal is worse than a needless warning. No percentage
  per song: it depends too much on the limits. "Vocals" includes backing and synthetic
  voices. The licence is the same as the style model's, so it ships with the same credit.
- **The waveform** is the average level (RMS) in 1,000 parts of a track, stored by the
  analysis. It is grey, on the same timeline as the vocals. The intro and outro are tinted
  at Stefan's request, only where the track has that label; the edges are accurate to
  about 2 seconds. A click plays from there and
  keeps the other track in the player. Match rows have no waveform, to keep them calm.
- **Matches show the total score as a percentage**, in place of the rank number, at
  Stefan's request. It is relative: sound and energy are ranked within the library.
  The explanation in the menu says so, and that it can change with the folders. Its background runs from red (40%)
  through orange (60%) to green (80%). In the Pop folder the best match has a median
  of 85%, the tenth 74% and the fiftieth 45%.
- **The play button of a track is left of its waveform**, in solid pink, because Stefan
  found it hard to spot at the top right.
- **The page of a track has one menu ("⋯")** with "Show file", the explanation of the score
  and "Hide tempo changes". Stefan found them scattered and wanted them less visible. While
  tempo changes are hidden, a line above the matches says so.
- **No sliders for the weights.** Stefan had them removed on 29 December 2026, because they
  made the page of a track complicated. The app always uses `match.DefaultWeights`; weights
  saved by older versions are ignored. `cmd/analyze` still has flags for them.
- **Tempo never hides a match.** The plan had a hard limit of 8% stretch.
  Stefan often changes tempo at the transition, and both first known pairs need
  more: 17% and 26%. The tempo score now falls gradually, and 8% only separates
  "blend" from "tempo change". The app has an optional "Hide tempo changes", off
  by default.
- **The style model stays** (`discogs-effnet-bsdynamic-1`). The relationship
  model (`discogs_multi_embeddings-effnet-bs64-1`) is not clearly better on the
  known pairs, and it only takes batches of exactly 64 patches.
- **Stems are skipped and versions are grouped.** Stem files such as
  `accompaniment` are ignored in a folder that also has `vocals`. Tracks with the
  same title, apart from brackets, and a shared artist word are one song: a song
  never matches itself, and only its best version is listed.
- **A planned mix** (`internal/plan`) builds up until the end. Stefan decided on 29
  December 2026 that only the last track may cool down, and only if it is an outro.
  There are two kinds: a normal mix of whole songs and a megamix with a part of each.
  "Drive" is half energy and half tempo, ranked within the library. The search (beam
  search) weighs the match score against the distance to the wanted drive. Then
  `reorder` moves single tracks; without it, calm leftovers end up last. An intro
  at the start and an outro at the end are a preference: without one that fits, a
  normal track is used. A thumbs down is never used, a song never repeats, and if
  there are too few songs the mix is shorter. All weights are first guesses. It
  chooses songs and their order, not which part to play.
- **The mix screen** (`mix.go`, `frontend/mix.js`) saves the mix in its project
  after every change. A new plan keeps locked tracks at about the same time in the mix,
  and leaves removed ones out until the user allows them again. Moving or replacing a
  track locks it. Tracks that are not in the library now stay in the mix as "Not
  available", for when their folder is back; a new plan keeps only the locked ones. Asking again with the same options gives a variation: small random
  bonuses per transition, the same for the same number. It uses the ratings
  and corrections. Its row buttons only have icons, with a label in `title` and
  `aria-label`. Dragging uses pointer events, because the windows on Mac and Windows
  differ in how they drag.
- **The description of a mix** is put together from fixed sentences in `texts.js` by
  `mixStory`, without AI. It only states what was measured, also after the user has
  changed the mix.
- **Judge by blind listening.** `analyze -listen` mixes suggestions from the top 3
  with random pairs. Do not reveal `.mixmate/listening-key.json` before Stefan has
  rated them.
- **Own resampler** (`internal/audio/resample.go`). beep's only interpolates, so
  treble folds back into the audio.
- **go-mp3 directly for MP3.** beep uses the same decoder but reads one sample
  at a time, which is slow.
- **Reference embeddings come from the ONNX model.** Essentia with TensorFlow
  has no Apple Silicon build, so the original TensorFlow model is untested.
- **ONNX Runtime telemetry is switched off** at startup.
- **An uncertain key counts as neutral.** The score moves to 0.5 as confidence
  drops, using the less certain of the two tracks.
- **A semitone shift** is only suggested if it clearly improves the key score and
  both keys have a confidence of at least 0.2.
- **Sections** are 30-second windows every 15 seconds until step 5. They are
  stored, but matching uses whole tracks for now.

## Findings

- **The model is sensitive to treble roll-off.** A sharper filter than
  Essentia's dropped similarity to 0.98 in places. The resampler copies
  Essentia's filter, measured with impulses. Do not "improve" it.
- **Confirmed spectrogram settings** (open points in the plan): power spectrum,
  symmetric Hann window, first frame centred on sample zero, lowest band 0 Hz.
- **ONNX names** differ from the TensorFlow ones: input `melspectrogram`,
  outputs `activations` and `embeddings`.
- **Accuracy against the reference:** 1.000000 on identical 16 kHz audio, at
  least 0.997 on full MP3s and 0.9999 on WAV and FLAC.
- **Tempo** agrees with Essentia within 0.1 BPM on seven of eight tracks. The
  eighth, Sita - Happy, is 80 here and 162 or 80 in Essentia.
- **Key is the weakest measurement.** Six of eight tracks agree with at least
  one of three Essentia templates. Confidence is not calibrated yet.
- **Pitch profiles can lean towards some notes.** High octaves hold more peaks
  per note, so an abrupt upper limit made every song look like G. `pitchWeight`
  prevents this and `TestNoiseFavoursNoNote` guards it.
- **First test on 88 files** (`~/Documents/Ableton/Pop`, default weights). Stronger
  and Genie in a Bottle rank 8th and 10th for each other. My Love Is Your Love
  and The Tide Is High rank 29th and 52nd, and no single weight fixes that: on
  sound alone they are 27th and 50th. Two pairs are too few to tune weights.
- **Baseline to beat:** 8 of 26 ranks in the top 10, median 22.5 (13 pairs in the
  Pop folder, each ranked in both directions among 72 other songs, default
  weights). Guessing would give about 4 and 36. Older results below were ranked
  among 87 files, before stems and versions were left out; their baseline was 8
  and 24.5.
- **Stefan's own mix as a test** (`Pop3.als`, 2022). 12 of the 13 pairs are its
  transitions; Stefan rejected the last two, from Escape onwards. Sound and tempo
  help most. Key alone does worse than guessing (median 51), but leaving it out
  does not help either. One mix is not enough to set weights on.
- **Model comparison** on the 13 pairs, normal scoring: style model 8 of 26 in the
  top 10 and median 24, relationship model 8 and 24.5. The variants for the same
  track, artist, label or release got 5 to 9 and 20.5 to 35. No difference is
  larger than chance with this few pairs. All have ONNX files in Essentia's
  download folder, although its web page does not list them.
- **First blind listening test** (28 December 2026, `testdata/ratings.txt`). Of 10
  suggestions, 6 were good, 4 maybe and none bad. Of 10 random pairs, 4 were
  good, 3 maybe and 3 bad; the bad ones ranked 50, 56 and 60 of 72. Promising,
  but this gap could still be chance (about 1 in 9). Many random pairs from this
  folder work, so a low rank for a known pair does not mean the list is wrong.
- **Matching 30-second sections by sound does not help.** Four ways of comparing
  sections (best pair, mean of the best three, each part with its best, last
  third to first third) gave 6 or 7 of 26 in the top 10 and medians of 26 to
  29.5, against 8 and 24.5 for whole songs. The parts Stefan really overlapped
  in `Pop3.als` are no more alike than other parts of the same songs (mean
  percentile 50, chance is 50). Only sound was compared per section, not tempo,
  key, energy or vocals. Settle this before starting step 5.
- **Map quality on the Pop library** (96 tracks): of each track's five most
  similar tracks, 77% are among its ten nearest dots. The two main directions
  (PCA) give 62%, chance 11%. It takes 0.02 s, 0.6 s for 1,000 tracks and 5 s for
  3,000.
- **Intros and outros in the Pop folder:** with a 10-second minimum nearly half of
  the songs counted as an intro, so it is 16. Few songs have a real outro: High,
  Angel Of Mine, Frozen and Escape. La Passion only fades out. Stefan agreed with
  a first list of six intros by loudness alone, but has not judged the labels.
- **First plans on the Pop folder** (73 songs): an hour is 19 whole songs or 48 parts
  of 90 seconds, with a mean score of 0.82. That is no proof of quality, because the
  planner aims for that score: the 11 transitions Stefan kept in `Pop3.als` average
  0.65. The energy in `Pop3.als` does not clearly rise, so that mix cannot confirm the
  build-up. An hour from 3,000 made-up tracks takes under a second to plan.
- **Tempo needs half of the drive.** With a quarter, energetic songs of 94 to 100 BPM
  ended the mix after songs of 140 BPM. The cost: a song measured at double its tempo,
  such as perhaps Stronger (150 BPM, or 75), lands too late until it is corrected.
- **How that mix is built:** songs overlap for 4 to 30 bars (median 13), no clip is
  transposed, and the project tempo moves between 78 and 115 BPM. The incoming
  song mostly enters within its first 20%.
- **Vocals against separated stems** (four songs in the Pop folder, about 15 minutes, of
  which only 90 seconds without singing). The limits 0.4 and 0.7 on the mean of 4 scores
  were chosen on these same songs. Of what is called "vocals" 98% is sung, and of "none"
  92% is not. Of the parts without singing, 20% is still called "vocals" and 28% "maybe".
  One limit per score did worse. The classifier was trained with the `bs64` style model,
  whose weights are identical to ours.
- **Stefan's check of the vocals by ear** (29 December 2026): How Will I Know
  (Instrumental) has subtle backing vocals, La Passion has many synth-like vocals, and
  Pure Shores has a break at 1:15 to 1:35, all as the classifier says. Frozen (40%) is
  plausible, with many parts without vocals. The Power Of Goodbye (34%) may be too low:
  its first verses score around 0.5, so they are now a mix of "maybe" and "none".

## Known good pairs

In `testdata/pairs.txt`, confirmed by Stefan. Add new ones there, by file name.
`analyze -pairs` skips pairs whose files are not in the folder. Two pairs are
listed twice because `testdata/tracks` and the Pop folder name files differently.
