package clinic

import "time"

// Settings задает подключение к расписанию одного врача.
type Settings struct {
	PageURL, DatesURL, TimesURL  string
	VendorID, BranchID, DoctorID int
	Timeout                      time.Duration
}

// Slot описывает доступные дату и время приема.
type Slot struct {
	Date string `json:"date"`
	Time string `json:"time"`
}

// Key возвращает идентификатор слота для хранения уведомлений.
func (s Slot) Key() string { return s.Date + " " + s.Time }
