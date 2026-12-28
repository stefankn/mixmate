"""Write the reference spectrograms and embeddings that the Go tests compare to.

Run from the project root:
    tools/reference/.venv/bin/python tools/reference/reference.py

Output (raw little-endian float32, shapes in manifest.json):
    testdata/reference/synthetic/  generated audio, safe to commit
    testdata/reference/local/      made from testdata/tracks, never commit
"""

import json
import wave
from pathlib import Path

import essentia
import essentia.standard as es
import numpy as np
import onnxruntime as ort

essentia.log.warningActive = False
essentia.log.infoActive = False

ROOT = Path(__file__).resolve().parents[2]
MODEL = ROOT / "assets/models/discogs-effnet-bsdynamic-1.onnx"
TRACKS = ROOT / "testdata/tracks"
OUT = ROOT / "testdata/reference"

RATE = 16000
FRAME, HOP = 512, 256
PATCH, PATCH_HOP = 128, 62
CLIP_START, CLIP_SECONDS = 60, 30

ort.disable_telemetry_events()
session = ort.InferenceSession(str(MODEL), providers=["CPUExecutionProvider"])


def melspectrogram(audio):
    # Same chain as Essentia's TensorflowPredictEffnetDiscogs, whose frame
    # cutter runs with default settings.
    bands = es.TensorflowInputMusiCNN()
    frames = es.FrameGenerator(audio, frameSize=FRAME, hopSize=HOP)
    return np.array([bands(f) for f in frames], dtype=np.float32)


def embeddings(mel):
    starts = range(0, len(mel) - PATCH + 1, PATCH_HOP)
    patches = np.stack([mel[s : s + PATCH] for s in starts])
    out = [
        session.run(["embeddings"], {"melspectrogram": patches[i : i + 64]})[0]
        for i in range(0, len(patches), 64)
    ]
    return np.concatenate(out)


def load(path):
    return es.MonoLoader(filename=str(path), sampleRate=RATE)()


def write_wav(path, audio):
    pcm = np.round(np.clip(audio, -1, 1) * 32767).astype("<i2")
    with wave.open(str(path), "wb") as w:
        w.setnchannels(1)
        w.setsampwidth(2)
        w.setframerate(RATE)
        w.writeframes(pcm.tobytes())


def save(folder, name, **arrays):
    entry = {"name": name}
    for kind, array in arrays.items():
        file = f"{name}.{kind}.f32"
        array.astype("<f4").tofile(folder / file)
        entry[kind] = {"file": file, "shape": list(array.shape)}
    return entry


def save_clip(folder, name, audio):
    """Save a 16 kHz WAV, then analyse the saved file so both sides read the same samples."""
    write_wav(folder / f"{name}.wav", audio)
    mel = melspectrogram(load(folder / f"{name}.wav"))
    entry = save(folder, name, mel=mel, embeddings=embeddings(mel))
    entry["wav"] = f"{name}.wav"
    return entry


def synthetic():
    """30 seconds with silence, a sweep, chords, drums and noise."""
    rng = np.random.default_rng(1)
    t = np.arange(30 * RATE) / RATE
    sweep = 0.3 * np.sin(2 * np.pi * (40 * t + (7900 - 40) * t**2 / 60))
    chords = np.zeros_like(t)
    for i, root in enumerate([220.0, 174.61, 261.63, 196.0] * 4):
        part = (t >= i * 2) & (t < (i + 1) * 2)
        for ratio in (1, 1.25, 1.5, 2):
            chords[part] += 0.1 * np.sign(np.sin(2 * np.pi * root * ratio * t[part]))
    beat = t % (60 / 128)
    kick = 0.6 * np.exp(-beat * 18) * np.sin(2 * np.pi * 55 * beat)
    hat = 0.1 * np.exp(-((beat + 0.234) % 0.469) * 60) * rng.standard_normal(len(t))
    audio = np.where(t < 10, sweep, chords + kick + hat)
    audio[(t >= 9) & (t < 10)] = 0
    return audio


def write_manifest(folder, entries):
    (folder / "manifest.json").write_text(json.dumps(entries, indent=1) + "\n")


def main():
    folder = OUT / "synthetic"
    folder.mkdir(parents=True, exist_ok=True)
    write_manifest(folder, [save_clip(folder, "synthetic", synthetic())])

    folder = OUT / "local"
    folder.mkdir(parents=True, exist_ok=True)
    entries = []
    for path in sorted(TRACKS.iterdir()):
        if path.suffix.lower() not in {".mp3", ".wav", ".flac"}:
            continue
        audio = load(path)
        start = CLIP_START * RATE
        entry = save_clip(folder, path.stem, audio[start : start + CLIP_SECONDS * RATE])
        full = embeddings(melspectrogram(audio))
        entry["track"] = path.name
        entry.update(save(folder, path.stem, full=full))
        entries.append(entry)
        print(f"{path.name}: {len(full)} patches")
    write_manifest(folder, entries)


if __name__ == "__main__":
    main()
