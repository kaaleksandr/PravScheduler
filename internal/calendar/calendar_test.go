package calendar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/charmap"
)

func TestJulianDate(t *testing.T) {
	for gregorian, want := range map[string]string{
		"1900-03-13": "19000229",
		"2000-03-13": "20000229",
		"2018-04-08": "20180326",
		"2026-01-01": "20251219",
		"2100-03-14": "21000229",
		"2100-03-15": "21000301",
	} {
		date, err := time.Parse(time.DateOnly, gregorian)
		if err != nil {
			t.Fatal(err)
		}
		if got := julianDate(date); got != want {
			t.Errorf("%s: got %s, want %s", gregorian, got, want)
		}
	}
}

func TestArchivedEaster(t *testing.T) {
	page, err := os.ReadFile("../../TextFile1.xml")
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2018, 4, 8, 0, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Days/20180326.html" {
			t.Errorf("unexpected calendar path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write(page)
	}))
	defer server.Close()
	day, err := (Client{BaseURL: server.URL + "/Days/"}).Fetch(context.Background(), date)
	if err != nil {
		t.Fatal(err)
	}
	if day.Date != date || day.Week != "" || day.Tone != 0 ||
		!reflect.DeepEqual(day.Celebrations, []string{"Светлое Христово Воскресение. Пасха."}) ||
		len(day.Saints) != 3 || day.Saints[0] != "Собор Архангела Гавриила." {
		t.Fatalf("unexpected Easter entry: %+v", day)
	}
}

func TestDayMarkupAndEncodings(t *testing.T) {
	const heading = `<span class="DD_NED">Страстная седмица.</span>`
	const post = `<br><span class="DD_POST">Великий пост.</span>`
	const tone = `<SPAN CLASS="DD_GLAS">Глас&nbsp;3.</SPAN>`
	const entries = `<DIV CLASS="DD_TEXT"><P CLASS="DP_TEXT DPN_-1"><span>Праздник <b>один</b>.</span><span>Праздник два.</span></p>
	<p class="DPN_2 DP_TEXT">Вторая запись.</p><P class="DP_TEXT DPN_1">Первая <a>запись</a>.<img alt="Житие"></P></div>`
	for _, tt := range []struct {
		name        string
		spans       string
		week        string
		tone        int
		charset     string
		windows1251 bool
	}{
		{"normal", heading + tone + post, "Страстная седмица.", 3, "", false},
		{"legacy table", "<table><tr><td><span>Неделя.</span><span>Глас 2.</span></td></tr></table>", "Неделя.", 2, "", false},
		{"labelled CP1251", heading + post, "Страстная седмица. Великий пост.", 0, "; charset=windows-1251", true},
		{"unlabelled CP1251", heading + post, "Страстная седмица. Великий пост.", 0, "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			body := "<html><head><!--" + strings.Repeat("x", 1200) + "--></head><body>" + tt.spans + entries
			if tt.windows1251 {
				var err error
				body, err = charmap.Windows1251.NewEncoder().String(body)
				if err != nil {
					t.Fatal(err)
				}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/html"+tt.charset)
				fmt.Fprint(w, body)
			}))
			defer server.Close()
			day, err := (Client{BaseURL: server.URL}).Fetch(context.Background(), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if day.Week != tt.week || day.Tone != tt.tone ||
				!reflect.DeepEqual(day.Celebrations, []string{"Праздник один.", "Праздник два."}) ||
				!reflect.DeepEqual(day.Saints, []string{"Первая запись.", "Вторая запись."}) {
				t.Fatalf("unexpected day: %+v", day)
			}
		})
	}
}

func TestMissingDay(t *testing.T) {
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, tt := range []struct {
		name string
		want string
	}{
		{"missing", "404"},
		{"redirect", "перенаправил"},
		{"unexpected HTML", "нет записей"},
		{"different day", "вернул 20180326"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch tt.name {
				case "missing":
					http.NotFound(w, r)
				case "redirect":
					if r.URL.Path != "/today.html" {
						http.Redirect(w, r, "/today.html", http.StatusFound)
						return
					}
					fmt.Fprint(w, "<p class='DP_TEXT DPN_1'>Сегодня</p>")
				case "unexpected HTML":
					fmt.Fprint(w, "<title>Ведутся работы</title>")
				case "different day":
					fmt.Fprint(w, `<script>var DATA = {"ymd":"20180326"};</script><p class="DP_TEXT DPN_1">Запись</p>`)
				}
			}))
			defer server.Close()
			client := Client{BaseURL: server.URL}
			_, err := client.Fetch(context.Background(), date)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("expected %q, got %v", tt.want, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (Client{BaseURL: "http://127.0.0.1"}).Fetch(ctx, date); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
