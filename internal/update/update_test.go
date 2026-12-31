package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		version, current string
		want             bool
	}{
		{"0.3.0", "0.2.0", true},
		{"0.10.0", "0.9.0", true},
		{"1.0.0", "0.9.9", true},
		{"0.2.1", "0.2.0", true},
		{"0.2.0", "0.2.0", false},
		{"0.1.9", "0.2.0", false},
		{"", "0.2.0", false},
		{"0.3", "0.2.0", false},
		{"0.3.0-beta", "0.2.0", false},
		{"0.3.0", "", false},
	} {
		if got := Newer(c.version, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.version, c.current, got)
		}
	}
}

func TestLatest(t *testing.T) {
	status, body := http.StatusOK, `{"tag_name": "v0.3.0", "html_url": "https://example.com/v0.3.0"}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != "Mixmate/0.2.0" {
			t.Errorf("got user agent %q", got)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer server.Close()

	got, err := Latest(context.Background(), server.URL, "0.2.0")
	if want := (Release{"0.3.0", "https://example.com/v0.3.0"}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	body = "<html>"
	if _, err := Latest(context.Background(), server.URL, "0.2.0"); err == nil {
		t.Error("no error for an answer that is not JSON")
	}
	status = http.StatusForbidden
	if _, err := Latest(context.Background(), server.URL, "0.2.0"); err == nil {
		t.Error("no error for a refused request")
	}
}
