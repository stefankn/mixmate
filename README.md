<p align="center">
  <img src="frontend/logo.svg" alt="" width="128">
</p>

<h1 align="center">Mixmate</h1>

<p align="center">Find the tracks in your music folders that fit together in a megamix.</p>

<p align="center">
  <a href="https://github.com/stefankn/mixmate/actions/workflows/test.yml"><img src="https://github.com/stefankn/mixmate/actions/workflows/test.yml/badge.svg?branch=main" alt="Test workflow status"></a>
  <a href="https://github.com/stefankn/mixmate/actions/workflows/release.yml"><img src="https://github.com/stefankn/mixmate/actions/workflows/release.yml/badge.svg" alt="Release workflow status"></a>
</p>

Mixmate is a desktop app for Mac and Windows. It listens to every track in your
music folders and works out its tempo, key, energy and sound. Pick a track, and it shows
which others fit with it. You make the mix itself in a program such as Ableton Live.

Your music stays on your computer and is never changed. The app only uses the internet to
ask GitHub, at the start and once a day, if there is a newer version.

## What it does

- **Projects:** each project has its own music folders and its own mix. Tracks from all its
  folders are used together.
- **Matches:** ranks the other tracks by sound, key, tempo and energy.
- **Preview:** plays two tracks and switches between them, so you can hear if they fit.
- **Plan a mix:** picks and orders tracks for a mix or megamix of the length you choose,
  from relaxed to energetic. Lock, replace, remove or move tracks and plan again.
- **Map:** shows your whole library, with tracks that sound alike close together.
- **Intros and outros:** marks tracks that build up slowly or end calmly.
- **Waveform and vocals:** shows how a track develops and which parts have vocals. Click
  to play from any point.

It reads MP3, WAV and FLAC files. The app is in English and Dutch.

## Install

Download the zip file for your computer from the
[releases page](https://github.com/stefankn/mixmate/releases).

- **Mac** (Apple Silicon, macOS 14 or newer): open the zip file and move Mixmate to
  Applications.
- **Windows** (64-bit): extract the zip file and start `Mixmate.exe`. If Windows shows a
  blue warning, choose *More info* and then *Run anyway*. It appears because the app has
  no paid Windows certificate.

## Build it yourself

You need [Go](https://go.dev), a C compiler and [just](https://just.systems). On a Mac,
the Xcode command line tools include the compiler.

```
just setup      # download the sound models and ONNX Runtime
just run        # build the app and open it (Mac only)
just test       # check the code and run all tests
just package    # make a zip file for this computer in dist/
```

Run `just` to see all commands. [CLAUDE.md](CLAUDE.md) describes the design decisions
and what the tests with real music showed.

## Credits

- The sound models, `discogs-effnet-bsdynamic-1` and
  `voice_instrumental-discogs-effnet-1`, are by the
  [Music Technology Group](https://essentia.upf.edu/models.html) of Universitat Pompeu
  Fabra, Barcelona. They may only be used non-commercially, under
  [CC BY-NC-SA 4.0](https://creativecommons.org/licenses/by-nc-sa/4.0/) according to its
  website and [CC BY-NC-ND 4.0](https://creativecommons.org/licenses/by-nc-nd/4.0/)
  according to the licence file next to them.
- Mixmate is made with [ONNX Runtime](https://onnxruntime.ai), [Wails](https://wails.io),
  [Tailwind CSS](https://tailwindcss.com), [DaisyUI](https://daisyui.com) and
  [Lucide](https://lucide.dev) icons.

Every download contains the licences of everything in it.
