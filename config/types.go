package config

import "time"

// Config хранит настройки приложения из env.
type Config struct {
	Token       string         `env:"TELEGRAM_BOT_TOKEN" env-required:"true" env-description:"Токен Telegram-бота"`
	ChatID      string         `env:"TELEGRAM_CHAT_ID" env-required:"true" env-description:"Числовой ID получателя уведомлений"`
	TelegramURL string         `env:"TELEGRAM_API_URL" env-default:"https://api.telegram.org" env-description:"Базовый HTTPS-адрес Telegram Bot API"`
	PageURL     string         `env:"CLINIC_PAGE_URL" env-default:"https://vitamed-rm.ru/visit/doctors?id=17" env-description:"Страница врачей для получения cookies и CSRF"`
	DatesURL    string         `env:"CLINIC_DATES_URL" env-default:"https://vitamed-rm.ru/visit/dates" env-description:"HTTPS-адрес получения дат приема"`
	TimesURL    string         `env:"CLINIC_TIMES_URL" env-default:"https://vitamed-rm.ru/visit/times" env-description:"HTTPS-адрес получения времени приема"`
	VendorID    int            `env:"VENDOR_ID" env-default:"19" env-description:"ID поставщика в системе клиники"`
	BranchID    int            `env:"BRANCH_ID" env-default:"3" env-description:"ID филиала клиники"`
	DoctorID    int            `env:"DOCTOR_ID" env-default:"217" env-description:"ID врача в системе клиники"`
	DoctorName  string         `env:"DOCTOR_NAME" env-default:"Куркина Вера Александровна" env-description:"Имя врача в уведомлениях"`
	StatePath   string         `env:"STATE_PATH" env-default:"state.json" env-description:"Путь к JSON-файлу состояния уведомлений"`
	Interval    time.Duration  `env:"POLL_INTERVAL" env-default:"60s" env-description:"Интервал проверок, например 60s"`
	Timeout     time.Duration  `env:"HTTP_TIMEOUT" env-default:"20s" env-description:"Таймаут HTTP-запроса, например 20s"`
	WorkStart   time.Time      `env:"WORK_START" env-default:"08:00" env-layout:"15:04" env-description:"Начало ежедневного опроса, ЧЧ:ММ"`
	WorkEnd     time.Time      `env:"WORK_END" env-default:"20:00" env-layout:"15:04" env-description:"Конец ежедневного опроса, ЧЧ:ММ, не включается"`
	Location    *time.Location `env:"TIMEZONE" env-default:"Europe/Moscow" env-description:"Таймзона рабочих часов"`
}
