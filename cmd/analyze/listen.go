package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"regexp"

	"github.com/stefankn/mixmate/internal/match"
	"github.com/stefankn/mixmate/internal/store"
)

// partial marks versions that are no use to judge on their own.
var partial = regexp.MustCompile(`(?i)instrumental|a ?cappell?a|no lead`)

type testPair struct {
	Number     int    `json:"number"`
	A          string `json:"a"` // file paths
	B          string `json:"b"`
	Suggestion bool   `json:"suggestion"`
	Rank       int    `json:"rank"`
}

// writeListeningTest makes a page with equal numbers of suggestions, from the
// top 3 of a song, and random pairs. Which is which goes in a separate file.
// No song appears twice and known pairs are left out.
func writeListeningTest(dir, known string, count int, tracks []store.Track, items []match.Item, w match.Weights) error {
	skip := map[[2]int]bool{} // by song
	if known != "" {
		pairs, _, err := readPairs(known, tracks)
		if err != nil {
			return err
		}
		for _, p := range pairs {
			a, b := items[p[0]].Song, items[p[1]].Song
			skip[[2]int{a, b}], skip[[2]int{b, a}] = true, true
		}
	}

	const top = 3
	used := map[int]bool{}
	var pairs []testPair
	add := func(suggestion bool) {
		for _, q := range rand.Perm(len(tracks)) {
			if used[items[q].Song] || partial.MatchString(tracks[q].Title) {
				continue
			}
			ranked := match.Rank(items, q, w)
			from, to := 0, min(top, len(ranked))
			if !suggestion {
				from, to = to, len(ranked)
			}
			for _, n := range rand.Perm(to - from) {
				rank := from + n
				c := ranked[rank].Index
				song := items[c].Song
				if used[song] || skip[[2]int{items[q].Song, song}] || partial.MatchString(tracks[c].Title) {
					continue
				}
				used[items[q].Song], used[song] = true, true
				pairs = append(pairs, testPair{A: tracks[q].Path, B: tracks[c].Path, Suggestion: suggestion, Rank: rank + 1})
				return
			}
		}
	}
	for i := range count {
		add(i%2 == 0) // taking turns gives both kinds the same choice of songs
	}
	if len(pairs) < count {
		return fmt.Errorf("this folder has enough different songs for only %d pairs", len(pairs))
	}
	rand.Shuffle(len(pairs), func(i, j int) { pairs[i], pairs[j] = pairs[j], pairs[i] })

	type side struct {
		Name string
		URL  template.URL
	}
	type row struct {
		Number int
		A, B   side
	}
	byPath := map[string]store.Track{}
	for _, t := range tracks {
		byPath[t.Path] = t
	}
	show := func(path string) side {
		p := filepath.ToSlash(path)
		if p[0] != '/' {
			p = "/" + p
		}
		return side{name(byPath[path]), template.URL((&url.URL{Scheme: "file", Path: p}).String())}
	}
	var rows []row
	for i := range pairs {
		pairs[i].Number = i + 1
		rows = append(rows, row{i + 1, show(pairs[i].A), show(pairs[i].B)})
	}

	key, err := json.MarshalIndent(pairs, "", " ")
	if err != nil {
		return err
	}
	page := filepath.Join(dir, "listening-test.html")
	answers := filepath.Join(dir, "listening-key.json")
	for _, path := range []string{page, answers} {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%s already exists; move it away first so no ratings are lost", path)
		}
	}
	if err := os.WriteFile(answers, key, 0o644); err != nil {
		return err
	}
	f, err := os.Create(page)
	if err != nil {
		return err
	}
	if err := listenPage.Execute(f, map[string]any{"ID": fmt.Sprintf("mixmate-%x", rand.Uint64()), "Rows": rows}); err != nil {
		f.Close()
		return err
	}
	fmt.Printf("open %s\nthe answers are in %s; rate first, look later\n", page, answers)
	return f.Close()
}

var listenPage = template.Must(template.New("").Parse(`<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Mixmate listening test</title>
<style>
:root { color-scheme: light dark; --line: #8885; --accent: #2563eb; }
body { font: 16px/1.5 system-ui, sans-serif; max-width: 52rem; margin: 2rem auto; padding: 0 1rem 7rem; }
section { border-top: 1px solid var(--line); padding: 1.25rem 0; }
h2 { font-size: 1rem; margin: 0 0 .5rem; }
.songs { display: grid; grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr)); gap: 1rem; }
.songs p { margin: 0 0 .25rem; }
audio { width: 100%; }
.rate { display: flex; gap: .5rem; margin-top: .75rem; }
button { font: inherit; padding: .4rem 1.1rem; border: 1px solid var(--line); border-radius: .4rem; background: none; color: inherit; cursor: pointer; }
button[aria-pressed=true] { background: var(--accent); border-color: var(--accent); color: #fff; }
footer { position: fixed; inset: auto 0 0; background: Canvas; border-top: 1px solid var(--line); padding: .75rem 1rem; }
footer div { max-width: 52rem; margin: auto; display: flex; gap: 1rem; align-items: center; }
#result { flex: 1; min-width: 0; font: 14px ui-monospace, monospace; padding: .4rem; }
</style>
<h1>Which pairs would you mix?</h1>
<p>Would the second song work after the first in one of your megamixes? A tempo change is fine.
Ratings are kept in this browser.</p>
{{range .Rows}}
<section data-n="{{.Number}}">
<h2>Pair {{.Number}}</h2>
<div class="songs">
<div><p>{{.A.Name}}</p><audio controls preload="none" src="{{.A.URL}}"></audio></div>
<div><p>{{.B.Name}}</p><audio controls preload="none" src="{{.B.URL}}"></audio></div>
</div>
<div class="rate"><button>good</button><button>maybe</button><button>bad</button></div>
</section>
{{end}}
<footer><div><span id="count"></span><input id="result" readonly aria-label="Your ratings"><button id="copy">Copy</button></div></footer>
<script>
const id = {{.ID}}, ratings = JSON.parse(localStorage.getItem(id) || "{}");
const sections = [...document.querySelectorAll("section")], result = document.getElementById("result");
function show() {
  for (const s of sections)
    for (const b of s.querySelectorAll("button"))
      b.setAttribute("aria-pressed", ratings[s.dataset.n] === b.textContent);
  const done = sections.map(s => s.dataset.n).filter(n => ratings[n]);
  document.getElementById("count").textContent = done.length + " of " + sections.length + " rated";
  result.value = done.map(n => n + " " + ratings[n]).join(", ");
}
for (const s of sections)
  for (const b of s.querySelectorAll("button"))
    b.onclick = () => { ratings[s.dataset.n] = b.textContent; localStorage.setItem(id, JSON.stringify(ratings)); show(); };
document.addEventListener("play", e => {
  for (const a of document.querySelectorAll("audio")) if (a !== e.target) a.pause();
}, true);
document.getElementById("copy").onclick = () => { result.select(); document.execCommand("copy"); };
show();
</script>
</html>
`))
