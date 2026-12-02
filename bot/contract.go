package bot

import (
	"context"

	"visit_doctor_vita_med/clinic"
	"visit_doctor_vita_med/storage"
)

// Sender отправляет уведомление о свободном слоте.
type Sender interface {
	Send(context.Context, clinic.Slot) error
	SendClosed(context.Context) error
}

// Schedule предоставляет доступные слоты врача.
type Schedule interface {
	Slots(context.Context) ([]clinic.Slot, error)
}

// Repository читает и сохраняет состояние уведомлений.
type Repository interface {
	Load() (storage.Data, error)
	Save(storage.Data) error
}
