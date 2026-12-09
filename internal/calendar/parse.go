package calendar

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

var (
	dataAssignment = regexp.MustCompile(`\bDATA\s*=\s*\{`)
	tonePattern    = regexp.MustCompile(`(?i)^глас\s+([1-8])(?:-й)?\.?$`)
	punctuation    = strings.NewReplacer(" .", ".", " ,", ",", " ;", ";", " :", ":", " )", ")")
)

func parseDay(doc *html.Node, date time.Time, stamp string) (Day, error) {
	day := Day{Date: date}
	var weekSpans []string
	saints := make(map[int]string)
	for n := range doc.Descendants() {
		switch n.DataAtom {
		case atom.Script:
			if n.FirstChild != nil {
				if got := calendarStamp(n.FirstChild.Data); got != "" && got != stamp {
					return Day{}, fmt.Errorf("запрошена дата %s по старому стилю, календарь вернул %s", stamp, got)
				}
			}
		case atom.Span:
			if len(weekSpans) < 2 && (hasClass(n, "DD_NED") || hasClass(n, "DD_GLAS") || hasClass(n, "DD_POST")) {
				if value := textOf(n); value != "" {
					weekSpans = append(weekSpans, value)
				}
			}
		case atom.Div:
			// The legacy layout selects the spans by their position, even
			// when either label has no CSS class.
			if len(weekSpans) < 2 && hasClass(n, "DD_TEXT") {
				if labels := legacyWeekSpans(n); len(labels) > len(weekSpans) {
					weekSpans = labels
				}
			}
		case atom.P:
			if !hasClass(n, "DP_TEXT") {
				continue
			}
			for _, class := range classes(n) {
				index, ok := strings.CutPrefix(class, "DPN_")
				if !ok {
					continue
				}
				if index == "-1" {
					day.Celebrations = append(day.Celebrations, celebrationNames(n)...)
				} else if i, err := strconv.Atoi(index); err == nil && i > 0 {
					if value := textOf(n); value != "" {
						saints[i] = value
					}
				}
			}
		}
	}
	if len(day.Celebrations) == 0 && len(saints) == 0 {
		return Day{}, errors.New("на странице нет записей месяцеслова или великих праздников")
	}
	for _, index := range slices.Sorted(maps.Keys(saints)) {
		day.Saints = append(day.Saints, saints[index])
	}
	for _, value := range weekSpans {
		if match := tonePattern.FindStringSubmatch(value); match != nil {
			day.Tone, _ = strconv.Atoi(match[1])
		} else {
			day.Week = strings.TrimSpace(day.Week + " " + value)
		}
	}
	return day, nil
}

func legacyWeekSpans(entries *html.Node) []string {
	for table := entries.PrevSibling; table != nil; table = table.PrevSibling {
		if table.Type != html.ElementNode {
			continue
		}
		if table.DataAtom != atom.Table {
			break
		}
		for cell := range table.Descendants() {
			if cell.DataAtom != atom.Td {
				continue
			}
			var values []string
			for child := range cell.ChildNodes() {
				if child.DataAtom == atom.Span && len(values) < 2 {
					values = append(values, textOf(child))
				}
			}
			return values
		}
		break
	}
	return nil
}

func calendarStamp(script string) string {
	loc := dataAssignment.FindStringIndex(script)
	if loc == nil {
		return ""
	}
	var data struct {
		YMD string `json:"ymd"`
	}
	if json.NewDecoder(strings.NewReader(script[loc[1]-1:])).Decode(&data) != nil {
		return ""
	}
	return data.YMD
}

func classes(n *html.Node) []string {
	for _, a := range n.Attr {
		if a.Key == "class" {
			return strings.Fields(a.Val)
		}
	}
	return nil
}

func hasClass(n *html.Node, class string) bool { return slices.Contains(classes(n), class) }

func celebrationNames(p *html.Node) []string {
	var names []string
	for n := range p.ChildNodes() {
		if n.DataAtom == atom.Span {
			if value := textOf(n); value != "" {
				names = append(names, value)
			}
		}
	}
	if len(names) == 0 {
		if value := textOf(p); value != "" {
			names = append(names, value)
		}
	}
	return names
}

func textOf(node *html.Node) string {
	var b strings.Builder
	for n := range node.Descendants() {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.DataAtom == atom.Br:
			b.WriteByte(' ')
		}
	}
	return punctuation.Replace(strings.Join(strings.Fields(b.String()), " "))
}
