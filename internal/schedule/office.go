package schedule

import (
	"archive/zip"
	"embed"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
	"text/template"
)

//go:embed *.tmpl
var officeTemplates embed.FS

var documents = template.Must(template.New("office").Funcs(template.FuncMap{
	"xml": func(value string) string {
		var escaped strings.Builder
		xml.EscapeText(&escaped, []byte(value))
		return escaped.String()
	},
	"column":     excelColumn,
	"oneBased":   func(index int) int { return index + 1 },
	"excelWidth": func(kind string) int { return columnWidths[kind].excel },
	"wordGrid":   wordGrid,
	"sheetRow":   func(index int) int { return index + 4 },
	"lines":      func(value string) []string { return strings.Split(value, "\n") },
}).ParseFS(officeTemplates, "*.tmpl"))

func excelColumn(number int) string {
	var name string
	for number > 0 {
		number--
		name = string(rune('A'+number%26)) + name
		number /= 26
	}
	return name
}

func wordGrid(kinds []string) []int {
	widths := make([]int, len(kinds))
	var total int
	for i, kind := range kinds {
		widths[i] = columnWidths[kind].word
		total += widths[i]
	}
	for i := range widths {
		widths[i] = widths[i] * 9000 / total
	}
	return widths
}

type part struct {
	path, template string
}

var wordParts = []part{
	{"[Content_Types].xml", "wordTypes"},
	{"_rels/.rels", "wordRoot"},
	{"word/document.xml", "wordDocument"},
}

var excelParts = []part{
	{"[Content_Types].xml", "excelTypes"},
	{"_rels/.rels", "excelRoot"},
	{"xl/workbook.xml", "workbook"},
	{"xl/_rels/workbook.xml.rels", "workbookRelationships"},
	{"xl/worksheets/sheet1.xml", "worksheet"},
	{"xl/styles.xml", "styles"},
}

func writePackage(w io.Writer, parts []part, t Table) error {
	archive := zip.NewWriter(w)
	for _, part := range parts {
		writer, err := archive.Create(part.path)
		if err == nil {
			err = documents.ExecuteTemplate(writer, part.template, t)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", part.path, err)
		}
	}
	return archive.Close()
}
