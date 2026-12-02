package scheduler

import "time"

// untilOpen возвращает ожидание до начала опроса. Ноль означает рабочее время.
func (s Settings) untilOpen(now time.Time) time.Duration {
	startMinutes := s.WorkStart.Hour()*60 + s.WorkStart.Minute()
	endMinutes := s.WorkEnd.Hour()*60 + s.WorkEnd.Minute()
	if startMinutes == endMinutes {
		return 0
	}
	local := now.In(s.Location)
	minutes := local.Hour()*60 + local.Minute()
	if startMinutes < endMinutes {
		if minutes >= startMinutes && minutes < endMinutes {
			return 0
		}
	} else if minutes >= startMinutes || minutes < endMinutes {
		return 0
	}
	opening := time.Date(local.Year(), local.Month(), local.Day(), s.WorkStart.Hour(), s.WorkStart.Minute(), 0, 0, s.Location)
	if !opening.After(local) {
		opening = opening.AddDate(0, 0, 1)
	}
	return opening.Sub(local)
}
