// Package schedule builds and exports monthly service schedules.
package schedule

import (
	"fmt"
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
	Title   string    `json:"title"`
	Month   string    `json:"month"`
	Headers [5]string `json:"headers"`
	Rows    []Row     `json:"rows"`
}

// Row contains the displayed cells and emphasis for one calendar day.
type Row struct {
	Number    int       `json:"-"`
	Highlight bool      `json:"highlight"`
	Cells     [5]string `json:"cells"`
}

// Body styles in excel.tmpl come in pairs: regular/bold, then red/red-bold.
func (row Row) ExcelStyle(column int) int {
	style := 4
	if row.Highlight {
		style += 2
	}
	if column == 2 {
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
		Title:   "Расписание Богослужений",
		Month:   fmt.Sprintf("%s %d года.", months[first.Month()], first.Year()),
		Headers: [5]string{"Дата", "День недели", "Месяцеслов", "Переходящие праздники", "Богослужение"},
		Rows:    make([]Row, 0, len(days)),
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
			Number:    i + 4,
			Highlight: len(day.Celebrations) > 0 || d.Weekday() == time.Sunday,
			Cells: [5]string{
				fmt.Sprintf("%d %s", d.Day(), shortMonths[d.Month()]),
				weekdays[d.Weekday()], commemoration, week, "",
			},
		})
	}
	return t, nil
}
