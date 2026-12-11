package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

//go:embed assets/deck.html
var deckTemplate string

var motifs = []int{0, 10, 7, 20, 3, 13, 26, 8, 14, 5, 18, 2, 11, 21, 4, 29, 16, 24, 1, 17, 9, 15, 22, 12, 27, 6, 30, 25, 19, 23, 28, 31, 32, 33, 34, 35, 36, 37, 38, 39}
var themes = []int{0, 2, 1, 4, 5, 3}
var defaultOrder = []string{"totals", "top_repos", "repo_lifecycle", "outside_repos", "new_org_work", "quiz", "taste_shift", "review_duet", "tickets_done", "commits", "commit_mix", "docs", "monthly", "archetype", "chronotype", "percentile", "haiku", "reviews_given", "code_twin", "peak_month"}
var safeID = regexp.MustCompile(`^[a-z0-9_-]{1,40}$`)
var demoQuips = map[string]string{
	"cover": "For the changes that made it out of the draft.", "totals": "Small changes add up fast.",
	"top_repos": "Some tabs never really closed.", "review_duet": "A good back-and-forth beats a solo.",
	"commit_mix": "The year had a little of everything.", "docs": "Future you says thanks.",
	"haiku": "One last change before you close the laptop.",
}

type choice struct {
	ID    string   `json:"id"`
	Quip  *string  `json:"quip"`
	Lines []string `json:"lines"`
}

func (c *choice) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, &c.ID)
	}
	type object choice
	return json.Unmarshal(data, (*object)(c))
}

type selection struct {
	Cards []choice `json:"cards"`
}

func text(v any, limit int) string {
	if v == nil {
		return ""
	}
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, fmt.Sprint(v))
	runes := []rune(strings.TrimSpace(s))
	return string(runes[:min(limit, len(runes))])
}
func number(v any) int64 {
	var n float64
	switch x := v.(type) {
	case int:
		n = float64(x)
	case int64:
		n = float64(x)
	case float64:
		n = x
	case json.Number:
		n, _ = x.Float64()
	default:
		return 0
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return 0
	}
	return int64(min(max(0, n), 1e12))
}

func cleanCard(c card, index int) (card, error) {
	if !safeID.MatchString(c.ID) {
		return card{}, errors.New("every card needs a valid ID")
	}
	c.Motif, c.Theme = motifs[index], themes[index%len(themes)]
	c.Title, c.Unit, c.Quip = text(c.Title, 400), text(c.Unit, 400), text(c.Quip, 170)
	switch c.Layout {
	case "cover":
	case "metric":
		switch c.Value.(type) {
		case int, int64, float64, json.Number:
			c.Value = number(c.Value)
		default:
			c.Value = text(c.Value, 400)
		}
	case "bars", "list", "share":
		items := make([]pair, 0, min(7, len(c.Items)))
		for _, p := range c.Items[:min(7, len(c.Items))] {
			if c.Layout == "list" {
				items = append(items, pair{text(p[0], 400), text(p[1], 400)})
			} else {
				items = append(items, pair{text(p[0], 400), number(p[1])})
			}
		}
		c.Items = items
	case "hist":
		bins := make([]int, 0, min(24, len(c.Bins)))
		for _, n := range c.Bins[:min(24, len(c.Bins))] {
			bins = append(bins, int(number(n)))
		}
		c.Bins = bins
	case "poem":
		c.Lines = append([]string{}, c.Lines[:min(3, len(c.Lines))]...)
		for i, line := range c.Lines {
			c.Lines[i] = text(line, 400)
		}
	case "quiz":
		c.Options = append([]any{}, c.Options[:min(4, len(c.Options))]...)
		for i, opt := range c.Options {
			c.Options[i] = text(opt, 120)
		}
		if c.Answer < 0 || c.Answer >= len(c.Options) {
			return card{}, errors.New("quiz needs a valid answer index")
		}
	default:
		return card{}, fmt.Errorf("unknown layout for %s", c.ID)
	}
	return c, nil
}

func choose(s summary, selected *selection, all bool) ([]card, error) {
	byID := make(map[string]card)
	for _, c := range s.Cards {
		byID[c.ID] = c
	}
	if len(byID) == 0 || len(byID) != len(s.Cards) {
		return nil, errors.New("a deck needs one or more cards with unique IDs")
	}
	var order []string
	used := map[string]bool{}
	extras := map[string]choice{}
	add := func(id string) {
		if _, ok := byID[id]; ok && !used[id] && id != "cover" && id != "share" {
			used[id] = true
			order = append(order, id)
		}
	}
	if selected != nil {
		if len(selected.Cards) == 0 {
			return nil, errors.New("selection needs a non-empty cards list")
		}
		seen := map[string]bool{}
		for _, c := range selected.Cards {
			if _, ok := byID[c.ID]; !ok || seen[c.ID] {
				return nil, fmt.Errorf("unknown or repeated card ID: %s", c.ID)
			}
			seen[c.ID] = true
			add(c.ID)
			extras[c.ID] = c
		}
	} else {
		_, hasCover := byID["cover"]
		if !all && hasCover {
			for _, id := range defaultOrder {
				add(id)
			}
		}
		for _, c := range s.Cards {
			add(c.ID)
		}
		if !all && hasCover && len(order) > 14 {
			order = order[:14]
		}
	}
	if _, ok := byID["cover"]; ok {
		order = append([]string{"cover"}, order...)
	}
	if _, ok := byID["share"]; ok {
		order = append(order, "share")
	}
	if len(order) > len(motifs) || !all && len(order) > 18 {
		return nil, errors.New("too many cards for the deck")
	}
	cards := make([]card, 0, len(order))
	for i, id := range order {
		c := byID[id]
		if q, ok := demoQuips[id]; s.Mode == "demo" && ok {
			c.Quip = q
		}
		if extra, ok := extras[id]; ok && id != "share" {
			if extra.Quip != nil {
				c.Quip = *extra.Quip
			}
			if id == "haiku" && len(extra.Lines) == 3 && !slices.ContainsFunc(extra.Lines, func(v string) bool { return strings.TrimSpace(v) == "" }) {
				c.Lines = extra.Lines
			}
		}
		if id == "share" {
			c.Quip = ""
		}
		c, err := cleanCard(c, i)
		if err != nil {
			return nil, err
		}
		cards = append(cards, c)
	}
	return cards, nil
}

