package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"visit_doctor_vita_med/bot"
	"visit_doctor_vita_med/clinic"
	"visit_doctor_vita_med/config"
	"visit_doctor_vita_med/scheduler"
	"visit_doctor_vita_med/storage"
)

func run(ctx context.Context) error {
	settings, err := config.Load()
	if err != nil {
		return fmt.Errorf("ошибка конфигурации: %w", err)
	}

	site := clinic.New(clinic.Settings{
		PageURL:  settings.PageURL,
		DatesURL: settings.DatesURL,
		TimesURL: settings.TimesURL,
		VendorID: settings.VendorID,
		BranchID: settings.BranchID,
		DoctorID: settings.DoctorID,
		Timeout:  settings.Timeout,
	})
	sender := bot.NewTelegram(bot.TelegramSettings{
		APIURL:     settings.TelegramURL,
		Token:      settings.Token,
		ChatID:     settings.ChatID,
		DoctorName: settings.DoctorName,
		PageURL:    settings.PageURL,
		Timeout:    settings.Timeout,
	})
	store := storage.NewStore(settings.StatePath, storage.Identity{
		PageURL:     settings.PageURL,
		VendorID:    settings.VendorID,
		BranchID:    settings.BranchID,
		DoctorID:    settings.DoctorID,
		TelegramURL: settings.TelegramURL,
		ChatID:      settings.ChatID,
	})
	service, err := bot.New(sender, site, store)
	if err != nil {
		return fmt.Errorf("ошибка создания сервиса: %w", err)
	}

	log.Printf("Мониторинг запущен: %s, интервал %s, часы %s-%s (%s)", settings.DoctorName, settings.Interval, settings.WorkStart.Format("15:04"), settings.WorkEnd.Format("15:04"), settings.Location)
	scheduler.Run(ctx, scheduler.Settings{
		Interval:  settings.Interval,
		WorkStart: settings.WorkStart,
		WorkEnd:   settings.WorkEnd,
		Location:  settings.Location,
	}, service.Check)
	log.Println("Мониторинг остановлен")
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
