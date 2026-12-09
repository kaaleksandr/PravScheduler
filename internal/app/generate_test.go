package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/calendar"
)

func TestGenerateAcrossLeapDayAndFailingMonth(t *testing.T) {
	var requests []string
	var mu sync.Mutex
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.Path)
		mu.Unlock()
		// 2 March 2024 (Gregorian).
		if r.URL.Path == "/20240218.html" {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `<span class="DD_NED">Седмица.</span><p class="DP_TEXT DPN_1">Память святого.</p>`)
	}))
	defer server.Close()
	dir := filepath.Join(t.TempDir(), "Расписания")
	g := Generator{Calendar: calendar.Client{BaseURL: server.URL}}
	months := []time.Month{time.March, time.February, time.February}
	var percentages []int
	var published []Document
	err := g.GenerateFormats(t.Context(), 2024, months, dir, []string{"html", "csv"}, func(p Progress) {
		percentages = append(percentages, p.Percent)
		if p.Document != nil {
			published = append(published, *p.Document)
			for _, name := range p.Document.Files {
				if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
					t.Errorf("preview published before file %s: %v", name, err)
				}
			}
		}
	})
	if err == nil || !strings.Contains(err.Error(), "02.03.2024") || !strings.Contains(err.Error(), "404") {
		t.Fatalf("unexpected result: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(requests) != 31 || requests[0] != "/20240119.html" || requests[28] != "/20240216.html" {
		t.Fatalf("unexpected calendar requests: %v", requests)
	}
	if len(percentages) == 0 || !slices.IsSorted(percentages) || percentages[len(percentages)-1] >= 100 {
		t.Fatalf("unexpected progress: %v", percentages)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Name() != "2024-Февраль.csv" || entries[1].Name() != "2024-Февраль.html" {
		t.Fatalf("unexpected files: %v", entries)
	}
	if len(published) != 1 || published[0].Year != 2024 || published[0].Month != time.February {
		t.Fatalf("unexpected months published: %+v", published)
	}
	doc := published[0]
	if len(doc.Table.Rows) != 29 || doc.Table.Rows[28].Cells[0] != "29 фев" || doc.Table.Rows[28].Cells[2] != "Память святого." {
		t.Fatalf("unexpected February preview: %+v", doc.Table)
	}
	if len(doc.Files) != 2 || !slices.Contains(doc.Files, "2024-Февраль.csv") || !slices.Contains(doc.Files, "2024-Февраль.html") {
		t.Fatalf("unexpected preview files: %v", doc.Files)
	}
}

func TestGenerateCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := (Generator{}).Generate(ctx, 2024, []time.Month{time.January}, t.TempDir(), nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