func staticDeck(s summary, cards []card) string {
	var out strings.Builder
	fmt.Fprintf(&out, "<article class=\"static-deck\"><h1>%d in Diff</h1><p>Open this HTML file in a browser for the full deck and PNG export.</p>", s.Year)
	for _, c := range cards {
		fmt.Fprintf(&out, "<section><h2>%s</h2>", html.EscapeString(c.Title))
		content := strings.TrimPrefix(asciiCard(c, false), strings.Split(asciiCard(c, false), "\n")[0]+"\n")
		_, content, _ = strings.Cut(content, "\n")
		if content != "" {
			fmt.Fprintf(&out, "<pre>%s</pre>", html.EscapeString(content))
		}
		out.WriteString("</section>")
	}
	out.WriteString("</article>")
	return out.String()
}

func renderDeck(s summary, out string, selected *selection, all bool) ([]card, error) {
	cards, err := choose(s, selected, all)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(struct {
		Year  int    `json:"year"`
		Mode  string `json:"mode"`
		Cards []card `json:"cards"`
	}{s.Year, s.Mode, cards})
	if err != nil {
		return nil, err
	}
	// Replacer performs one pass so markers inside descriptions are left as data.
	body := strings.NewReplacer("@@DATA@@", string(data), "@@FALLBACK@@", staticDeck(s, cards)).Replace(deckTemplate)
	if err = writePrivate(out, []byte(body)); err != nil {
		return nil, err
	}
	return cards, nil
}

func asciiCard(c card, reveal bool) string {
	var lines []string
	lines = append(lines, c.Title, strings.Repeat("=", min(70, len([]rune(c.Title)))))
	if c.Value != nil {
		lines = append(lines, fmt.Sprint(c.Value))
	}
	if c.Unit != "" {
		lines = append(lines, c.Unit)
	}
	top := int64(1)
	for _, p := range c.Items {
		top = max(top, number(p[1]))
	}
	for _, p := range c.Items {
		if c.Layout == "bars" {
			lines = append(lines, fmt.Sprintf("%-36s %5d  %s", text(p[0], 36), number(p[1]), strings.Repeat("#", int(math.Round(22*float64(number(p[1]))/float64(top))))))
		} else {
			lines = append(lines, fmt.Sprintf("%v: %v", p[0], p[1]))
		}
	}
	top = 1
	for _, n := range c.Bins {
		top = max(top, int64(n))
	}
	for i, n := range c.Bins {
		if len(c.Bins) == 12 {
			i++
		}
		lines = append(lines, fmt.Sprintf("%02d %5d  %s", i, n, strings.Repeat("#", int(math.Round(27*float64(n)/float64(top))))))
	}
	lines = append(lines, c.Lines...)
	for i, o := range c.Options {
		lines = append(lines, fmt.Sprintf("%d. %v", i+1, o))
	}
	if reveal && len(c.Options) > 0 {
		lines = append(lines, fmt.Sprintf("Answer: %v", c.Options[c.Answer]))
	}
	if c.Quip != "" {
		lines = append(lines, c.Quip)
	}
	return strings.Join(lines, "\n")
}

func asciiOnly(s string) string {
	s = strings.NewReplacer("…", "...", "—", "-", "−", "-", "“", "\"", "”", "\"", "’", "'", "‘", "'", "→", "->").Replace(s)
	var out strings.Builder
	for _, r := range s {
		if r < 128 {
			out.WriteRune(r)
		} else {
			fmt.Fprintf(&out, `\u{%x}`, r)
		}
	}
	return out.String()
}

func writeTextDeck(cards []card, out string) error {
	var text []string
	for _, c := range cards {
		text = append(text, asciiCard(c, true))
	}
	return writePrivate(out, []byte(asciiOnly(strings.Join(text, "\n\n")+"\n")))
}

func writePrivate(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".year-in-diff-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(data)
	if err = errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func readJSON(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	decoder := json.NewDecoder(f)
	decoder.UseNumber()
	return decoder.Decode(value)
}

func writeJSON(path string, value any) error {
	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(path, append(b, '\n'))
}
