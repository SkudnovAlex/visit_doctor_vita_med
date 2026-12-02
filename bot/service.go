package bot

import (
	"context"
	"fmt"
	"log"
	"maps"
	"sort"
	"strings"
)

// Service проверяет расписание и уведомляет об открытии и закрытии записи.
// Методы вызываются последовательно одним планировщиком.
type Service struct {
	sender     Sender
	schedule   Schedule
	repository Repository
	lastSlots  map[string]bool
}

func New(sender Sender, schedule Schedule, repository Repository) (*Service, error) {
	data, err := repository.Load()
	if err != nil {
		return nil, fmt.Errorf("load state: %w", err)
	}
	// Старый формат хранит только отправленные слоты.
	if len(data.Notified) > 0 {
		data.Available = true
	}
	if err = repository.Save(data); err != nil {
		return nil, fmt.Errorf("state path is not writable: %w", err)
	}
	return &Service{sender: sender, schedule: schedule, repository: repository}, nil
}

// Check уведомляет о новых слотах и об исчезновении всех свободных мест.
func (s *Service) Check(ctx context.Context) error {
	slots, err := s.schedule.Slots(ctx)
	if err != nil {
		return err
	}
	data, err := s.repository.Load()
	if err != nil {
		return fmt.Errorf("load state: %w", err)
	}
	current := make(map[string]bool, len(slots))
	for _, slot := range slots {
		current[slot.Key()] = true
	}
	s.logChanges(current)
	for key := range data.Notified {
		if !current[key] {
			delete(data.Notified, key)
		}
	}
	if len(current) > 0 {
		data.Available = true
	}
	if err = s.repository.Save(data); err != nil {
		return fmt.Errorf("save state: %w", err)
	}
	if len(current) == 0 && data.Available {
		if err = s.sender.SendClosed(ctx); err != nil {
			return err
		}
		data.Available = false
		if err = s.repository.Save(data); err != nil {
			return fmt.Errorf("save closure state: %w", err)
		}
	}
	for _, slot := range slots {
		if data.Notified[slot.Key()] {
			continue
		}
		if err = s.sender.Send(ctx, slot); err != nil {
			return err
		}
		data.Notified[slot.Key()] = true
		if err = s.repository.Save(data); err != nil {
			return fmt.Errorf("save notification state: %w", err)
		}
	}
	return nil
}

func (s *Service) logChanges(current map[string]bool) {
	if s.lastSlots != nil && maps.Equal(s.lastSlots, current) {
		return
	}
	keys := make([]string, 0, len(current))
	for key := range current {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		log.Println("Свободных слотов: 0")
	} else {
		log.Printf("Свободных слотов: %d (%s)", len(keys), strings.Join(keys, ", "))
	}
	s.lastSlots = current
}
