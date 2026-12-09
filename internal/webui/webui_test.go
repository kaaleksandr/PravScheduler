package webui

import (
	"context"
	"encoding/json"
	"io"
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
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

func TestNextMonthDefaults(t *testing.T) {
	for _, day := range []time.Time{
		time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
		time.Date(2027, 1, 31, 0, 0, 0, 0, time.UTC),
	} {
		data := defaults(day)
		next := day.AddDate(0, 0, 1)
		if data.SelectedYear != next.Year() || len(data.Months) != 12 {
			t.Fatalf("defaults(%v) = %+v", day, data)
		}
		for _, month := range data.Months {
			if month.Selected != (month.Number == next.Month()) {
				t.Errorf("incorrect selected month after %v: %+v", day, month)
			}
		}
	}
}

func TestFormToGenerator(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "Расписания")
	year := time.Now().Year()
	calls := 0
	handler, err := New(dir, func(ctx context.Context, y int, m []time.Month, out string, formats []string, report func(app.Progress)) error {
		calls++
		if y != year || !reflect.DeepEqual(m, []time.Month{1, 10}) || out != target {
			t.Errorf("generator received %d %v %q", y, m, out)
		}
		if !reflect.DeepEqual(formats, []string{"html", "docx"}) {
			t.Errorf("generator received formats %v", formats)
		}
		report(app.Progress{Percent: 50, Message: "Обработан январь", Document: &app.Document{
			Month: time.January, Year: y, Table: schedule.Table{Month: "Январь"},
			Files: []string{"январь.html", "январь.docx"},
		}})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	const local = "http://127.0.0.1:8080"
	request := func(method, address, token string, values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, address, strings.NewReader(values.Encode()))
		r.Header.Set("X-PravScheduler-Token", token)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	page := request("GET", local+"/", "", nil)
	token := regexp.MustCompile(`name="pravscheduler-token" content="([a-f0-9]+)"`).FindStringSubmatch(page.Body.String())
	if len(token) != 2 || !strings.Contains(page.Body.String(), `name="month" value="10"`) {
		t.Fatal("form is missing its token or numeric month values")
	}
	data := url.Values{"year": {strconv.Itoa(year)}, "month": {"1", "10"}, "dir": {target}, "format": {"html", "docx"}}
	if code := request("POST", local+"/api/generate", "", data).Code; code != http.StatusForbidden {
		t.Fatalf("missing token returned %d", code)
	}
	if code := request("GET", "http://example.test/", "", nil).Code; code != http.StatusForbidden {
		t.Fatalf("foreign Host returned %d", code)
	}
	if code := request("POST", local+"/api/generate", token[1], url.Values{"year": {strconv.Itoa(year)}, "dir": {target}}).Code; code != http.StatusBadRequest {
		t.Fatalf("empty month list returned %d", code)
	}
	for _, invalid := range [][]string{nil, {"unknown"}, {"csv", "csv"}} {
		bad := url.Values{"year": data["year"], "month": data["month"], "dir": data["dir"], "format": invalid}
		if code := request("POST", local+"/api/generate", token[1], bad).Code; code != http.StatusBadRequest {
			t.Fatalf("formats %v returned %d", invalid, code)
		}
	}
	response := request("POST", local+"/api/generate", token[1], data)
	if response.Code != http.StatusOK || calls != 1 {
		t.Fatalf("generate returned %d, calls = %d", response.Code, calls)
	}
	dec := json.NewDecoder(response.Body)
	var updates []update
	for {
		var event update
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		updates = append(updates, event)
	}
	if len(updates) != 3 || updates[1].Percent != 50 || !updates[2].Done || updates[2].Failed || !strings.Contains(updates[2].Message, target) {
		t.Fatalf("unexpected progress: %+v", updates)
	}
	doc := updates[1].Document
	if doc == nil || doc.Month != time.January || doc.Year != year || doc.Table.Month != "Январь" || !reflect.DeepEqual(doc.Files, []string{"январь.html", "январь.docx"}) {
		t.Fatalf("unexpected preview: %+v", doc)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	list := request("GET", local+"/api/folders?path="+url.QueryEscape(dir), token[1], nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"name":"Расписания"`) {
		t.Fatalf("browse returned %d, %s", list.Code, list.Body)
	}
	current := request("GET", local+"/api/folders", token[1], nil)
	var selected struct{ Path string }
	if err := json.Unmarshal(current.Body.Bytes(), &selected); err != nil || selected.Path != target {
		t.Fatalf("default folder after generation: %q, err=%v", selected.Path, err)
	}
}
