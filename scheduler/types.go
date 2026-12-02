package scheduler

import "time"

// Settings задает интервал и ежедневное окно опроса в выбранной таймзоне.
type Settings struct {
	Interval  time.Duration
	WorkStart time.Time
	WorkEnd   time.Time
	Location  *time.Location
}
