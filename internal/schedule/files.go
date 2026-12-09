package schedule

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/calendar"
)

// WriteMonth creates or replaces both documents for one complete month.
// The paths returned on success are in DOCX, XLSX order.
func WriteMonth(outDir string, days []calendar.Day) ([]string, error) {
	paths, _, err := WriteMonthFormats(outDir, days, []string{"docx", "xlsx"})
	return paths, err
}

// WriteMonthFormats publishes the requested formats together and returns the
// displayed schedule and paths in the same order as formats.
func WriteMonthFormats(outDir string, days []calendar.Day, formats []string) ([]string, Table, error) {
	t, err := monthlyTable(days)
	if err != nil {
		return nil, Table{}, err
	}
	date := days[0].Date
	paths, err := WriteTableFormats(outDir, date.Year(), date.Month(), t, formats)
	if err != nil {
		return nil, Table{}, err
	}
	return paths, t, nil
}

// WriteTableFormats publishes the cells of a prepared schedule to its monthly files.
func WriteTableFormats(outDir string, year int, month time.Month, t Table, formats []string) (paths []string, err error) {
	if year < 1 || year > 9999 || month < time.January || month > time.December {
		return nil, fmt.Errorf("неверный год или месяц расписания")
	}
	if err := ValidateFormats(formats); err != nil {
		return nil, err
	}
	if err := t.Validate(formats); err != nil {
		return nil, err
	}
	stem := fmt.Sprintf("%d-%s", year, months[month])
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return nil, err
	}
	// A fixed staging directory keeps simultaneous writers for this month apart.
	stage := filepath.Join(outDir, "."+stem+".tmp")
	if err := os.Mkdir(stage, 0700); err != nil {
		if errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("рабочая папка %s уже существует. Проверьте, завершена ли предыдущая запись", stage)
		}
		return nil, err
	}
	keepStage := false
	defer func() {
		if !keepStage {
			err = errors.Join(err, os.RemoveAll(stage))
		}
	}()

	var files []replacement
	for _, format := range formats {
		name := stem + "." + format
		staged := filepath.Join(stage, name)
		file, err := os.Create(staged)
		if err != nil {
			return nil, err
		}
		writeErr := formatWriters[format](file, t)
		if err := errors.Join(writeErr, file.Close()); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		files = append(files, replacement{
			output: filepath.Join(outDir, name),
			staged: staged,
			backup: filepath.Join(stage, name+".previous"),
		})
	}
	for i := range files {
		if err := files[i].publish(); err != nil {
			var restoreErr error
			for j := i; j >= 0; j-- {
				restoreErr = errors.Join(restoreErr, files[j].restore())
			}
			if restoreErr != nil {
				keepStage = true
				return nil, fmt.Errorf("%w. Резервные копии сохранены в %s", errors.Join(err, restoreErr), stage)
			}
			return nil, err
		}
		paths = append(paths, files[i].output)
	}
	return paths, nil
}

type replacement struct {
	output, staged, backup string
	backedUp, installed    bool
}

func (r *replacement) publish() error {
	info, err := os.Lstat(r.output)
	switch {
	case err == nil:
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%s не является обычным файлом", r.output)
		}
		if err := os.Rename(r.output, r.backup); err != nil {
			return err
		}
		r.backedUp = true
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	if err := os.Rename(r.staged, r.output); err != nil {
		return err
	}
	r.installed = true
	return nil
}

func (r replacement) restore() error {
	if r.backedUp {
		return os.Rename(r.backup, r.output)
	}
	if r.installed {
		return os.Remove(r.output)
	}
	return nil
}
