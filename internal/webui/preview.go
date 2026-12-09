package webui

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/app"
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

type savedPreview struct {
	year       int
	month      time.Month
	dir        string
	formats    []string
	table      schedule.Table
	previousID string // Allows retrying the last save if its response was lost.
}

func (s *server) rememberPreview(doc *app.Document, dir string, formats []string) string {
	// As in the month selector, keep the latest generation of each month.
	for id, previous := range s.previews {
		if previous.year == doc.Year && previous.month == doc.Month {
			delete(s.previews, id)
		}
	}
	table := doc.Table
	table.Rows = slices.Clone(table.Rows)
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

func (s *server) savePreview(w http.ResponseWriter, r *http.Request) {
	var edit struct {
		EditID string      `json:"editId"`
		Rows   [][]*string `json:"rows"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&edit); err != nil || edit.EditID == "" || edit.Rows == nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "Не удалось прочитать изменения таблицы.", http.StatusBadRequest)
		return
	}
	if !s.active.TryLock() {
		http.Error(w, "Идёт запись расписания. Повторите сохранение после её завершения.", http.StatusConflict)
		return
	}
	defer s.active.Unlock()
	currentID, preview := s.findPreview(edit.EditID)
	if currentID == "" {
		http.Error(w, "Эта версия расписания уже устарела.", http.StatusConflict)
		return
	}
	if len(edit.Rows) != len(preview.table.Rows) {
		http.Error(w, "Изменилось количество строк таблицы.", http.StatusBadRequest)
		return
	}
	rows := slices.Clone(preview.table.Rows)
	for i, cells := range edit.Rows {
		row := &rows[i]
		if len(cells) != len(row.Cells) {
			http.Error(w, "В каждой строке таблицы должно быть пять ячеек.", http.StatusBadRequest)
			return
		}
		for j, value := range cells {
			if value == nil {
				http.Error(w, "Значение ячейки должно быть текстом.", http.StatusBadRequest)
				return
			}
			row.Cells[j] = *value
		}
	}
	if currentID == edit.EditID {
		preview.table.Rows = rows
		if _, err := schedule.WriteTableFormats(preview.dir, preview.year, preview.month, preview.table, preview.formats); err != nil {
			http.Error(w, fmt.Sprintf("Не удалось сохранить изменения. %v", err), http.StatusInternalServerError)
			return
		}
		delete(s.previews, edit.EditID)
		preview.previousID = edit.EditID
		currentID = rand.Text()
		s.previews[currentID] = preview
	} else if !slices.Equal(rows, preview.table.Rows) {
		http.Error(w, "Эта версия расписания уже устарела.", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]string{"editId": currentID})
}
