package schedule

import (
	"archive/zip"
	"encoding/csv"
	"encoding/xml"
	"html"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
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

func TestSelectedExportsMatchPreview(t *testing.T) {
	dir := t.TempDir()
	days := leapFebruary()
	days[2].Saints = []string{"=2+2"}
	days[3].Saints = []string{"Память; \"цитата\""}
	paths, preview, err := WriteMonthFormats(dir, days, []string{"csv", "html"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 || len(paths) != 2 || filepath.Ext(paths[0]) != ".csv" || filepath.Ext(paths[1]) != ".html" {
		t.Fatalf("unexpected exports: %v, %v, %v", paths, entries, err)
	}
	if len(preview.Rows) != len(days) || !preview.Rows[1].Highlight || preview.Rows[0].Highlight || preview.Rows[2].Cells[2] != "=2+2" {
		t.Fatalf("incorrect preview data: %v", preview)
	}
	raw, err := os.ReadFile(paths[0])
	if err != nil || !strings.HasPrefix(string(raw), "\uFEFF") {
		t.Fatalf("read UTF-8 CSV: %v", err)
	}
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(raw), "\uFEFF")))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil || len(records) != len(preview.Rows)+1 || !reflect.DeepEqual(records[0], preview.Headers[:]) {
		t.Fatalf("CSV records: %v, %v", records, err)
	}
	for i, row := range preview.Rows {
		cells := slices.Clone(row.Cells)
		if i == 2 {
			cells[2] = "'=2+2"
		}
		if !reflect.DeepEqual(records[i+1], cells[:]) {
			t.Fatalf("CSV row %d: %v, want %v", i+1, records[i+1], cells)
		}
	}
	raw, err = os.ReadFile(paths[1])
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	for _, want := range []string{preview.Month, "Первый &lt;святой&gt; &amp; спутники", `<tr class="highlight"><td>2 фев</td>`, "<td>29 фев</td>"} {
		if !strings.Contains(html, want) {
			t.Errorf("missing from HTML: %s", want)
		}
	}
}

