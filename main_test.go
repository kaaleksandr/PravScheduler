package main

import (
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

type fixtureCalendar struct{}

func (fixtureCalendar) RoundTrip(*http.Request) (*http.Response, error) {
	const day = `<p class="DP_TEXT DPN_1">Память святого.</p>`
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(day))}, nil
}

func TestGenerateCommandFormats(t *testing.T) {
	transport := http.DefaultTransport
	http.DefaultTransport = fixtureCalendar{}
	t.Cleanup(func() { http.DefaultTransport = transport })

	for _, tt := range []struct {
		name, formats string
		want          []string
	}{
		{"default", "", []string{"2024-Февраль.docx", "2024-Февраль.xlsx"}},
		{"selected", "CSV, html", []string{"2024-Февраль.csv", "2024-Февраль.html"}},
		{"invalid", "pdf", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			args := []string{"generate", "-year", "2024", "-months", "2", "-out", dir}
			if tt.formats != "" {
				args = append(args, "-formats", tt.formats)
			}
			err := run(t.Context(), args, io.Discard, io.Discard)
			if tt.want == nil {
				if err == nil || !strings.Contains(err.Error(), "неизвестный формат") {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for _, entry := range entries {
				names = append(names, entry.Name())
			}
			if !slices.Equal(names, tt.want) {
				t.Fatalf("files %v, want %v", names, tt.want)
			}
		})
	}
}
