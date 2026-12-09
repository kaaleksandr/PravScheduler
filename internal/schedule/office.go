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
	"column": func(index int) string { return string(rune('A' + index)) },
	"lines":  func(value string) []string { return strings.Split(value, "\n") },
}).ParseFS(officeTemplates, "*.tmpl"))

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
