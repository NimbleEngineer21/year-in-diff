package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

var providers = []string{"github", "github-issues", "jira", "linear", "confluence", "notion"}

type source struct {
	name, provider, secret string
	config                 providerConfig
	headers                map[string]string
}

func modeFor(names []string) string {
	if len(names) == 0 {
		return "demo"
	}
	if !slices.Contains(names, "github") {
		return "tracker-only"
	}
	if len(names) == 1 {
		return "code-only"
	}
	return "full"
}

func detect(requested []string) ([]source, map[string]string, error) {
	explicit := len(requested) > 0
	if !explicit {
		requested = providers
	}
	lookup := map[string]string{}
	seen := map[string]bool{}
	missing := map[string]string{}
	var sources []source
	for _, name := range requested {
		if !slices.Contains(providers, name) {
			return nil, nil, fmt.Errorf("unsupported source %q", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		if name == "github-issues" && !explicit && os.Getenv("YID_GITHUB_ISSUES") != "1" {
			continue
		}
		provider := name
		if name == "github-issues" {
			provider = "github"
		}
		if _, ok := lookup[provider]; !ok {
			lookup[provider] = getToken(provider)
		}
		secret := lookup[provider]
		if secret == "" {
			missing[name] = "missing token"
			continue
		}
		config := providerSettings(provider)
		if provider == "jira" || provider == "confluence" {
			if _, err := atlasOrigin(config, provider); err != nil {
				missing[name] = err.Error()
				continue
			}
		}
		headers, err := authorization(provider, secret, config)
		if err != nil {
			missing[name] = err.Error()
			continue
		}
		sources = append(sources, source{name, provider, secret, config, headers})
	}
	return sources, missing, nil
}

func sourceNames(sources []source) []string {
	out := make([]string, 0, len(sources))
	for _, s := range sources {
		out = append(out, s.name)
	}
	return out
}

func names(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return r == ',' || r == ' ' })
}

func preflight(args []string, w io.Writer) error {
	f := flag.NewFlagSet("preflight", flag.ContinueOnError)
	only := f.String("sources", "", "Comma-separated source names")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 {
		return errors.New("unexpected preflight arguments")
	}
	sources, missing, err := detect(names(*only))
	if err != nil {
		return err
	}
	selected := sourceNames(sources)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(object{"mode": modeFor(selected), "sources": selected, "unavailable": missing})
}

func fetchSource(ctx context.Context, item source, year int, loc *time.Location, cacheDir string) (result, *api, error) {
	client := newAPI(ctx, item.headers)
	start, end := yearBounds(year, loc)
	prior, _ := yearBounds(year-1, loc)
	minDay, maxDay := prior.AddDate(0, 0, -2).Format(time.DateOnly), end.AddDate(0, 0, 2).Format(time.DateOnly)
	config := item.config
	var res result
	var err error
	switch item.name {
	case "github", "github-issues":
		scope := sha256.Sum256([]byte(item.secret))
		res, err = ghConnection(client, year, loc, responseCache{cacheDir, hex.EncodeToString(scope[:12])}, item.name == "github-issues")
	case "jira":
		res, err = jiraFetch(client, config, minDay, maxDay)
	case "linear":
		res, err = linearFetch(client, iso(prior), iso(end))
	case "confluence":
		res, err = confluenceFetch(client, config, minDay, maxDay, start)
	case "notion":
		res, err = notionFetch(client, config, start)
	}
	return res, client, err
}

