"""Save Essentia's tempo and key estimates for testdata/tracks.

These are a second opinion, not the truth: they can be wrong too.

    tools/reference/.venv/bin/python tools/reference/features.py
"""

import json
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import essentia
import essentia.standard as es

essentia.log.warningActive = False
essentia.log.infoActive = False

ROOT = Path(__file__).resolve().parents[2]
TRACKS = ROOT / "testdata/tracks"
OUT = ROOT / "testdata/reference/local/features.json"
PROFILES = ["edma", "bgate", "temperley"]


def analyse(path):
    audio = es.MonoLoader(filename=str(path), sampleRate=44100)()
    bpm, _, confidence, _, _ = es.RhythmExtractor2013(method="multifeature")(audio)
    keys = {}
    for profile in PROFILES:
        key, scale, strength = es.KeyExtractor(profileType=profile)(audio)
        keys[profile] = {"key": f"{key} {scale}", "strength": round(strength, 3)}
    return {
        "track": path.name,
        "bpm": round(bpm, 2),
        "bpm_confidence": round(confidence, 2),  # 0 to 5.32
        "bpm_percival": round(es.PercivalBpmEstimator()(audio), 2),
        "keys": keys,
    }


def analyse_in_process(path):
    # Plain child processes also work in sandboxes that block multiprocessing.
    out = subprocess.run([sys.executable, __file__, str(path)], check=True, capture_output=True)
    return json.loads(out.stdout)


def main():
    paths = [p for p in sorted(TRACKS.iterdir()) if p.suffix.lower() in {".mp3", ".wav", ".flac"}]
    with ThreadPoolExecutor(4) as pool:
        result = list(pool.map(analyse_in_process, paths))
    OUT.write_text(json.dumps(result, indent=1) + "\n")
    for r in result:
        keys = ", ".join(f"{p} {k['key']} {k['strength']}" for p, k in r["keys"].items())
        print(f"{r['track'][:36]:36} {r['bpm']:7} ({r['bpm_confidence']}) percival {r['bpm_percival']:7} | {keys}")


if __name__ == "__main__":
    if len(sys.argv) == 2:
        print(json.dumps(analyse(Path(sys.argv[1]))))
    else:
        main()
