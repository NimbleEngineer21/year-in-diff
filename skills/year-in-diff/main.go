package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

var version = "dev"
var koFiHandle = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var postHogProjectToken = regexp.MustCompile(`^phc_[a-zA-Z0-9_-]+$`)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Year-End Diff:", err)
		os.Exit(1)
	}
}

func run(args []string, input io.Reader, output io.Writer) error {
	if len(args) == 0 {
		args = []string{"demo"}
	}
	switch args[0] {
	case "-h", "--help", "help":
		fmt.Fprintln(output, "Usage: year-in-diff [demo | web-demo | preflight | live | login PROVIDER | render SUMMARY | play SUMMARY | version]")
	case "version", "--version":
		fmt.Fprintln(output, version)
	case "preflight":
		return preflight(args[1:], output)
	case "live":
		return live(args[1:], output)
	case "login":
		return login(args[1:], output)
	case "web-demo":
		f := flag.NewFlagSet("web-demo", flag.ContinueOnError)
		year := f.Int("year", 2026, "Year to demonstrate")
		out := f.String("output", "dist/index.html", "Static page output path")
		coffee := f.String("ko-fi", "", "Ko-fi username to link below the final public recap card")
		posthogToken := f.String("posthog-token", "", "Public PostHog project token for anonymous analytics")
		posthogRegion := f.String("posthog-region", "us", "PostHog Cloud project region (us or eu)")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() != 0 || *year < 2009 || *year > time.Now().Year() {
			return errors.New("choose a year from 2009 through this year")
		}
		if *coffee != "" && !koFiHandle.MatchString(*coffee) {
			return errors.New("provide a Ko-fi username with --ko-fi")
		}
		web := &webDeckOptions{coffee: *coffee}
		if *posthogToken != "" {
			if !postHogProjectToken.MatchString(*posthogToken) {
				return errors.New("provide the public PostHog project token (phc_) with --posthog-token")
			}
			if *posthogRegion != "us" && *posthogRegion != "eu" {
				return errors.New("choose us or eu with --posthog-region")
			}
			web.posthog = &postHogConfig{Token: *posthogToken, Region: *posthogRegion}
		}
		s := demo(*year)
		cards, err := choose(s, nil, false)
		if err != nil {
			return err
		}
		if err = writeDeck(s, *out, cards, additionalCards(s, cards), web); err != nil {
			return err
		}
		fmt.Fprintln(output, "Web demo", absolute(*out))
	case "demo":
		f := flag.NewFlagSet("demo", flag.ContinueOnError)
		year := f.Int("year", time.Now().Year(), "Year to demonstrate")
		dir := f.String("output-dir", ".", "Output directory")
		only := f.Bool("summary-only", false, "Write the summary without rendering")
		if err := f.Parse(args[1:]); err != nil {
			return err
		}
		if f.NArg() != 0 || *year < 2009 || *year > time.Now().Year() {
			return errors.New("choose a year from 2009 through this year")
		}
		s := demo(*year)
		path := filepath.Join(*dir, "year-in-diff-demo-summary.json")
		if err := writeJSON(path, s); err != nil {
			return err
		}
		fmt.Fprintln(output, "Summary", absolute(path))
		if !*only {
			return export(s, filepath.Join(*dir, "year-in-diff-demo.html"), nil, false, output)
		}
	case "render", "play":
		f := flag.NewFlagSet(args[0], flag.ContinueOnError)
		out := f.String("output", "year-in-diff.html", "HTML output path")
		path := f.String("selection", "", "Selection JSON file")
		all := f.Bool("all-candidates", false, "Render every candidate for visual verification")
		remaining := args[1:]
		var file string
		if len(remaining) > 0 && !strings.HasPrefix(remaining[0], "-") {
			file, remaining = remaining[0], remaining[1:]
		}
		if err := f.Parse(remaining); err != nil {
			return err
		}
		if file == "" && f.NArg() == 1 {
			file = f.Arg(0)
		} else if f.NArg() != 0 || file == "" {
			return errors.New("provide one summary JSON file")
		}
		var s summary
		if err := readJSON(file, &s); err != nil {
			return err
		}
		var pick *selection
		if *path != "" {
			pick = &selection{}
			if err := readJSON(*path, pick); err != nil {
				return err
			}
		}
		if args[0] == "render" {
			return export(s, *out, pick, *all, output)
		}
		cards, err := choose(s, pick, *all)
		if err != nil {
			return err
		}
		return play(cards, input, output)
	default:
		return fmt.Errorf("unknown command %q (try --help)", args[0])
	}
	return nil
}

func export(s summary, out string, pick *selection, all bool, w io.Writer) error {
	cards, err := renderDeck(s, out, pick, all)
	if err != nil {
		return err
	}
	companion := strings.TrimSuffix(out, filepath.Ext(out)) + ".txt"
	if companion == out {
		return errors.New("HTML output path must differ from its .txt companion")
	}
	if err = writeTextDeck(cards, companion); err != nil {
		return err
	}
	fmt.Fprintln(w, "Deck", absolute(out))
	fmt.Fprintln(w, "ASCII", absolute(companion))
	return nil
}

func absolute(path string) string {
	full, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	return full
}

func play(cards []card, r io.Reader, w io.Writer) error {
	reader := bufio.NewScanner(r)
	answered := map[int]bool{}
	for i := 0; i < len(cards); {
		c := cards[i]
		fmt.Fprintf(w, "\n[%d/%d]\n%s\n\n", i+1, len(cards), asciiOnly(asciiCard(c, answered[i])))
		fmt.Fprint(w, "Enter or n: next | p: previous | q: quit | number: quiz answer > ")
		if !reader.Scan() {
			return reader.Err()
		}
		key := strings.ToLower(strings.TrimSpace(reader.Text()))
		switch key {
		case "q":
			return nil
		case "p":
			i = max(0, i-1)
		case "", "n":
			i++
		default:
			n, err := strconv.Atoi(key)
			if c.Layout == "quiz" && err == nil && n >= 1 && n <= len(c.Options) {
				answered[i] = true
				if n == *c.Answer+1 {
					fmt.Fprintln(w, "Correct.")
				} else {
					fmt.Fprintln(w, "See the answer above.")
				}
			}
		}
	}
	return nil
}
