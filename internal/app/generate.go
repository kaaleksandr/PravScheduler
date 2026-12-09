// Package app coordinates calendar downloads and monthly schedule exports.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/calendar"
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

type Generator struct {
	Calendar calendar.Client
}

// Document describes the files published for one month and their shared contents.
type Document struct {
	Month time.Month     `json:"month"`
	Year  int            `json:"year"`
	Table schedule.Table `json:"table"`
	Files []string       `json:"files"`
}

type Progress struct {
	Percent  int       `json:"percent"`
	Message  string    `json:"message"`
	Document *Document `json:"document,omitempty"`
}

func (g Generator) Generate(ctx context.Context, year int, months []time.Month, out string, progress func(int, string)) error {
	return g.GenerateFormats(ctx, year, months, out, []string{"docx", "xlsx"}, func(p Progress) {
		if progress != nil {
			progress(p.Percent, p.Message)
		}
	})
}

func (g Generator) GenerateFormats(ctx context.Context, year int, months []time.Month, out string, formats []string, progress func(Progress)) error {
	if year < 1 || year > 9999 {
		return errors.New("год должен быть в диапазоне от 1 до 9999")
	}
	if len(months) == 0 {
		return errors.New("выберите хотя бы один месяц")
	}
	if strings.TrimSpace(out) == "" {
		return errors.New("укажите папку для расписаний")
	}
	if err := schedule.ValidateFormats(formats); err != nil {
		return err
	}
	months = slices.Clone(months)
	slices.Sort(months)
	months = slices.Compact(months)
	total := 0
	for _, month := range months {
		if month < time.January || month > time.December {
			return fmt.Errorf("номер месяца должен быть от 1 до 12, получено %d", month)
		}
		total += daysInMonth(year, month) + 1 // Include publication of each month.
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0755); err != nil {
		return fmt.Errorf("папка для расписаний: %w", err)
	}
	completed := 0
	report := func(message string, document *Document) {
		if progress != nil {
			progress(Progress{Percent: completed * 100 / total, Message: message, Document: document})
		}
	}
	for _, month := range months {
		days := make([]calendar.Day, daysInMonth(year, month))
		for i := range days {
			if err := ctx.Err(); err != nil {
				return err
			}
			date := time.Date(year, month, i+1, 0, 0, 0, 0, time.UTC)
			report("Загрузка календаря за "+date.Format("02.01.2006"), nil)
			day, err := g.Calendar.Fetch(ctx, date)
			if err != nil {
				return fmt.Errorf("календарь за %s: %w", date.Format("02.01.2006"), err)
			}
			days[i] = day
			completed++
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		report("Создание расписания за "+schedule.MonthName(month), nil)
		paths, table, err := schedule.WriteMonthFormats(out, days, formats)
		if err != nil {
			return fmt.Errorf("сохранение расписания за %s: %w", schedule.MonthName(month), err)
		}
		completed++
		names := make([]string, len(paths))
		for i, path := range paths {
			names[i] = filepath.Base(path)
		}
		report("Сохранено: "+strings.Join(names, ", "), &Document{
			Month: month, Year: year, Table: table, Files: names,
		})
	}
	return nil
}

func daysInMonth(year int, month time.Month) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
