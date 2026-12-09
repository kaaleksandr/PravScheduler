// Package schedule builds and exports monthly service schedules.
package schedule

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/calendar"
)

var months = [...]string{
	"", "Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
	"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь",
}

var shortMonths = [...]string{
	"", "янв", "фев", "мар", "апр", "май", "июн",
	"июл", "авг", "сен", "окт", "ноя", "дек",
}

var weekdays = [...]string{
	"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота",
}

// MonthName returns the Russian lowercase nominative month name.
func MonthName(month time.Month) string {
	if month < time.January || month > time.December {
		return ""
	}
	return strings.ToLower(months[month])
}

// Table contains the monthly schedule shared by previews and exports.
type Table struct {
	Title       string   `json:"title"`
	Month       string   `json:"month"`
	Headers     []string `json:"headers"`
	ColumnKinds []string `json:"columnKinds"`
	Rows        []Row    `json:"rows"`
}

// Row contains the displayed cells and emphasis for one schedule entry.
type Row struct {
	Highlight bool     `json:"highlight"`
	Cells     []string `json:"cells"`
}

// Word grid widths are relative weights in twips; Excel uses character widths.
var columnWidths = map[string]struct{ word, excel int }{
	"date": {900, 10}, "weekday": {1350, 14}, "saints": {2400, 24},
	"week": {2200, 20}, "service": {2150, 25}, "custom": {2000, 20},
}

// Validate checks the editable columns and makes sure every row fits them.
func (t Table) Validate(formats []string) error {
	if len(t.Headers) < 1 || len(t.Headers) > 16384 {
		return fmt.Errorf("в таблице должно быть от 1 до 16384 столбцов")
	}
	if len(t.Headers) > 63 && slices.Contains(formats, "docx") {
		return fmt.Errorf("таблица Word поддерживает не более 63 столбцов")
	}
	if len(t.ColumnKinds) != len(t.Headers) {
		return fmt.Errorf("количество типов столбцов не совпадает с количеством заголовков")
	}
	for _, kind := range t.ColumnKinds {
		if _, ok := columnWidths[kind]; !ok {
			return fmt.Errorf("неизвестный тип столбца %q", kind)
		}
	}
	for _, row := range t.Rows {
		if len(row.Cells) != len(t.Headers) {
			return fmt.Errorf("число ячеек в строке должно совпадать с числом столбцов")
		}
	}
	return nil
}

// Body styles in excel.tmpl come in pairs: regular/bold, then red/red-bold.
func (row Row) ExcelStyle(kind string) int {
	style := 4
	if row.Highlight {
		style += 2
	}
	if kind == "saints" {
		style++
	}
	return style
}

func monthlyTable(days []calendar.Day) (Table, error) {
	if len(days) == 0 {
		return Table{}, fmt.Errorf("нет календарных данных для расписания")
	}
	first := days[0].Date
	last := time.Date(first.Year(), first.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	if len(days) != last.Day() {
		return Table{}, fmt.Errorf("ожидалось %d дней за месяц, получено %d", last.Day(), len(days))
	}

	t := Table{
		Title:       "Расписание Богослужений",
		Month:       fmt.Sprintf("%s %d года.", months[first.Month()], first.Year()),
		Headers:     []string{"Дата", "День недели", "Месяцеслов", "Переходящие праздники", "Богослужение"},
		ColumnKinds: []string{"date", "weekday", "saints", "week", "service"},
		Rows:        make([]Row, 0, len(days)),
	}
	for i, day := range days {
		d := day.Date
		if d.Year() != first.Year() || d.Month() != first.Month() || d.Day() != i+1 {
			return Table{}, fmt.Errorf("нарушен порядок дат расписания на %s", d.Format("02.01.2006"))
		}
		var commemoration string
		if len(day.Celebrations) > 0 {
			commemoration = strings.Join(day.Celebrations, " ")
		} else if len(day.Saints) > 0 {
			commemoration = day.Saints[0]
		}
		week := day.Week
		if day.Tone > 0 {
			week = strings.TrimSpace(fmt.Sprintf("%s Глас %d-й.", week, day.Tone))
		}
		t.Rows = append(t.Rows, Row{
			Highlight: len(day.Celebrations) > 0 || d.Weekday() == time.Sunday,
			Cells: []string{
				fmt.Sprintf("%d %s", d.Day(), shortMonths[d.Month()]),
				weekdays[d.Weekday()], commemoration, week, "",
			},
		})
	}
	return t, nil
}
