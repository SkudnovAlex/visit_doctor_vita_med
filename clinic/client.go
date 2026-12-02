package clinic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sort"
	"strings"

	"golang.org/x/net/html"
)

// Client читает расписание и поддерживает сессию сайта клиники.
type Client struct {
	cfg    Settings
	client *http.Client
	token  string
}

func New(c Settings) *Client {
	jar, _ := cookiejar.New(nil)
	return &Client{cfg: c, client: &http.Client{Timeout: c.Timeout, Jar: jar, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}}
}

func readResponse(resp *http.Response) (string, error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}
func (c *Client) refresh(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.PageURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("clinic page request failed")
	}
	body, err := readResponse(resp)
	if err != nil {
		return err
	}
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return err
	}
	c.token = ""
	walk(doc, func(n *html.Node) {
		if n.Data == "meta" && attr(n, "name") == "csrf-token" {
			c.token = attr(n, "content")
		}
	})
	if c.token == "" {
		return fmt.Errorf("csrf-token missing from clinic page")
	}
	return nil
}
func (c *Client) post(ctx context.Context, endpoint, date string) (string, error) {
	if c.token == "" {
		if err := c.refresh(ctx); err != nil {
			return "", err
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		data := map[string]any{"vendorId": c.cfg.VendorID, "branchId": c.cfg.BranchID, "doctorId": c.cfg.DoctorID, "compId": fmt.Sprintf("%d_%d_%d", c.cfg.BranchID, c.cfg.VendorID, c.cfg.DoctorID)}
		if date != "" {
			data["date"] = date
		}
		payload, _ := json.Marshal(data)
		form := url.Values{"_csrf": {c.token}, "data": {string(payload)}}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("X-CSRF-Token", c.token)
		req.Header.Set("X-Requested-With", "XMLHttpRequest")
		req.Header.Set("Referer", c.cfg.PageURL)
		page, _ := url.Parse(c.cfg.PageURL)
		req.Header.Set("Origin", page.Scheme+"://"+page.Host)
		resp, err := c.client.Do(req)
		if err != nil {
			return "", fmt.Errorf("clinic schedule request failed")
		}
		if attempt == 0 && (resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusForbidden) {
			resp.Body.Close()
			if err := c.refresh(ctx); err != nil {
				return "", err
			}
			continue
		}
		return readResponse(resp)
	}
	return "", fmt.Errorf("clinic request failed after session refresh")
}

func (c *Client) Slots(ctx context.Context) ([]Slot, error) {
	body, err := c.post(ctx, c.cfg.DatesURL, "")
	if err != nil {
		return nil, err
	}
	dates, err := parseDates(body)
	if err != nil {
		return nil, err
	}
	unique := map[string]Slot{}
	for _, date := range dates {
		body, err := c.post(ctx, c.cfg.TimesURL, date)
		if err != nil {
			return nil, err
		}
		slots, err := parseTimes(body, date)
		if err != nil {
			return nil, err
		}
		for _, s := range slots {
			unique[s.Key()] = s
		}
	}
	result := make([]Slot, 0, len(unique))
	for _, s := range unique {
		result = append(result, s)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Key() < result[j].Key() })
	return result, nil
}
