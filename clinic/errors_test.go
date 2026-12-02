package clinic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSlotsReadsAllDatesSortsAndDeduplicates(t *testing.T) {
	times := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			fmt.Fprint(w, `<meta name="csrf-token" content="token">`)
		case "/dates":
			fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free" onclick="timesLoad('2026-12-10')"></div><div class="button_date_free" onclick="timesLoad('2026-12-08')"></div>`)
		case "/times":
			times++
			if r.Method != http.MethodPost {
				t.Errorf("method=%s", r.Method)
			}
			if r.Header.Get("X-Requested-With") != "XMLHttpRequest" || r.Header.Get("X-CSRF-Token") != "token" || r.Header.Get("Origin") == "" || r.Header.Get("Referer") == "" || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/x-www-form-urlencoded") {
				t.Error("missing AJAX headers")
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			var data struct {
				Date string `json:"date"`
			}
			if err := json.Unmarshal([]byte(r.FormValue("data")), &data); err != nil || (data.Date != "2026-12-08" && data.Date != "2026-12-10") {
				t.Errorf("invalid date payload: %v %+v", err, data)
			}
			fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_free">17:00</div><div class="button_time_free"><span>16:30</span></div><div class="button_time_free">17:00</div><div class="button_time_booked">16:00</div>`)
		}
	}))
	defer server.Close()
	c := New(Settings{PageURL: server.URL + "/page", DatesURL: server.URL + "/dates", TimesURL: server.URL + "/times", Timeout: time.Second})
	slots, err := c.Slots(context.Background())
	if err != nil || len(slots) != 4 || times != 2 {
		t.Fatalf("slots=%v times=%d err=%v", slots, times, err)
	}
	if slots[0].Key() != "2026-12-08 16:30" || slots[3].Key() != "2026-12-10 17:00" {
		t.Fatalf("order=%v", slots)
	}
}

func TestClinicResponseFailures(t *testing.T) {
	cases := []struct {
		name               string
		pageStatus         int
		page, dates, times string
		timesStatus        int
	}{
		{name: "page HTTP", pageStatus: 503},
		{name: "missing csrf", page: "<html>login</html>"},
		{name: "dates format", page: `<meta name="csrf-token" content="token">`, dates: "maintenance"},
		{name: "times HTTP", page: `<meta name="csrf-token" content="token">`, timesStatus: 503},
		{name: "times format", page: `<meta name="csrf-token" content="token">`, times: "maintenance"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/page":
					if tc.pageStatus != 0 {
						w.WriteHeader(tc.pageStatus)
					}
					fmt.Fprint(w, tc.page)
				case "/dates":
					if tc.dates != "" {
						fmt.Fprint(w, tc.dates)
					} else {
						fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free" onclick="timesLoad('2026-12-08')"></div>`)
					}
				case "/times":
					if tc.timesStatus != 0 {
						w.WriteHeader(tc.timesStatus)
					}
					fmt.Fprint(w, tc.times)
				}
			}))
			defer server.Close()
			c := New(Settings{PageURL: server.URL + "/page", DatesURL: server.URL + "/dates", TimesURL: server.URL + "/times", Timeout: time.Second})
			if _, err := c.Slots(context.Background()); err == nil {
				t.Fatal("expected failure")
			}
		})
	}
}

func TestSessionRefreshLimitAndFailure(t *testing.T) {
	for _, tc := range []struct {
		name         string
		status       int
		refreshFails bool
	}{{"bad request", 400, false}, {"forbidden", 403, false}, {"refresh missing csrf", 400, true}, {"server error", 500, false}, {"redirect", 302, false}} {
		t.Run(tc.name, func(t *testing.T) {
			pages, posts := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/page" {
					pages++
					if !tc.refreshFails || pages == 1 {
						fmt.Fprint(w, `<meta name="csrf-token" content="token">`)
					}
					return
				}
				posts++
				w.Header().Set("Location", "/unexpected")
				w.WriteHeader(tc.status)
			}))
			defer server.Close()
			c := New(Settings{PageURL: server.URL + "/page", DatesURL: server.URL + "/dates", Timeout: time.Second})
			if _, err := c.Slots(context.Background()); err == nil {
				t.Fatal("expected failure")
			}
			expectedPages, expectedPosts := 1, 1
			if tc.status == 400 || tc.status == 403 {
				expectedPages = 2
				expectedPosts = 2
			}
			if tc.refreshFails {
				expectedPosts = 1
			}
			if pages != expectedPages || posts != expectedPosts {
				t.Fatalf("pages=%d posts=%d", pages, posts)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type brokenBody struct{ closed bool }

func (b *brokenBody) Read([]byte) (int, error) { return 0, errors.New("body read failed") }
func (b *brokenBody) Close() error             { b.closed = true; return nil }

func TestReadResponseBodyError(t *testing.T) {
	body := &brokenBody{}
	if _, err := readResponse(&http.Response{StatusCode: 200, Body: body}); err == nil || !body.closed {
		t.Fatalf("err=%v closed=%v", err, body.closed)
	}
}
func TestClinicRequestErrors(t *testing.T) {
	t.Run("page URL", func(t *testing.T) {
		if err := New(Settings{PageURL: ":bad"}).refresh(context.Background()); err == nil {
			t.Fatal("expected URL error")
		}
	})
	t.Run("schedule URL", func(t *testing.T) {
		c := New(Settings{PageURL: "https://clinic.test"})
		c.token = "token"
		if _, err := c.post(context.Background(), ":bad", ""); err == nil {
			t.Fatal("expected URL error")
		}
	})
	for _, page := range []bool{false, true} {
		t.Run(fmt.Sprintf("network/page=%v", page), func(t *testing.T) {
			c := New(Settings{PageURL: "https://clinic.test/page", DatesURL: "https://clinic.test/dates"})
			c.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("network offline") })
			if !page {
				c.token = "token"
			}
			if _, err := c.Slots(context.Background()); err == nil {
				t.Fatal("expected network error")
			}
		})
	}
	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := New(Settings{PageURL: "https://clinic.test"}).Slots(ctx); err == nil {
			t.Fatal("expected cancellation")
		}
	})
	t.Run("timeout", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
		defer server.Close()
		if _, err := New(Settings{PageURL: server.URL, Timeout: 20 * time.Millisecond}).Slots(context.Background()); err == nil {
			t.Fatal("expected timeout")
		}
	})
	t.Run("schedule body read", func(t *testing.T) {
		c := New(Settings{PageURL: "https://clinic.test/page", DatesURL: "https://clinic.test/dates"})
		c.token = "token"
		c.client.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(&brokenBody{}), Header: make(http.Header)}, nil
		})
		if _, err := c.Slots(context.Background()); err == nil {
			t.Fatal("expected read error")
		}
	})
}

func TestParserInvalidAndEmptyResponses(t *testing.T) {
	for _, body := range []string{`<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free" onclick="timesLoad('2026-02-30')"></div>`, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free" onclick="timesLoad('2026-13-01')"></div>`} {
		if _, err := parseDates(body); err == nil {
			t.Fatalf("invalid date accepted: %s", body)
		}
	}
	for _, body := range []string{"", `<html>error</html>`, `<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_free">25:00</div>`, `<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_free"></div>`} {
		if _, err := parseTimes(body, "2026-12-08"); err == nil {
			t.Fatalf("invalid time HTML accepted: %s", body)
		}
	}
	slots, err := parseTimes(`<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_booked">16:00</div>`, "2026-12-08")
	if err != nil || len(slots) != 0 {
		t.Fatalf("booked times: %v %v", slots, err)
	}
}
