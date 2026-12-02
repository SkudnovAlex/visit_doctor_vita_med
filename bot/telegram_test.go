package bot

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"visit_doctor_vita_med/clinic"
)

func TestTelegramSend(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/botsecret/sendMessage" {
			t.Errorf("request: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			t.Error("content type")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.FormValue("chat_id") != "-100123" || r.FormValue("disable_web_page_preview") != "true" {
			t.Error("wrong destination or preview")
		}
		expected := "Появилась запись: Doctor\nДата: 2026-12-08\nВремя: 16:30\nhttps://clinic.test/page"
		if r.FormValue("text") != expected {
			t.Errorf("message=%q", r.FormValue("text"))
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()
	sender := NewTelegram(TelegramSettings{APIURL: server.URL + "/", Token: "secret", ChatID: "-100123", DoctorName: "Doctor", PageURL: "https://clinic.test/page", Timeout: time.Second})
	if err := sender.Send(context.Background(), clinic.Slot{Date: "2026-12-08", Time: "16:30"}); err != nil {
		t.Fatal(err)
	}
}

func TestTelegramResponseErrors(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{{"http error", 503, "secret"}, {"rate limit", 429, "secret"}, {"redirect", 302, "secret"}, {"rejected", 200, `{"ok":false}`}, {"invalid json", 200, "secret"}, {"missing ok", 200, `{}`}} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/unexpected")
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			sender := NewTelegram(TelegramSettings{APIURL: server.URL, Token: "secret", Timeout: time.Second})
			err := sender.Send(context.Background(), clinic.Slot{})
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("unsafe or missing error: %v", err)
			}
		})
	}
}

func TestTelegramRequestErrors(t *testing.T) {
	t.Run("invalid URL", func(t *testing.T) {
		sender := NewTelegram(TelegramSettings{APIURL: "://bad", Token: "secret", Timeout: time.Second})
		if err := sender.Send(context.Background(), clinic.Slot{}); err == nil {
			t.Fatal("invalid URL accepted")
		}
	})
	t.Run("cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		sender := NewTelegram(TelegramSettings{APIURL: "https://unused.test", Token: "secret", Timeout: time.Second})
		err := sender.Send(ctx, clinic.Slot{})
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("cancel error: %v", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		release := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
		defer server.Close()
		defer close(release)
		sender := NewTelegram(TelegramSettings{APIURL: server.URL, Token: "secret", Timeout: 20 * time.Millisecond})
		if err := sender.Send(context.Background(), clinic.Slot{}); err == nil {
			t.Fatal("timeout ignored")
		}
	})
}

func TestTelegramSendClosed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		expected := "Запись закрылась: Doctor\nСвободных мест больше нет.\nhttps://clinic.test/page"
		if r.FormValue("text") != expected || r.FormValue("chat_id") != "1" {
			t.Errorf("wrong closure: %s", r.FormValue("text"))
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	defer server.Close()
	sender := NewTelegram(TelegramSettings{APIURL: server.URL, Token: "secret", ChatID: "1", DoctorName: "Doctor", PageURL: "https://clinic.test/page", Timeout: time.Second})
	if err := sender.SendClosed(context.Background()); err != nil {
		t.Fatal(err)
	}
}
