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
	"reflect"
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
	saveEdit := func(id, field string, rows any, status int) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{"editId": id, field: rows})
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
	save := func(id string, rows any, status int) string {
		t.Helper()
		return saveEdit(id, "rows", rows, status)
	}

	january := generate(1, dir, "html", "xlsx")
	rows := make([][]string, len(january.Document.Table.Rows))
	for i := range rows {
		rows[i] = january.Document.Table.Rows[i].Cells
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

	// Insert before the first day and between two retained days, deleting the rest.
	edited := []schedule.Row{
		{Cells: []string{"Начало", "", "", "", ""}},
		january.Document.Table.Rows[0],
		{Cells: []string{"Вставка", "", "", "", ""}},
		january.Document.Table.Rows[2],
	}
	badRow := map[string]any{"cells": []any{"", "", nil, "", ""}}
	saveEdit(nextID, "tableRows", []any{badRow}, http.StatusBadRequest)
	structuralID := saveEdit(nextID, "tableRows", edited, http.StatusOK)
	if retry := saveEdit(nextID, "tableRows", edited, http.StatusOK); retry != structuralID {
		t.Fatalf("structural save retry returned %q; want %q", retry, structuralID)
	}
	saveEdit(nextID, "tableRows", edited[:1], http.StatusConflict)
	book, err = zip.OpenReader(filepath.Join(dir, stem+".xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	sheet, err = fs.ReadFile(&book.Reader, "xl/worksheets/sheet1.xml")
	book.Close()
	if err != nil || strings.Count(string(sheet), "<row ") != 3+len(edited) {
		t.Fatalf("unexpected spreadsheet rows after insert/delete: %v", err)
	}
	for i, row := range edited {
		want := `r="A` + strconv.Itoa(i+4) + `" s="` + strconv.Itoa(row.ExcelStyle("date")) + `" t="inlineStr"><is><t xml:space="preserve">` + row.Cells[0] + `</t>`
		if !strings.Contains(string(sheet), want) {
			t.Errorf("missing inserted or shifted cell %q", want)
		}
	}
	emptyID := saveEdit(structuralID, "tableRows", []schedule.Row{}, http.StatusOK)
	html, err = os.ReadFile(filepath.Join(dir, stem+".html"))
	if err != nil || strings.Contains(string(html), "<td>") {
		t.Fatalf("table body should be empty after deleting all rows: %v", err)
	}
	restoredID := saveEdit(emptyID, "tableRows", edited[:1], http.StatusOK)
	generate(1, dir, "html")
	save(restoredID, rows, http.StatusConflict)
}

func TestEditPreviewColumns(t *testing.T) {
	dir := t.TempDir()
	s := server{previews: make(map[string]savedPreview)}
	table := schedule.Table{
		Headers: []string{"Дата", "Богослужение"}, ColumnKinds: []string{"date", "service"},
		Rows: []schedule.Row{{Cells: []string{"1 янв", "Служба"}, Highlight: true}},
	}
	id := s.rememberPreview(&app.Document{Year: 2026, Month: time.January, Table: table}, dir, []string{"csv", "docx"})
	save := func(headers, kinds, rows any, status int) string {
		t.Helper()
		body, err := json.Marshal(map[string]any{"editId": id, "headers": headers, "columnKinds": kinds, "tableRows": rows})
		if err != nil {
			t.Fatal(err)
		}
		response := httptest.NewRecorder()
		s.savePreview(response, httptest.NewRequest("POST", "/api/preview", strings.NewReader(string(body))))
		if response.Code != status {
			t.Fatalf("edit returned HTTP %d: %s", response.Code, response.Body)
		}
		if status != http.StatusOK {
			return ""
		}
		var reply update
		if err := json.Unmarshal(response.Body.Bytes(), &reply); err != nil || reply.EditID == "" {
			t.Fatalf("invalid edit response %q: %v", response.Body, err)
		}
		return reply.EditID
	}
	headers := []string{"Примечание", "Время службы", "Место"}
	kinds := []string{"custom", "service", "custom"}
	rows := []schedule.Row{{Cells: []string{"Праздник", "08:00", "Храм"}, Highlight: true}}
	save(headers, kinds[:2], rows, http.StatusBadRequest)
	save(headers, []string{"custom", "other", "custom"}, rows, http.StatusBadRequest)
	save([]any{nil, "Время службы", "Место"}, kinds, rows, http.StatusBadRequest)
	save(headers, kinds, table.Rows, http.StatusBadRequest)
	save([]string{}, []string{}, []schedule.Row{}, http.StatusBadRequest)
	wideKinds := make([]string, 64)
	for i := range wideKinds {
		wideKinds[i] = "custom"
	}
	save(make([]string, len(wideKinds)), wideKinds, []schedule.Row{}, http.StatusBadRequest)

	staging := filepath.Join(dir, ".2026-Январь.tmp")
	if err := os.Mkdir(staging, 0700); err != nil {
		t.Fatal(err)
	}
	save(headers, kinds, rows, http.StatusInternalServerError)
	if !reflect.DeepEqual(s.previews[id].table, table) {
		t.Fatal("failed save changed the original columns or rows")
	}
	if err := os.Remove(staging); err != nil {
		t.Fatal(err)
	}
	nextID := save(headers, kinds, rows, http.StatusOK)
	if retried := save(headers, kinds, rows, http.StatusOK); retried != nextID {
		t.Fatal("repeated column edit returned a different revision")
	}
	save([]string{"Другое название", headers[1], headers[2]}, kinds, rows, http.StatusConflict)
	save(headers, []string{"custom", "custom", "custom"}, rows, http.StatusConflict)
	save(nil, nil, rows, http.StatusConflict)
	data, err := os.ReadFile(filepath.Join(dir, "2026-Январь.csv"))
	if err != nil || string(data) != "\uFEFFПримечание;Время службы;Место\r\nПраздник;08:00;Храм\r\n" {
		t.Fatalf("unexpected CSV after editing columns: %q, %v", data, err)
	}
}
