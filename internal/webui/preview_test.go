package webui

import (
	"archive/zip"
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/app"
	"github.com/kaaleksandr/PravScheduler/internal/calendar"
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

func TestEditGeneratedPreview(t *testing.T) {
	dir := t.TempDir()
	year := time.Now().Year()
	var duringGeneration func()
	handler, err := New(dir, func(_ context.Context, year int, months []time.Month, out string, formats []string, report func(app.Progress)) error {
		if duringGeneration != nil {
			duringGeneration()
		}
		month := months[0]
		days := make([]calendar.Day, time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day())
		for i := range days {
			days[i].Date = time.Date(year, month, i+1, 0, 0, 0, 0, time.UTC)
		}
		days[0].Celebrations = []string{"Праздник"}
		files, table, err := schedule.WriteMonthFormats(out, days, formats)
		if err == nil {
			report(app.Progress{Document: &app.Document{Month: month, Year: year, Table: table, Files: files}})
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var token string
	request := func(method, path, contentType, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://localhost"+path, strings.NewReader(body))
		r.Header.Set("X-PravScheduler-Token", token)
		r.Header.Set("Content-Type", contentType)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	page := request("GET", "/", "", "")
	match := regexp.MustCompile(`name="pravscheduler-token" content="([a-f0-9]+)"`).FindStringSubmatch(page.Body.String())
	if len(match) != 2 {
		t.Fatal("missing API token")
	}
	token = match[1]
	generate := func(month int, out string, formats ...string) update {
		t.Helper()
		params := url.Values{"year": {strconv.Itoa(year)}, "month": {strconv.Itoa(month)}, "dir": {out}, "format": formats}
		response := request("POST", "/api/generate", "application/x-www-form-urlencoded", params.Encode())
		dec := json.NewDecoder(response.Body)
		for dec.More() {
			var event update
			if err := dec.Decode(&event); err != nil {
				t.Fatal(err)
			}
			if event.Document != nil && event.EditID != "" {
				return event
			}
		}
		t.Fatalf("generation returned no editable document (HTTP %d)", response.Code)
		return update{}
	}
	save := func(id string, rows any, status int) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{"editId": id, "rows": rows})
		if err != nil {
			t.Fatal(err)
		}
		response := request("POST", "/api/preview", "application/json", string(body))
		if response.Code != status {
			t.Fatalf("edit returned HTTP %d: %s", response.Code, response.Body)
		}
		if status != http.StatusOK {
			return ""
		}
		var reply update
		if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil || reply.EditID == "" || reply.EditID == id {
			t.Fatalf("invalid edit response %q: %v", response.Body, err)
		}
		return reply.EditID
	}

	january := generate(1, dir, "html", "xlsx")
	rows := make([][]string, len(january.Document.Table.Rows))
	for i := range rows {
		rows[i] = january.Document.Table.Rows[i].Cells[:]
	}
	rows[0][4] = "08:00 Литургия"
	duringGeneration = func() { save(january.EditID, rows, http.StatusConflict) }
	generate(2, t.TempDir(), "csv")
	duringGeneration = nil
	save(january.EditID, rows[1:], http.StatusBadRequest)
	rows[0] = append(rows[0], "лишняя ячейка")
	save(january.EditID, rows, http.StatusBadRequest)
	rows[0] = rows[0][:5]

	// Force publication to fail, then retry using the same edit ID.
	stem := strconv.Itoa(year) + "-Январь"
	staging := filepath.Join(dir, "."+stem+".tmp")
	if err := os.Mkdir(staging, 0700); err != nil {
		t.Fatal(err)
	}
	save(january.EditID, rows, http.StatusInternalServerError)
	if err := os.Remove(staging); err != nil {
		t.Fatal(err)
	}
	nextID := save(january.EditID, rows, http.StatusOK)
	// If the first response was lost, retrying must return the same ID even
	// when another process has since locked the files for writing.
	if err := os.Mkdir(staging, 0700); err != nil {
		t.Fatal(err)
	}
	if id := save(january.EditID, rows, http.StatusOK); id != nextID {
		t.Fatalf("retried save returned %q; want %q", id, nextID)
	}
	if err := os.Remove(staging); err != nil {
		t.Fatal(err)
	}
	rows[0][4] = "Устаревшая правка"
	save(january.EditID, rows, http.StatusConflict)
	html, err := os.ReadFile(filepath.Join(dir, stem+".html"))
	if err != nil || !strings.Contains(string(html), "<td>08:00 Литургия</td>") || !strings.Contains(string(html), `<tr class="highlight"><td>1 янв</td>`) {
		t.Fatalf("edited HTML lost cell contents or emphasis: %v", err)
	}
	book, err := zip.OpenReader(filepath.Join(dir, stem+".xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := fs.ReadFile(&book.Reader, "xl/worksheets/sheet1.xml")
	book.Close()
	if err != nil || !strings.Contains(string(sheet), `r="E4" s="6" t="inlineStr"><is><t xml:space="preserve">08:00 Литургия</t>`) {
		t.Fatalf("edited spreadsheet lost cell contents, coordinates or style: %v", err)
	}
	generate(1, dir, "html")
	save(nextID, rows, http.StatusConflict)
}
