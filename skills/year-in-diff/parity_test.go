package main

import (
	"bytes"
	"encoding/json"

	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
)

// The expected summaries were produced by the Python implementation using the
// shared inputs. Tests can run from the Go tree alone after the Python cutover.
func TestPythonSummaryParity(t *testing.T) {
	var cases []struct {
		Name       string
		Percentile *int
		Rows       []struct {
			row
			Repeat int
		}
	}
	if err := readJSON("testdata/summary-parity-input.json", &cases); err != nil {
		t.Fatal(err)
	}
	var expected map[string]any
	if err := readJSON("testdata/summary-parity-expected.json", &expected); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var rows []row
			for _, fixture := range c.Rows {
				for index := range max(fixture.Repeat, 1) {
					item := fixture.row
					item.ID = fmt.Sprintf("%s-%d", item.ID, index)
					rows = append(rows, item)
				}
			}
			got := analyze(rows, 2026, map[string]string{"github": "self"}, analysisOptions{Zone: time.UTC, Labels: true, Mode: "code-only", Percentile: c.Percentile})
			// Repository activity is an additive feature after the Python cutover.
			got.Cards = slices.DeleteFunc(got.Cards, func(c card) bool {
				return c.ID == "repo_lifecycle" || c.ID == "outside_repos" || c.ID == "new_org_work" || c.ID == "repo_comeback"
			})
			for _, key := range []string{"repositories_created", "repositories_archived", "repositories_quiet",
				"external_repositories", "external_contributions", "licensed_public_repositories", "new_orgs_in_activity"} {
				delete(got.Stats, key)
			}
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var actual any
			if err := unmarshalForParity(data, &actual); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(actual, expected[c.Name]) {
				want, _ := json.Marshal(expected[c.Name])
				t.Fatalf("summary differs from Python\nGo     %s\nPython %s", data, want)
			}
		})
	}
}

func unmarshalForParity(data []byte, value any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	return decoder.Decode(value)
}
