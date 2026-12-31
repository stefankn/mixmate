// Package update finds the latest release of Mixmate on GitHub.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// API gives the latest published release. GitHub leaves out drafts.
const API = "https://api.github.com/repos/stefankn/mixmate/releases/latest"

const timeout = 30 * time.Second

// Release is a version of the app that can be downloaded.
type Release struct {
	Version string `json:"version"` // such as 0.1.0
	URL     string `json:"url"`     // its page on GitHub
}

// Latest asks the API at url for the latest release. GitHub wants to know which
// program asks, so it gets the version of this one.
func Latest(ctx context.Context, url, current string) (Release, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	request.Header.Set("User-Agent", "Mixmate/"+current)
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return Release{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("looking for the latest release: %s", response.Status)
	}
	var answer struct {
		Tag string `json:"tag_name"`
		URL string `json:"html_url"`
	}
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
		return Release{}, fmt.Errorf("looking for the latest release: %w", err)
	}
	return Release{Version: strings.TrimPrefix(answer.Tag, "v"), URL: answer.URL}, nil
}

// Newer reports whether version is newer than current. A version that does not look
// like 0.1.0 is never newer, and nothing is newer than it.
func Newer(version, current string) bool {
	v, ok := parse(version)
	c, ok2 := parse(current)
	if !ok || !ok2 {
		return false
	}
	for i := range v {
		if v[i] != c[i] {
			return v[i] > c[i]
		}
	}
	return false
}

func parse(version string) (numbers [3]uint64, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != len(numbers) {
		return numbers, false
	}
	for i, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return numbers, false
		}
		numbers[i] = n
	}
	return numbers, true
}
