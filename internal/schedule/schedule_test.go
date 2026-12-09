package schedule

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/calendar"
)

func leapFebruary() []calendar.Day {
	days := make([]calendar.Day, 29)
	for i := range days {
		days[i].Date = time.Date(2024, time.February, i+1, 0, 0, 0, 0, time.UTC)
	}
	days[0].Saints = []string{"Первый <святой> & спутники", "Второй святой"}
	days[1].Saints = []string{"Память"}
	days[1].Celebrations = []string{"Первый праздник.", "Второй."}
	days[1].Week, days[1].Tone = "Седмица.", 3
	return days
}

func readPart(t *testing.T, path, part string, document any) {
	t.Helper()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, file := range z.File {
		r, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		dec := xml.NewDecoder(r)
		for {
			_, err = dec.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("%s: %v", file.Name, err)
			}
		}
		r.Close()
	}
	r, err := z.Open(part)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := xml.NewDecoder(r).Decode(document); err != nil {
		t.Fatal(err)
	}
}

func TestEditableOfficeSchedules(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Расписания")
	paths, err := WriteMonth(dir, leapFebruary())
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 || filepath.Base(paths[0]) != "2024-Февраль.docx" || filepath.Base(paths[1]) != "2024-Февраль.xlsx" {
		t.Fatalf("unexpected paths: %v", paths)
	}
	var document struct {
		Rows []struct {
			Cells []struct {
				Text string `xml:"p>r>t"`
			} `xml:"tc"`
		} `xml:"body>tbl>tr"`
	}
	var sheet struct {
		Rows []struct {
			Cells []struct {
				Text  string `xml:"is>t"`
				Ref   string `xml:"r,attr"`
				Style int    `xml:"s,attr"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
		Merges []struct {
			Ref string `xml:"ref,attr"`
		} `xml:"mergeCells>mergeCell"`
	}
	readPart(t, paths[0], "word/document.xml", &document)
	readPart(t, paths[1], "xl/worksheets/sheet1.xml", &sheet)
	if len(document.Rows) != 32 || len(sheet.Rows) != 32 {
		t.Fatalf("row count: docx %d, xlsx %d", len(document.Rows), len(sheet.Rows))
	}
	checks := map[int][]string{
		0:  {"Расписание Богослужений"},
		1:  {"Февраль 2024 года."},
		2:  {"Дата", "День недели", "Месяцеслов", "Переходящие праздники", "Богослужение"},
		3:  {"1 фев", "четверг", "Первый <святой> & спутники", "", ""},
		4:  {"2 фев", "пятница", "Первый праздник. Второй.", "Седмица. Глас 3-й.", ""},
		31: {"29 фев", "четверг", "", "", ""},
	}
	for row, expected := range checks {
		var docx, xlsx []string
		for _, cell := range document.Rows[row].Cells {
			docx = append(docx, cell.Text)
		}
		for _, cell := range sheet.Rows[row].Cells {
			xlsx = append(xlsx, cell.Text)
		}
		if !reflect.DeepEqual(expected, docx) || !reflect.DeepEqual(expected, xlsx) {
			t.Fatalf("row %d: docx %q, xlsx %q, want %q", row+1, docx, xlsx, expected)
		}
	}
	if len(sheet.Merges) != 2 || sheet.Merges[0].Ref != "A1:E1" || sheet.Merges[1].Ref != "A2:E2" {
		t.Fatalf("merged ranges: %v", sheet.Merges)
	}
	// Commemorations use bold type, with red on feasts and Sundays.
	if sheet.Rows[3].Cells[2].Style != 5 || sheet.Rows[4].Cells[2].Style != 7 || sheet.Rows[6].Cells[0].Style != 6 {
		t.Fatal("incorrect styles on normal day, feast or Sunday")
	}
	if sheet.Rows[31].Cells[4].Ref != "E32" {
		t.Fatal("missing service cell on the last day")
	}
}

func TestWriteMonthRestoresPreviousOutput(t *testing.T) {
	dir := t.TempDir()
	doc := filepath.Join(dir, "2024-Февраль.docx")
	xls := filepath.Join(dir, "2024-Февраль.xlsx")
	if err := os.WriteFile(doc, []byte("previous document"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(xls, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteMonth(dir, leapFebruary()); err == nil {
		t.Fatal("expected failure replacing a directory")
	}
	got, err := os.ReadFile(doc)
	if err != nil || string(got) != "previous document" {
		t.Fatalf("failed to restore first document: %q, %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("unexpected remaining files: %v, %v", entries, err)
	}
}
