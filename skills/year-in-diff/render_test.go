package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrowserFixtures(t *testing.T) {
	dir := os.Getenv("YID_FIXTURE_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	s := demo(2026)
	build := func(file string, value summary, all bool) {
		t.Helper()
		cards, err := renderDeck(value, filepath.Join(dir, file+".html"), nil, all)
		if err != nil {
			t.Fatal(err)
		}
		if file == "demo" && (len(cards) < 12 || len(cards) > 18) {
			t.Fatalf("invalid demo size %d", len(cards))
		}
	}
	build("demo", s, false)
	build("catalog", s, true)
	if err := run([]string{"web-demo", "--output", filepath.Join(dir, "site.html"), "--ko-fi", "fixture-support"}, strings.NewReader(""), os.Stdout); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"web-demo", "--output", filepath.Join(dir, "site-analytics.html"), "--ko-fi", "fixture-support",
		"--posthog-token", "phc_fixture", "--posthog-region", "eu"}, strings.NewReader(""), os.Stdout); err != nil {
		t.Fatal(err)
	}
	base := s
	base.Cards = []card{{ID: "zeros", Title: "Nothing on the axis", Layout: "hist", Bins: make([]float64, 24)},
		{ID: "empty", Title: "Empty series", Layout: "hist"},
		{ID: "zero_bars", Title: "Nothing to count", Layout: "bars", Items: []pair{{"Zero", 0}, {"Invalid", math.NaN()}}}}
	build("edge", base, false)
	long := "very-wide-repository-name-" + strings.Repeat("W", 400)
	rows := make([]pair, 7)
	for i := range rows {
		rows[i] = pair{long, i}
	}
	base.Cards = []card{{ID: "metric", Title: long, Layout: "metric", Value: long, Unit: long},
		{ID: "bars", Title: long, Layout: "bars", Items: rows}, {ID: "rows", Title: long, Layout: "list", Items: rows},
		{ID: "poem", Title: long, Layout: "poem", Lines: []string{long, long, long}, Quip: long}}
	build("long", base, false)
	mark := `<script>window.fixtureExecuted = true</script><img src=x onerror="window.fixtureExecuted=true">`
	base.Cards = []card{{ID: "xss", Title: mark, Layout: "metric", Value: mark, Unit: mark},
		{ID: "notes", Title: "Notes", Layout: "poem", Lines: []string{mark}, Quip: mark}}
	build("xss", base, false)
	html, err := os.ReadFile(filepath.Join(dir, "xss.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), mark) || !strings.Contains(string(html), "static-deck") {
		t.Fatal("unsafe or missing static fallback")
	}
}

func TestEncoreExcludesSelectedAndPrivateCards(t *testing.T) {
	s := summary{Cards: []card{
		{ID: "cover", Layout: "cover"},
		{ID: "used", Layout: "metric"},
		{ID: "extra", Layout: "metric"},
		{ID: "private", Layout: "metric", Private: true},
		{ID: "share", Layout: "share"},
	}}
	got := additionalCards(s, s.Cards[:2])
	if len(got) != 1 || got[0].ID != "extra" {
		t.Fatalf("encore cards = %+v", got)
	}
	path := filepath.Join(t.TempDir(), "selected.html")
	if _, err := renderDeck(s, path, &selection{Cards: []choice{{ID: "used"}}}, false); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(body), `"id":"extra"`) || strings.Contains(string(body), `"id":"private"`) {
		t.Fatal("a selection included data from unselected cards", err)
	}
}

func TestLegacyRenderingInputs(t *testing.T) {
	if got := text("a\r\nb", 10); got != "a b" {
		t.Errorf("control run: %q", got)
	}
	if got := asciiOnly("é 🌍"); got != `\xe9 \U0001f30d` {
		t.Errorf("ASCII escapes: %q", got)
	}
	bars, err := cleanCard(card{ID: "b", Title: "Bar test", Layout: "bars", Items: []pair{{"Top", 4}, {"Smaller", 3}}, Lines: []string{"wrong"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	rendered := asciiCard(bars, false)
	lines := strings.Split(rendered, "\n")
	want := fmt.Sprintf("%-36s %5s  %s", "Smaller", "3", strings.Repeat("#", 16))
	if len(bars.Lines) != 0 || len(lines) != 4 || lines[3] != want {
		t.Fatalf("expected the second bar to be %q, got:\n%s", want, rendered)
	}
	if _, err := cleanCard(card{ID: "quiz", Layout: "quiz", Options: []any{1, 2}}, 0); err == nil {
		t.Fatal("quiz without answer passed")
	}
	var pick selection
	if err := json.Unmarshal([]byte(`{"cards":[{"id":"metric","quip":123,"lines":[1]}]}`), &pick); err != nil {
		t.Fatal(err)
	}
	if pick.Cards[0].Quip != nil || len(pick.Cards[0].Lines) != 0 {
		t.Fatal("invalid customizations were retained")
	}
	var histogram card
	if err := json.Unmarshal([]byte(`{"id":"hist","layout":"hist","bins":[1.5]}`), &histogram); err != nil {
		t.Fatal(err)
	}
	histogram, err = cleanCard(histogram, 0)
	if err != nil || histogram.Bins[0] != 1.5 {
		t.Fatalf("fractional bin did not survive: %v, %v", histogram, err)
	}
	var many summary
	for i := 0; i < 20; i++ {
		many.Cards = append(many.Cards, card{ID: fmt.Sprint(i), Layout: "cover"})
	}
	got, err := choose(many, nil, false)
	if err != nil || len(got) != 18 || got[17].ID != "19" {
		t.Fatalf("legacy coverless deck selection: %v, %v", got, err)
	}
}
