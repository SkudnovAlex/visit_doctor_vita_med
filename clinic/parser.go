package clinic

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}
func hasClass(n *html.Node, class string) bool {
	for _, s := range strings.Fields(attr(n, "class")) {
		if s == class {
			return true
		}
	}
	return false
}
func walk(n *html.Node, fn func(*html.Node)) {
	fn(n)
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		walk(ch, fn)
	}
}
func nodeText(n *html.Node) string {
	var b strings.Builder
	walk(n, func(v *html.Node) {
		if v.Type == html.TextNode {
			b.WriteString(v.Data)
		}
	})
	return strings.TrimSpace(b.String())
}

var datePattern = regexp.MustCompile(`'([0-9]{4}-[0-9]{2}-[0-9]{2})'`)

func parseDates(body string) ([]string, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var dates []string
	var invalid bool
	var recognized bool
	walk(doc, func(n *html.Node) {
		if hasClass(n, "order_info") && nodeText(n) == "ВЫБЕРИТЕ ДАТУ" {
			recognized = true
		}
		if !hasClass(n, "button_date_free") {
			return
		}
		m := datePattern.FindStringSubmatch(attr(n, "onclick"))
		if len(m) != 2 {
			invalid = true
			return
		}
		if _, err := time.Parse("2006-01-02", m[1]); err != nil {
			invalid = true
			return
		}
		dates = append(dates, m[1])
	})
	if invalid || !recognized {
		return nil, fmt.Errorf("unexpected dates HTML")
	}
	return dates, nil
}
func parseTimes(body, date string) ([]Slot, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	var slots []Slot
	var invalid, recognized bool
	walk(doc, func(n *html.Node) {
		if hasClass(n, "order_info") && nodeText(n) == "ВЫБЕРИТЕ ВРЕМЯ" {
			recognized = true
		}
		if !hasClass(n, "button_time_free") {
			return
		}
		clock := nodeText(n)
		if _, err := time.Parse("15:04", clock); err != nil {
			invalid = true
			return
		}
		slots = append(slots, Slot{date, clock})
	})
	if invalid || !recognized {
		return nil, fmt.Errorf("unexpected times HTML")
	}
	return slots, nil
}
