package main

import (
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
	base := s
	base.Cards = []card{{ID: "zeros", Title: "Nothing on the axis", Layout: "hist", Bins: make([]int, 24)},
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
