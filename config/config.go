package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	_ "time/tzdata"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/joho/godotenv"
)

// Load читает конфигурацию из .env и переменных окружения по тегам Config.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return Config{}, fmt.Errorf("read .env: %w", err)
	}
	var settings Config
	if err := cleanenv.ReadEnv(&settings); err != nil {
		return Config{}, err
	}
	settings.DoctorName = strings.TrimSpace(settings.DoctorName)
	if err := settings.validate(); err != nil {
		return Config{}, err
	}
	return settings, nil
}

func (c Config) validate() error {
	if strings.TrimSpace(c.Token) == "" {
		return fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}
	if id, err := strconv.ParseInt(c.ChatID, 10, 64); err != nil || id == 0 {
		return fmt.Errorf("TELEGRAM_CHAT_ID must be a nonzero integer")
	}
	if c.DoctorName == "" {
		return fmt.Errorf("DOCTOR_NAME is required")
	}
	if strings.TrimSpace(c.StatePath) == "" {
		return fmt.Errorf("STATE_PATH is required")
	}
	if c.VendorID <= 0 {
		return fmt.Errorf("VENDOR_ID must be a positive integer")
	}
	if c.BranchID <= 0 {
		return fmt.Errorf("BRANCH_ID must be a positive integer")
	}
	if c.DoctorID <= 0 {
		return fmt.Errorf("DOCTOR_ID must be a positive integer")
	}
	if c.Interval <= 0 {
		return fmt.Errorf("POLL_INTERVAL must be a positive duration")
	}
	if c.Timeout <= 0 {
		return fmt.Errorf("HTTP_TIMEOUT must be a positive duration")
	}

	endpoints := []struct{ name, value string }{
		{"TELEGRAM_API_URL", c.TelegramURL},
		{"CLINIC_PAGE_URL", c.PageURL},
		{"CLINIC_DATES_URL", c.DatesURL},
		{"CLINIC_TIMES_URL", c.TimesURL},
	}
	for _, endpoint := range endpoints {
		u, err := url.Parse(endpoint.value)
		if err != nil || u.Host == "" || u.Scheme != "https" || u.User != nil || u.Fragment != "" {
			return fmt.Errorf("%s must be an absolute HTTPS URL without credentials or fragment", endpoint.name)
		}
	}
	page, _ := url.Parse(c.PageURL)
	dates, _ := url.Parse(c.DatesURL)
	times, _ := url.Parse(c.TimesURL)
	if dates.Host != page.Host || times.Host != page.Host {
		return fmt.Errorf("clinic URLs must have the same host")
	}
	return nil
}
