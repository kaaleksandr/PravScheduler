// Package webui serves the local schedule form.
package webui

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kaaleksandr/PravScheduler/internal/app"
	"github.com/kaaleksandr/PravScheduler/internal/schedule"
)

// GenerateFunc creates schedules for the selected year and months. Progress
// callbacks run synchronously. A negative percentage means indeterminate.
type GenerateFunc func(ctx context.Context, year int, months []time.Month, outDir string, formats []string, progress func(app.Progress)) error

//go:embed index.html app.css app.js church.svg
var assets embed.FS

var form = template.Must(template.ParseFS(assets, "index.html"))

var monthNames = [...]string{
	"Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
	"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь",
}

type server struct {
	generate GenerateFunc
	token    string
	active   sync.Mutex
	previews map[string]savedPreview // Accessed under active during generation and edits.
	dirMu    sync.Mutex
	dir      string
}

// New constructs the form handler. Serve it on a loopback listener.
func New(defaultDir string, generate GenerateFunc) (http.Handler, error) {
	dir, err := filepath.Abs(defaultDir)
	if err != nil {
		return nil, err
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, err
	}
	s := &server{generate: generate, token: hex.EncodeToString(secret[:]), dir: dir, previews: make(map[string]savedPreview)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.index)
	files := http.FileServer(http.FS(assets))
	mux.Handle("GET /app.css", files)
	mux.Handle("GET /app.js", files)
	mux.Handle("GET /church.svg", files)
	mux.HandleFunc("GET /api/folders", s.folders)
	mux.HandleFunc("POST /api/generate", s.create)
	mux.HandleFunc("POST /api/preview", s.savePreview)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		if !strings.EqualFold(host, "localhost") && !net.ParseIP(host).IsLoopback() {
			http.Error(w, "Откройте приложение по локальному адресу.", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if strings.HasPrefix(r.URL.Path, "/api/") && r.Header.Get("X-PravScheduler-Token") != s.token {
			http.Error(w, "Обновите страницу приложения.", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

func (s *server) outputDir() string {
	s.dirMu.Lock()
	defer s.dirMu.Unlock()
	return s.dir
}

type monthOption struct {
	Number   time.Month
	Name     string
	Selected bool
}

type formData struct {
	Years        []int
	SelectedYear int
	Months       []monthOption
	Dir, Token   string
}

func defaults(now time.Time) formData {
	next := time.Date(now.Year(), now.Month()+1, 1, 0, 0, 0, 0, now.Location())
	data := formData{Years: []int{now.Year(), now.Year() + 1}, SelectedYear: next.Year()}
	for i, name := range monthNames {
		month := time.Month(i + 1)
		data.Months = append(data.Months, monthOption{month, name, month == next.Month()})
	}
	return data
}

func (s *server) index(w http.ResponseWriter, r *http.Request) {
	data := defaults(time.Now())
	data.Dir = s.outputDir()
	data.Token = s.token
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	form.Execute(w, data)
}

func (s *server) folders(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("path")
	if dir == "" {
		dir = s.outputDir()
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		http.Error(w, fmt.Sprintf("Не удалось определить путь к папке. %v", err), http.StatusBadRequest)
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		http.Error(w, fmt.Sprintf("Не удалось открыть папку. %v", err), http.StatusBadRequest)
		return
	}
	type folder struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	list := struct {
		Path    string   `json:"path"`
		Parent  string   `json:"parent"`
		Folders []folder `json:"folders"`
	}{dir, filepath.Dir(dir), []folder{}}
	for _, entry := range entries {
		if entry.IsDir() {
			list.Folders = append(list.Folders, folder{entry.Name(), filepath.Join(dir, entry.Name())})
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(list)
}

type update struct {
	app.Progress
	EditID string `json:"editId,omitempty"`
	Done   bool   `json:"done,omitempty"`
	Failed bool   `json:"failed,omitempty"`
}

func (s *server) create(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Не удалось прочитать параметры.", http.StatusBadRequest)
		return
	}
	year, err := strconv.Atoi(r.PostForm.Get("year"))
	current := time.Now().Year()
	if err != nil || year < current || year > current+1 {
		http.Error(w, "Выберите год из списка.", http.StatusBadRequest)
		return
	}
	var months []time.Month
	var selected [13]bool
	for _, value := range r.PostForm["month"] {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 12 || selected[n] {
			http.Error(w, "Проверьте выбранные месяцы.", http.StatusBadRequest)
			return
		}
		selected[n] = true
		months = append(months, time.Month(n))
	}
	if len(months) == 0 {
		http.Error(w, "Выберите хотя бы один месяц.", http.StatusBadRequest)
		return
	}
	formats := r.PostForm["format"]
	if err := schedule.ValidateFormats(formats); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	outDir := r.PostForm.Get("dir")
	if strings.TrimSpace(outDir) == "" {
		http.Error(w, "Укажите папку для документов.", http.StatusBadRequest)
		return
	}
	outDir, err = filepath.Abs(outDir)
	if err != nil {
		http.Error(w, fmt.Sprintf("Не удалось определить путь к папке. %v", err), http.StatusBadRequest)
		return
	}
	if !s.active.TryLock() {
		http.Error(w, "Идёт запись расписания. Дождитесь завершения.", http.StatusConflict)
		return
	}
	defer s.active.Unlock()
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	encoder := json.NewEncoder(w)
	writer := http.NewResponseController(w)
	send := func(u update) {
		if ctx.Err() == nil {
			if err := encoder.Encode(u); err != nil {
				cancel()
				return
			}
			if err := writer.Flush(); err != nil {
				cancel()
			}
		}
	}
	report := func(p app.Progress) {
		event := update{Progress: p}
		if p.Document != nil {
			event.EditID = s.rememberPreview(p.Document, outDir, formats)
		}
		send(event)
	}
	report(app.Progress{Percent: -1, Message: "Получаем данные календаря…"})
	if err := s.generate(ctx, year, months, outDir, formats, report); err != nil {
		send(update{Progress: app.Progress{Message: err.Error()}, Done: true, Failed: true})
		return
	}
	s.dirMu.Lock()
	s.dir = outDir
	s.dirMu.Unlock()
	send(update{Progress: app.Progress{Percent: 100, Message: "Документы сохранены в папке «" + outDir + "»."}, Done: true})
}