func TestFormatsValidatedBeforeWriting(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "output")
	for _, formats := range [][]string{nil, {"docx", "docx"}, {"csv", "../file"}} {
		if _, _, err := WriteMonthFormats(dir, leapFebruary(), formats); err == nil {
			t.Errorf("accepted invalid formats %q", formats)
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("unexpected output directory: %v", err)
	}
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

func TestEditedServiceInMonthlyFiles(t *testing.T) {
	dir := t.TempDir()
	formats := []string{"docx", "xlsx", "html", "csv"}
	paths, table, err := WriteMonthFormats(dir, leapFebruary(), formats)
	if err != nil {
		t.Fatal(err)
	}
	lines := []string{"09:00 — Литургия", "", "17:00 — Вечерня & исповедь"}
	service := strings.Join(lines, "\n")
	table.Rows[1].Cells[4] = service
	updated, err := WriteTableFormats(dir, 2024, time.February, table, formats)
	if err != nil || !reflect.DeepEqual(updated, paths) {
		t.Fatalf("update monthly files: %v, %v", updated, err)
	}
	var word struct {
		Rows []struct {
			Cells []struct {
				Lines  []string   `xml:"p>r>t"`
				Breaks []struct{} `xml:"p>r>br"`
			} `xml:"tc"`
		} `xml:"body>tbl>tr"`
	}
	readPart(t, paths[0], "word/document.xml", &word)
	if cell := word.Rows[4].Cells[4]; !reflect.DeepEqual(cell.Lines, lines) || len(cell.Breaks) != 2 {
		t.Fatalf("Word service cell: %+v", cell)
	}
	var sheet struct {
		Rows []struct {
			Cells []string `xml:"c>is>t"`
		} `xml:"sheetData>row"`
	}
	readPart(t, paths[1], "xl/worksheets/sheet1.xml", &sheet)
	if got := sheet.Rows[4].Cells[4]; got != service {
		t.Fatalf("Excel service cell: %q", got)
	}
	html, err := os.ReadFile(paths[2])
	if err != nil || !strings.Contains(string(html), "<td>"+strings.ReplaceAll(service, "&", "&amp;")+"</td>") {
		t.Fatalf("missing edited service in HTML: %v", err)
	}
	raw, err := os.ReadFile(paths[3])
	if err != nil {
		t.Fatal(err)
	}
	reader := csv.NewReader(strings.NewReader(string(raw)))
	reader.Comma = ';'
	records, err := reader.ReadAll()
	if err != nil || records[2][4] != service {
		t.Fatalf("CSV service cell: %v, %v", records, err)
	}
}

func TestEditedColumnsInMonthlyFiles(t *testing.T) {
	var table Table
	row := Row{Highlight: true}
	for i := 1; i <= 27; i++ {
		table.Headers = append(table.Headers, "Столбец "+strconv.Itoa(i))
		table.ColumnKinds = append(table.ColumnKinds, "custom")
		row.Cells = append(row.Cells, strconv.Itoa(i))
	}
	table.Headers[26], table.ColumnKinds[26], row.Cells[26] = "=Праздники", "saints", "+Память"
	table.Rows = []Row{row}
	paths, err := WriteTableFormats(t.TempDir(), 2024, time.February, table, []string{"csv", "html", "docx", "xlsx"})
	if err != nil {
		t.Fatal(err)
	}
	if table.Headers[26] != "=Праздники" || table.Rows[0].Cells[26] != "+Память" {
		t.Fatal("CSV formatting modified the table")
	}
	csvData, err := os.ReadFile(paths[0])
	if err != nil || !strings.Contains(string(csvData), ";'=Праздники\r\n") || !strings.Contains(string(csvData), ";'+Память\r\n") {
		t.Fatalf("CSV missing escaped header or value: %v", err)
	}
	page, err := os.ReadFile(paths[1])
	text := html.UnescapeString(string(page))
	if err != nil || !strings.Contains(text, `<td class="saints">+Память</td>`) || !strings.Contains(text, `<th scope="col">=Праздники</th>`) {
		t.Fatalf("HTML missing moved column: %v", err)
	}
	var word struct {
		Grid []struct{} `xml:"body>tbl>tblGrid>gridCol"`
		Rows []struct {
			Cells []struct {
				Span *struct {
					Val int `xml:"val,attr"`
				} `xml:"tcPr>gridSpan"`
				Bold *struct{} `xml:"p>r>rPr>b"`
				Text string    `xml:"p>r>t"`
			} `xml:"tc"`
		} `xml:"body>tbl>tr"`
	}
	readPart(t, paths[2], "word/document.xml", &word)
	if len(word.Grid) != 27 || word.Rows[0].Cells[0].Span.Val != 27 || word.Rows[1].Cells[0].Span.Val != 27 ||
		word.Rows[2].Cells[26].Text != table.Headers[26] || word.Rows[3].Cells[26].Text != row.Cells[26] ||
		word.Rows[3].Cells[26].Bold == nil || word.Rows[3].Cells[2].Bold != nil {
		t.Fatal("Word grid, title spans, or moved commemoration incorrect")
	}
	var sheet struct {
		Cols []struct{} `xml:"cols>col"`
		Rows []struct {
			Cells []struct {
				Ref   string `xml:"r,attr"`
				Style int    `xml:"s,attr"`
				Text  string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
		Merges []struct {
			Ref string `xml:"ref,attr"`
		} `xml:"mergeCells>mergeCell"`
	}
	readPart(t, paths[3], "xl/worksheets/sheet1.xml", &sheet)
	cell := sheet.Rows[3].Cells[26]
	if len(sheet.Cols) != 27 || sheet.Merges[1].Ref != "A2:AA2" || sheet.Rows[2].Cells[26].Text != table.Headers[26] ||
		cell.Ref != "AA4" || cell.Text != row.Cells[26] || cell.Style != 7 || sheet.Rows[3].Cells[2].Style != 6 {
		t.Fatal("Excel column range, labels or styles incorrect")
	}
}

func TestSingleEmptyColumn(t *testing.T) {
	table := Table{Headers: []string{""}, ColumnKinds: []string{"custom"}, Rows: []Row{{Cells: []string{""}}}}
	paths, err := WriteTableFormats(t.TempDir(), 2024, time.February, table, []string{"csv", "xlsx"})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil || string(data) != "\uFEFF\"\"\r\n\"\"\r\n" {
		t.Fatalf("empty CSV records: %q, %v", data, err)
	}
	var sheet struct {
		Merges []struct{} `xml:"mergeCells>mergeCell"`
	}
	readPart(t, paths[1], "xl/worksheets/sheet1.xml", &sheet)
	if len(sheet.Merges) != 0 {
		t.Fatal("single-column sheet should not have merged cells")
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
