package storage

// Data хранит отправленные уведомления одного монитора.
type Data struct {
	Available bool            `json:"available"`
	Scope     string          `json:"scope"`
	Notified  map[string]bool `json:"notified"`
}

// Identity связывает состояние с врачом и получателем уведомлений.
type Identity struct {
	PageURL                      string
	VendorID, BranchID, DoctorID int
	TelegramURL, ChatID          string
}

// Store читает и записывает JSON. Используется одним последовательным планировщиком.
type Store struct {
	path  string
	scope string
}
