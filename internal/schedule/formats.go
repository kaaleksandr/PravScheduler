package schedule

import (
	"embed"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"strings"
)

//go:embed schedule.html
var htmlFile embed.FS

var htmlDocument = template.Must(template.ParseFS(htmlFile, "schedule.html"))

var formatWriters = map[string]func(io.Writer, Table) error{
	"docx": func(w io.Writer, t Table) error { return writePackage(w, wordParts, t) },
	"xlsx": func(w io.Writer, t Table) error { return writePackage(w, excelParts, t) },
	"html": func(w io.Writer, t Table) error { return htmlDocument.Execute(w, t) },
	"csv":  writeCSV,
}

// ValidateFormats checks the requested extensions before downloading or writing.
func ValidateFormats(formats []string) error {
	if len(formats) == 0 {
		return fmt.Errorf("выберите хотя бы один формат")
	}
	seen := make(map[string]bool)
	for _, format := range formats {
		if _, ok := formatWriters[format]; !ok {
			return fmt.Errorf("неизвестный формат %q", format)
		}
		if seen[format] {
			return fmt.Errorf("формат %q выбран дважды", format)
		}
		seen[format] = true
	}
	return nil
}

func writeCSV(w io.Writer, t Table) error {
	// Excel uses the BOM to identify UTF-8 and a semicolon in Russian locales.
	if _, err := io.WriteString(w, "\uFEFF"); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	c.Comma = ';'
	c.UseCRLF = true
	record := make([]string, len(t.Headers))
	writeRecord := func(values []string) error {
		// A blank line is skipped by CSV readers, so quote a lone empty cell.
		if len(values) == 1 && values[0] == "" {
			c.Flush()
			if err := c.Error(); err != nil {
				return err
			}
			_, err := io.WriteString(w, "\"\"\r\n")
			return err
		}
		for i, value := range values {
			trimmed := strings.TrimSpace(value)
			if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
				value = "'" + value
			}
			record[i] = value
		}
		return c.Write(record)
	}
	if err := writeRecord(t.Headers); err != nil {
		return err
	}
	for _, row := range t.Rows {
		if err := writeRecord(row.Cells); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}
