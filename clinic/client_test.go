package clinic

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseSchedule(t *testing.T) {
	dates, err := parseDates(`<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_booked">03.12.2026</div><div class="button_date_free extra" onclick="timesLoad('/visit/times', '3_19_217', 19, 3, 217, '2026-12-08');">08.12.2026</div>`)
	if err != nil || len(dates) != 1 || dates[0] != "2026-12-08" {
		t.Fatalf("dates=%v err=%v", dates, err)
	}
	slots, err := parseTimes(`<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_booked">16:00</div><div class="button_time_free">16:30</div>`, dates[0])
	if err != nil || len(slots) != 1 || slots[0].Key() != "2026-12-08 16:30" {
		t.Fatalf("slots=%v err=%v", slots, err)
	}
	for _, body := range []string{``, `<html>Maintenance</html>`, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free">broken</div>`} {
		if _, err := parseDates(body); err == nil {
			t.Fatalf("accepted invalid HTML: %s", body)
		}
	}
	dates, err = parseDates(`<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_booked">08.12.2026</div>`)
	if err != nil || len(dates) != 0 {
		t.Fatalf("booked dates: %v %v", dates, err)
	}
}

func TestSessionRefresh(t *testing.T) {
	pages, posts := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			pages++
			token := fmt.Sprint(pages)
			http.SetCookie(w, &http.Cookie{Name: "session", Value: token, Path: "/"})
			fmt.Fprintf(w, `<meta content="%s" name="csrf-token">`, token)
		case "/dates":
			posts++
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			cookie, err := r.Cookie("session")
			if err != nil || cookie.Value != r.FormValue("_csrf") || r.Header.Get("X-CSRF-Token") != r.FormValue("_csrf") {
				t.Error("CSRF and cookie mismatch")
			}
			if posts == 1 {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if r.FormValue("data") != "{\"branchId\":3,\"compId\":\"3_19_217\",\"doctorId\":217,\"vendorId\":19}" {
				t.Errorf("wrong payload: %s", r.FormValue("data"))
			}
			fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div>`)
		}
	}))
	defer server.Close()
	c := Settings{PageURL: server.URL + "/page", DatesURL: server.URL + "/dates", VendorID: 19, BranchID: 3, DoctorID: 217, Timeout: time.Second}
	slots, err := New(c).Slots(context.Background())
	if err != nil || len(slots) != 0 || pages != 2 || posts != 2 {
		t.Fatalf("slots=%v err=%v pages=%d posts=%d", slots, err, pages, posts)
	}
}
