package webui

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/app"
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

type savedPreview struct {
	year           int
	month          time.Month
	dir            string
	formats        []string
	table          schedule.Table
	previousID     string // Allows retrying the last save if its response was lost.
	columnsChanged bool
}

func (s *server) rememberPreview(doc *app.Document, dir string, formats []string) string {
	// As in the month selector, keep the latest generation of each month.
	for id, previous := range s.previews {
		if previous.year == doc.Year && previous.month == doc.Month {
			delete(s.previews, id)
		}
	}
	table := doc.Table
	table.Headers = slices.Clone(table.Headers)
	table.ColumnKinds = slices.Clone(table.ColumnKinds)
	table.Rows = slices.Clone(table.Rows)
	for i := range table.Rows {
		table.Rows[i].Cells = slices.Clone(table.Rows[i].Cells)
	}
	id := rand.Text()
	s.previews[id] = savedPreview{year: doc.Year, month: doc.Month, dir: dir, formats: slices.Clone(formats), table: table}
	return id
}

func (s *server) findPreview(editID string) (string, savedPreview) {
	if preview, ok := s.previews[editID]; ok {
		return editID, preview
	}
	for currentID, preview := range s.previews {
		if preview.previousID == editID {
			return currentID, preview
		}
	}
	return "", savedPreview{}
}

type editedRow struct {
	Highlight bool      `json:"highlight"`
	Cells     []*string `json:"cells"`
}

type previewEdit struct {
	EditID      string      `json:"editId"`
	Headers     []*string   `json:"headers"`
	ColumnKinds []string    `json:"columnKinds"`
	Rows        [][]*string `json:"rows"` // Older clients edit cells in place.
	TableRows   []editedRow `json:"tableRows"`
}

func (edit previewEdit) apply(table schedule.Table, formats []string) (schedule.Table, error) {
	if (edit.Headers == nil) != (edit.ColumnKinds == nil) || edit.Headers != nil && edit.Rows != nil {
		return table, fmt.Errorf("Передайте заголовки и типы столбцов вместе со строками таблицы.")
	}
	if edit.Headers != nil {
		table.Headers = make([]string, len(edit.Headers))
		for i, header := range edit.Headers {
			if header == nil {
				return table, fmt.Errorf("Заголовок столбца должен быть текстом.")
			}
			table.Headers[i] = *header
		}
		table.ColumnKinds = edit.ColumnKinds
	}
	if edit.Rows != nil {
		if len(edit.Rows) != len(table.Rows) {
			return table, fmt.Errorf("Изменилось количество строк таблицы.")
		}
		for i, cells := range edit.Rows {
			edit.TableRows = append(edit.TableRows, editedRow{Highlight: table.Rows[i].Highlight, Cells: cells})
		}
	}
	table.Rows = make([]schedule.Row, len(edit.TableRows))
	for i, entry := range edit.TableRows {
		row := schedule.Row{Highlight: entry.Highlight, Cells: make([]string, len(entry.Cells))}
		for j, value := range entry.Cells {
			if value == nil {
				return table, fmt.Errorf("Значение ячейки должно быть текстом.")
			}
			row.Cells[j] = *value
		}
		table.Rows[i] = row
	}
	return table, table.Validate(formats)
}

func (s *server) savePreview(w http.ResponseWriter, r *http.Request) {
	var edit previewEdit
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&edit); err != nil || edit.EditID == "" || (edit.Rows == nil) == (edit.TableRows == nil) || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "Не удалось прочитать изменения таблицы.", http.StatusBadRequest)
		return
	}
	if !s.active.TryLock() {
		http.Error(w, "Идёт запись расписания. Повторите сохранение после её завершения.", http.StatusConflict)
		return
	}
	defer s.active.Unlock()
	currentID, preview := s.findPreview(edit.EditID)
	// A request without column metadata could not have made a layout change.
	if currentID == "" || currentID != edit.EditID && preview.columnsChanged && edit.Headers == nil {
		http.Error(w, "Эта версия расписания уже устарела.", http.StatusConflict)
		return
	}
	table, err := edit.apply(preview.table, preview.formats)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if currentID == edit.EditID {
		if _, err := schedule.WriteTableFormats(preview.dir, preview.year, preview.month, table, preview.formats); err != nil {
			http.Error(w, fmt.Sprintf("Не удалось сохранить изменения. %v", err), http.StatusInternalServerError)
			return
		}
		delete(s.previews, edit.EditID)
		preview.columnsChanged = !slices.Equal(table.Headers, preview.table.Headers) || !slices.Equal(table.ColumnKinds, preview.table.ColumnKinds)
		preview.table = table
		preview.previousID = edit.EditID
		currentID = rand.Text()
		s.previews[currentID] = preview
	} else if !reflect.DeepEqual(table, preview.table) {
		http.Error(w, "Эта версия расписания уже устарела.", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]string{"editId": currentID})
}
