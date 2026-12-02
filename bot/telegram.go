package bot

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"visit_doctor_vita_med/clinic"
)

// TelegramSettings содержит параметры отправки уведомлений.
type TelegramSettings struct {
	APIURL, Token, ChatID string
	DoctorName, PageURL   string
	Timeout               time.Duration
}

// Telegram отправляет сообщения через Bot API.
type Telegram struct {
	settings TelegramSettings
	client   *http.Client
}

func NewTelegram(settings TelegramSettings) *Telegram {
	return &Telegram{settings: settings, client: &http.Client{
		Timeout:       settings.Timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}}
}
func (t *Telegram) Send(ctx context.Context, s clinic.Slot) error {
	message := fmt.Sprintf("Появилась запись: %s\nДата: %s\nВремя: %s\n%s", t.settings.DoctorName, s.Date, s.Time, t.settings.PageURL)
	return t.send(ctx, message)
}

// SendClosed сообщает, что свободных мест больше нет.
func (t *Telegram) SendClosed(ctx context.Context) error {
	message := fmt.Sprintf("Запись закрылась: %s\nСвободных мест больше нет.\n%s", t.settings.DoctorName, t.settings.PageURL)
	return t.send(ctx, message)
}

func (t *Telegram) send(ctx context.Context, message string) error {
	form := url.Values{"chat_id": {t.settings.ChatID}, "text": {message}, "disable_web_page_preview": {"true"}}
	endpoint := strings.TrimRight(t.settings.APIURL, "/") + "/bot" + t.settings.Token + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("create Telegram request failed")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("Telegram request failed")
	}
	defer resp.Body.Close()
	var result struct {
		OK bool `json:"ok"`
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Telegram HTTP %d", resp.StatusCode)
	}
	if err = json.NewDecoder(resp.Body).Decode(&result); err != nil || !result.OK {
		return fmt.Errorf("Telegram did not confirm delivery")
	}
	return nil
}
