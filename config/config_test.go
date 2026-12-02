package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func prepareEnv(t *testing.T) map[string]string {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Error(err)
		}
	})
	values := map[string]string{
		"TELEGRAM_BOT_TOKEN": "secret", "TELEGRAM_CHAT_ID": "-100123",
		"TELEGRAM_API_URL": "https://api.telegram.org", "CLINIC_PAGE_URL": "https://clinic.test/doctors?id=17",
		"CLINIC_DATES_URL": "https://clinic.test/dates", "CLINIC_TIMES_URL": "https://clinic.test/times",
		"DOCTOR_NAME": "Doctor", "STATE_PATH": "state.json", "VENDOR_ID": "19", "BRANCH_ID": "3", "DOCTOR_ID": "217",
		"POLL_INTERVAL": "60s", "HTTP_TIMEOUT": "20s",
		"WORK_START": "08:00", "WORK_END": "20:00", "TIMEZONE": "Europe/Moscow",
	}
	for key, value := range values {
		t.Setenv(key, value)
	}
	return values
}

func TestLoad(t *testing.T) {
	prepareEnv(t)
	t.Setenv("DOCTOR_NAME", "  Doctor Name  ")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Token != "secret" || c.ChatID != "-100123" || c.TelegramURL != "https://api.telegram.org" || c.PageURL != "https://clinic.test/doctors?id=17" || c.DatesURL != "https://clinic.test/dates" || c.TimesURL != "https://clinic.test/times" || c.VendorID != 19 || c.BranchID != 3 || c.DoctorID != 217 || c.DoctorName != "Doctor Name" || c.StatePath != "state.json" || c.Interval != time.Minute || c.Timeout != 20*time.Second {
		t.Fatalf("unexpected config: %+v", c)
	}
}

func TestLoadRequiredValues(t *testing.T) {
	values := prepareEnv(t)
	for key := range values {
		if key == "TIMEZONE" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "")
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("expected %s error: %v", key, err)
			}
		})
	}
}

func TestLoadInvalidValues(t *testing.T) {
	prepareEnv(t)
	cases := map[string][]string{
		"TELEGRAM_CHAT_ID": {"0", "abc", "9223372036854775808"},
		"VENDOR_ID":        {"0", "-1", "abc"}, "BRANCH_ID": {"0", "-1", "abc"}, "DOCTOR_ID": {"0", "-1", "abc"},
		"POLL_INTERVAL": {"0s", "-1s", "abc"}, "HTTP_TIMEOUT": {"0s", "-1s", "abc"},
		"TELEGRAM_API_URL": {"http://api.test", "relative", "https://user:pass@api.test", "https://api.test/#fragment", "https://%zz"},
		"CLINIC_PAGE_URL":  {"http://clinic.test", "relative", "https://user@clinic.test", "https://clinic.test/#fragment"},
		"CLINIC_DATES_URL": {"http://clinic.test/dates", "https://other.test/dates"},
		"CLINIC_TIMES_URL": {"http://clinic.test/times", "https://other.test/times"},
	}
	for key, values := range cases {
		for _, value := range values {
			t.Run(key+"/"+value, func(t *testing.T) {
				t.Setenv(key, value)
				if _, err := Load(); err == nil {
					t.Fatalf("accepted %s=%q", key, value)
				}
			})
		}
	}
}

func TestDotEnvAndEnvironmentPriority(t *testing.T) {
	prepareEnv(t)
	if err := os.WriteFile(".env", []byte("TELEGRAM_BOT_TOKEN=file-token\nDOCTOR_NAME=\"File Doctor\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Unsetenv("DOCTOR_NAME"); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Token != "secret" || c.DoctorName != "File Doctor" {
		t.Fatal("wrong env priority")
	}
}

func TestDotEnvReadErrors(t *testing.T) {
	for _, directory := range []bool{false, true} {
		t.Run(map[bool]string{false: "invalid syntax", true: "directory"}[directory], func(t *testing.T) {
			prepareEnv(t)
			if directory {
				if err := os.Mkdir(".env", 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(filepath.Join(".", ".env"), []byte("INVALID!KEY=value\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "read .env") {
				t.Fatalf("expected .env error: %v", err)
			}
		})
	}
}

func TestLoadMissingRequiredVariables(t *testing.T) {
	prepareEnv(t)
	for _, key := range []string{"TELEGRAM_BOT_TOKEN", "TELEGRAM_CHAT_ID"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "")
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(); err == nil {
				t.Fatalf("accepted missing %s", key)
			}
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	values := prepareEnv(t)
	for key := range values {
		if key != "TELEGRAM_BOT_TOKEN" && key != "TELEGRAM_CHAT_ID" {
			if err := os.Unsetenv(key); err != nil {
				t.Fatal(err)
			}
		}
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.TelegramURL != "https://api.telegram.org" || c.PageURL != "https://vitamed-rm.ru/visit/doctors?id=17" || c.DatesURL != "https://vitamed-rm.ru/visit/dates" || c.TimesURL != "https://vitamed-rm.ru/visit/times" || c.VendorID != 19 || c.BranchID != 3 || c.DoctorID != 217 || c.DoctorName != "Куркина Вера Александровна" || c.StatePath != "state.json" || c.Interval != time.Minute || c.Timeout != 20*time.Second || c.WorkStart.Format("15:04") != "08:00" || c.WorkEnd.Format("15:04") != "20:00" || c.Location.String() != "Europe/Moscow" {
		t.Fatalf("unexpected defaults: %+v", c)
	}
}

func TestLoadWorkHoursAndTimezone(t *testing.T) {
	prepareEnv(t)
	t.Setenv("WORK_START", "22:30")
	t.Setenv("WORK_END", "06:15")
	t.Setenv("TIMEZONE", "Asia/Vladivostok")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.WorkStart.Format("15:04") != "22:30" || c.WorkEnd.Format("15:04") != "06:15" || c.Location.String() != "Asia/Vladivostok" {
		t.Fatalf("hours: %+v", c)
	}
	for _, key := range []string{"WORK_START", "WORK_END", "TIMEZONE"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "invalid")
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("expected %s error: %v", key, err)
			}
		})
	}
}
func TestLoadWhitespaceRequiredStrings(t *testing.T) {
	prepareEnv(t)
	for _, key := range []string{"TELEGRAM_BOT_TOKEN", "DOCTOR_NAME", "STATE_PATH"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "   ")
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), key) {
				t.Fatalf("accepted blank %s: %v", key, err)
			}
		})
	}
}

func TestLoadEmptyTimezoneUsesUTC(t *testing.T) {
	prepareEnv(t)
	t.Setenv("TIMEZONE", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Location != time.UTC {
		t.Fatalf("empty timezone=%s", c.Location)
	}
}
