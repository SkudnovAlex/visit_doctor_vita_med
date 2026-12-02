package scheduler

import (
	"context"
	"log"
	"time"
)

// Run последовательно выполняет проверки только в рабочие часы.
// Вне окна опроса ожидает его начала; отмена контекста прерывает ожидание.
func Run(ctx context.Context, settings Settings, job func(context.Context) error) {
	lastError := ""
	for ctx.Err() == nil {
		started := time.Now()
		if delay := settings.untilOpen(started); delay > 0 {
			if !wait(ctx, delay) {
				return
			}
			continue
		}
		err := job(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			if err.Error() != lastError {
				log.Printf("Ошибка проверки: %v", err)
			}
			lastError = err.Error()
		} else {
			if lastError != "" {
				log.Println("Проверка расписания восстановлена")
			}
			lastError = ""
		}
		delay := settings.Interval - time.Since(started)
		if delay < 0 {
			delay = settings.Interval
		}
		if !wait(ctx, delay) {
			return
		}
	}
}

func wait(ctx context.Context, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