func live(args []string, w io.Writer) error {
	f := flag.NewFlagSet("live", flag.ContinueOnError)
	year := f.Int("year", time.Now().Year(), "Reporting year")
	selected := f.String("sources", "", "Comma-separated source names")
	tz := f.String("timezone", "", "IANA time zone; defaults to this computer's time zone")
	labels := f.Bool("labels", false, "Include repository and project labels in the private deck")
	chronotype := f.Bool("chronotype", false, "Include private local commit-hour patterns")
	org := f.String("org", "", "Organization for your private percentile (full mode)")
	summaryOnly := f.Bool("summary-only", false, "Write the summary without rendering")
	output := f.String("output-dir", ".", "Deck output directory")
	home := f.String("data-dir", baseDir(), "Private summary and cache directory")
	noCache := f.Bool("no-cache", false, "Skip raw-response persistence")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *year < 2009 || *year > time.Now().Year() || *home == "" {
		return errors.New("choose a reporting year from 2009 through this year and a private data directory")
	}
	loc := time.Local
	if *tz != "" {
		var err error
		loc, err = time.LoadLocation(*tz)
		if err != nil {
			return fmt.Errorf("unknown IANA time zone %q", *tz)
		}
	}
	requested := names(*selected)
	sources, missing, err := detect(requested)
	if err != nil {
		return err
	}
	for _, name := range providers {
		if problem := missing[name]; problem != "" && (len(requested) > 0 || problem != "missing token") {
			fmt.Fprintf(os.Stderr, "Skipping %s: %s\n", name, problem)
		}
	}
	if len(requested) > 0 && len(missing) > 0 {
		return errors.New("some explicitly requested sources are unconfigured")
	}
	if len(sources) == 0 {
		return errors.New("no source is configured; run year-in-diff preflight or demo")
	}
	if *org != "" && modeFor(sourceNames(sources)) != "full" {
		return errors.New("organization percentile requires full mode and GitHub")
	}
	dataDir, err := resolveDataDir(*home)
	if err != nil {
		return err
	}
	yearDir := filepath.Join(dataDir, fmt.Sprint(*year))
	cacheDir := ""
	if !*noCache {
		cacheDir = filepath.Join(yearDir, "cache")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 245*time.Second)
	defer cancel()
	who := map[string]string{}
	var rows []row
	var github *api
	var archivesReady bool
	var failed []string
	for _, item := range sources {
		fmt.Fprintln(os.Stderr, "Reading", item.name+"…")
		data, client, err := fetchSource(ctx, item, *year, loc, cacheDir)
		if err != nil {
			fmt.Fprintln(os.Stderr, item.name+" unavailable:", err)
			failed = append(failed, item.name)
			continue
		}
		who[item.name] = data.Identity
		rows = append(rows, data.Rows...)
		if item.name == "github" {
			github = client
			archivesReady = data.ArchiveInventoryReady
		}
	}
	if len(who) == 0 {
		return errors.New("no configured source returned data")
	}
	if len(failed) > 0 && len(requested) > 0 {
		return errors.New("a requested source failed; the personal deck was left intact")
	}
	var good []string
	for _, item := range sources {
		if who[item.name] != "" {
			good = append(good, item.name)
		}
	}
	mode := modeFor(good)
	var score *int
	if *org != "" {
		if mode != "full" || github == nil {
			return errors.New("organization percentile requires full mode and GitHub")
		}
		score, err = orgRank(github, *org, who["github"], *year, loc)
		if err != nil {
			return err
		}
		if score == nil {
			fmt.Fprintln(os.Stderr, "No organization percentile is available for this viewer and year.")
		}
	}
	s := analyze(rows, *year, who, analysisOptions{Zone: loc, Chronotype: *chronotype, Labels: *labels, Mode: mode, Percentile: score, ArchiveInventoryReady: archivesReady})
	s.Unavailable = failed
	location := filepath.Join(yearDir, "summary.json")
	if err = writeJSON(location, s); err != nil {
		return err
	}
	fmt.Fprintf(w, "Mode %s\nSummary %s\n", s.Mode, absolute(location))
	if cacheDir != "" {
		fmt.Fprintln(w, "Raw-response cache", absolute(cacheDir))
	}
	fmt.Fprintln(w, "Delete local source data:", deleteCommand(absolute(yearDir)))
	if *summaryOnly {
		return nil
	}
	return export(s, filepath.Join(*output, fmt.Sprintf("year-in-diff-%d.html", *year)), nil, false, w)
}

func resolveDataDir(path string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") || runtime.GOOS == "windows" && strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}
	return filepath.Abs(path)
}

func deleteCommand(path string) string {
	if runtime.GOOS == "windows" {
		return "Remove-Item -LiteralPath '" + strings.ReplaceAll(path, "'", "''") + "' -Recurse -Force"
	}
	return "rm -rf -- '" + strings.ReplaceAll(path, "'", "'\\''") + "'"
}

func login(args []string, w io.Writer) error {
	if len(args) != 1 || tokenShape[args[0]] == nil {
		return errors.New("usage: year-in-diff login github|jira|linear|confluence|notion")
	}
	name := args[0]
	read, clear, err := clipboardCommands()
	if err != nil {
		return err
	}
	location, err := clipboardLogin(name, func() (string, error) { return command("", read...) },
		func(value string) error {
			config := providerSettings(name)
			headers, err := authorization(name, value, config)
			if err != nil {
				return err
			}
			probe := newAPI(context.Background(), headers)
			probe.oneShot = true
			viewer, err := identify(probe, name, config, 1)
			if err != nil {
				return err
			}
			if str(viewer, "id") == "" && str(viewer, "accountId") == "" {
				return errors.New("token did not identify a user; clipboard was left intact")
			}
			return nil
		}, func(value string) (string, error) { return saveToken(name, value) }, func() error { return clearClipboard(clear) })
	if location != "" {
		fmt.Fprintln(w, "Stored in", location)
	}
	return err
}

func writeRestrictedJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}
