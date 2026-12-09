// Package calendar reads the day pages published by days.pravoslavie.ru.
package calendar

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"golang.org/x/text/encoding/charmap"
)

type Day struct {
	Date         time.Time
	Week         string
	Tone         int // 1–8, or 0 when the calendar omits the tone.
	Celebrations []string
	Saints       []string
}

// Client's zero value reads the public calendar. BaseURL can point to a mirror
// containing the same YYYYMMDD.html pages, indexed by Julian date.
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

const defaultBaseURL = "https://days.pravoslavie.ru/Days"
const maxPageBytes = 8 << 20

var defaultHTTPClient = &http.Client{Timeout: 30 * time.Second}

func (c Client) Fetch(ctx context.Context, date time.Time) (Day, error) {
	base := c.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	stamp := julianDate(date)
	file := stamp + ".html"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/"+file, nil)
	if err != nil {
		return Day{}, err
	}
	client := c.HTTPClient
	if client == nil {
		client = defaultHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Day{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Day{}, fmt.Errorf("на сайте отсутствует страница этого дня (HTTP 404): %s", req.URL)
	}
	if resp.StatusCode != http.StatusOK {
		return Day{}, fmt.Errorf("%s: HTTP %s", req.URL, resp.Status)
	}
	if resp.Request != nil && path.Base(resp.Request.URL.Path) != file {
		return Day{}, fmt.Errorf("календарь перенаправил %s на %s", req.URL, resp.Request.URL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
	if err != nil {
		return Day{}, fmt.Errorf("%s: %w", req.URL, err)
	}
	if len(raw) > maxPageBytes {
		return Day{}, fmt.Errorf("%s: страница превышает %d байт", req.URL, maxPageBytes)
	}
	doc, err := html.Parse(decodedHTML(raw, resp.Header.Get("Content-Type")))
	if err != nil {
		return Day{}, fmt.Errorf("%s: %w", req.URL, err)
	}
	day, err := parseDay(doc, date, stamp)
	if err != nil {
		return Day{}, fmt.Errorf("%s: %w", req.URL, err)
	}
	return day, nil
}

func decodedHTML(raw []byte, contentType string) io.Reader {
	enc, name, certain := charset.DetermineEncoding(raw, contentType)
	if name == "windows-1252" && !certain {
		// Unlabelled old Russian pages use Windows-1251. On a UTF-8 page
		// the first 1024 bytes inspected by DetermineEncoding can be ASCII.
		if utf8.Valid(raw) {
			return bytes.NewReader(raw)
		}
		enc = charmap.Windows1251
	}
	return enc.NewDecoder().Reader(bytes.NewReader(raw))
}

// The site uses the Julian civil date in its filenames. Convert via the Julian
// day number so century leap days (including 29 February 2100 Julian) survive.
func julianDate(date time.Time) string {
	year, month, day := date.Date()
	a := (14 - int(month)) / 12
	y := year + 4800 - a
	m := int(month) + 12*a - 3
	jdn := day + (153*m+2)/5 + 365*y + y/4 - y/100 + y/400 - 32045

	c := jdn + 32082
	d := (4*c + 3) / 1461
	e := c - (1461*d)/4
	m = (5*e + 2) / 153
	return fmt.Sprintf("%04d%02d%02d", d-4800+m/10, m+3-12*(m/10), e-(153*m+2)/5+1)
}
