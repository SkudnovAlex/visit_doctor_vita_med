package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

func setupApplication(t *testing.T) {
	t.Helper()
	values, err := godotenv.Read(".env.example")
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range values {
		t.Setenv(key, value)
	}
	t.Setenv("TELEGRAM_BOT_TOKEN", "test-secret")
	t.Setenv("TELEGRAM_CHAT_ID", "1")
	t.Setenv("STATE_PATH", filepath.Join(t.TempDir(), "state.json"))
	t.Setenv("WORK_START", "00:00")
	t.Setenv("WORK_END", "00:00")
}

func TestRunBuildsApplicationAndStops(t *testing.T) {
	setupApplication(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := run(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(os.Getenv("STATE_PATH")); err != nil {
		t.Fatal("startup did not initialize store")
	}
}
func TestRunConfigurationFailure(t *testing.T) {
	setupApplication(t)
	t.Setenv("DOCTOR_ID", "bad")
	if err := run(context.Background()); err == nil || !strings.Contains(err.Error(), "DOCTOR_ID") {
		t.Fatalf("configuration error: %v", err)
	}
}
func TestRunStorageFailure(t *testing.T) {
	setupApplication(t)
	if err := os.WriteFile(os.Getenv("STATE_PATH"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background()); err == nil || !strings.Contains(err.Error(), "load state") {
		t.Fatalf("storage error: %v", err)
	}
}
func TestMainConfigurationExit(t *testing.T) {
	if os.Getenv("VITAMED_MAIN_TEST_PROCESS") == "1" {
		main()
		return
	}
	setupApplication(t)
	t.Setenv("DOCTOR_ID", "bad")
	command := exec.Command(os.Args[0], "-test.run=^TestMainConfigurationExit$")
	command.Env = append(os.Environ(), "VITAMED_MAIN_TEST_PROCESS=1")
	output, err := command.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "DOCTOR_ID") {
		t.Fatalf("expected nonzero config exit: %v %s", err, output)
	}
	if strings.Contains(string(output), "test-secret") {
		t.Fatal("token leaked")
	}
}

func TestRunEndToEnd(t *testing.T) {
	setupApplication(t)
	sent := make(chan string, 10)
	checked := make(chan struct{}, 10)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			fmt.Fprint(w, `<meta name="csrf-token" content="live-token">`)
		case "/dates":
			checked <- struct{}{}
			fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ДАТУ</div><div class="button_date_free" onclick="timesLoad('2026-12-08')"></div>`)
		case "/times":
			fmt.Fprint(w, `<div class="order_info">ВЫБЕРИТЕ ВРЕМЯ</div><div class="button_time_free">16:30</div>`)
		case "/bottest-secret/sendMessage":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			sent <- r.FormValue("text")
			fmt.Fprint(w, `{"ok":true}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs}
	previous := http.DefaultTransport
	http.DefaultTransport = transport
	defer func() { http.DefaultTransport = previous; transport.CloseIdleConnections() }()
	t.Setenv("CLINIC_PAGE_URL", server.URL+"/page")
	t.Setenv("CLINIC_DATES_URL", server.URL+"/dates")
	t.Setenv("CLINIC_TIMES_URL", server.URL+"/times")
	t.Setenv("TELEGRAM_API_URL", server.URL)
	t.Setenv("POLL_INTERVAL", "5ms")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	done := make(chan struct{})
	var runErr error
	go func() { runErr = run(ctx); close(done) }()
	defer func() {
		cancel()
		select {
		case <-done:
			if runErr != nil {
				t.Error(runErr)
			}
		case <-time.After(time.Second):
			t.Error("application failed to stop")
		}
	}()
	select {
	case message := <-sent:
		if !strings.Contains(message, "2026-12-08") || !strings.Contains(message, "16:30") {
			t.Errorf("wrong notification: %s", message)
		}
	case <-ctx.Done():
		t.Fatal("notification did not arrive")
	}
	for i := 0; i < 3; i++ {
		select {
		case <-checked:
		case <-ctx.Done():
			t.Fatal("subsequent checks did not run")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("application failed to stop")
	}
	content, err := os.ReadFile(os.Getenv("STATE_PATH"))
	if err != nil {
		t.Fatal(err)
	}
	var state struct {
		Notified map[string]bool `json:"notified"`
	}
	if err = json.Unmarshal(content, &state); err != nil || !state.Notified["2026-12-08 16:30"] {
		t.Fatalf("notification state not saved: %s %v", content, err)
	}
	select {
	case duplicate := <-sent:
		t.Errorf("duplicate notification: %s", duplicate)
	default:
	}
}
