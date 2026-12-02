package bot

import (
	"bytes"
	"context"
	"errors"
	"log"
	"path/filepath"
	"strings"
	"testing"

	"visit_doctor_vita_med/clinic"
	"visit_doctor_vita_med/storage"
)

type fakeSchedule struct {
	slots []clinic.Slot
	err   error
}

func (f *fakeSchedule) Slots(ctx context.Context) ([]clinic.Slot, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return f.slots, f.err
}

type fakeSender struct {
	closed   int
	closeErr error
	sent     []clinic.Slot
	err      error
}

func (f *fakeSender) Send(ctx context.Context, s clinic.Slot) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f.err != nil {
		return f.err
	}
	f.sent = append(f.sent, s)
	return nil
}

type failingRepository struct {
	Repository
	loadErr  error
	failSave int
	saves    int
	err      error
}

func (f *failingRepository) Load() (storage.Data, error) {
	if f.loadErr != nil {
		return storage.Data{}, f.loadErr
	}
	return f.Repository.Load()
}
func (f *failingRepository) Save(data storage.Data) error {
	f.saves++
	if f.saves == f.failSave {
		return f.err
	}
	return f.Repository.Save(data)
}
func testStore(t *testing.T) *storage.Store {
	t.Helper()
	return storage.NewStore(filepath.Join(t.TempDir(), "state.json"), storage.Identity{DoctorID: 217, ChatID: "1"})
}

func TestServiceNotificationsLifecycle(t *testing.T) {
	ctx := context.Background()
	store := testStore(t)
	slot := clinic.Slot{Date: "2026-12-08", Time: "16:30"}
	schedule := &fakeSchedule{slots: []clinic.Slot{slot, slot}}
	sender := &fakeSender{}
	service, err := New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if err := service.Check(ctx); err != nil {
			t.Fatal(err)
		}
	}
	check()
	check()
	service, err = New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	check()
	if len(sender.sent) != 1 {
		t.Fatalf("duplicates: %+v", sender.sent)
	}
	schedule.err = errors.New("offline")
	if err = service.Check(ctx); !errors.Is(err, schedule.err) {
		t.Fatalf("schedule error: %v", err)
	}
	data, _ := store.Load()
	if !data.Notified[slot.Key()] {
		t.Fatal("error erased state")
	}
	schedule.err = nil
	schedule.slots = nil
	check()
	data, _ = store.Load()
	if len(data.Notified) != 0 {
		t.Fatal("disappeared slot retained")
	}
	schedule.slots = []clinic.Slot{slot}
	sender.err = errors.New("Telegram failed")
	if err = service.Check(ctx); !errors.Is(err, sender.err) {
		t.Fatalf("sender error: %v", err)
	}
	data, _ = store.Load()
	if len(data.Notified) != 0 {
		t.Fatal("failed delivery saved")
	}
	sender.err = nil
	check()
	if len(sender.sent) != 2 {
		t.Fatal("reappearance not delivered")
	}
	schedule.slots = append(schedule.slots, clinic.Slot{Date: slot.Date, Time: "17:00"})
	check()
	if len(sender.sent) != 3 {
		t.Fatal("new slot not delivered")
	}
}

func TestServiceRepositoryErrors(t *testing.T) {
	sentinel := errors.New("disk failed")
	for _, stage := range []string{"startup load", "startup save", "check load", "prune save", "notification save"} {
		t.Run(stage, func(t *testing.T) {
			repository := &failingRepository{Repository: testStore(t), err: sentinel}
			sender := &fakeSender{}
			schedule := &fakeSchedule{slots: []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}}}
			if stage == "startup load" {
				repository.loadErr = sentinel
			}
			if stage == "startup save" {
				repository.failSave = 1
			}
			service, err := New(sender, schedule, repository)
			if stage == "startup load" || stage == "startup save" {
				if !errors.Is(err, sentinel) {
					t.Fatalf("constructor: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch stage {
			case "check load":
				repository.loadErr = sentinel
			case "prune save":
				repository.failSave = 2
			case "notification save":
				repository.failSave = 3
			}
			if err = service.Check(context.Background()); !errors.Is(err, sentinel) {
				t.Fatalf("check: %v", err)
			}
			expected := 0
			if stage == "notification save" {
				expected = 1
			}
			if len(sender.sent) != expected {
				t.Fatalf("sent=%d expected=%d", len(sender.sent), expected)
			}
		})
	}
}

func TestServiceCancellation(t *testing.T) {
	sender := &fakeSender{}
	service, err := New(sender, &fakeSchedule{}, testStore(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err = service.Check(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	if len(sender.sent) != 0 {
		t.Fatal("sent after cancellation")
	}
}

type selectiveSender struct {
	sent     []clinic.Slot
	failTime string
}

func (s *selectiveSender) Send(ctx context.Context, slot clinic.Slot) error {
	if slot.Time == s.failTime {
		return errors.New("delivery failed")
	}
	s.sent = append(s.sent, slot)
	return nil
}

func TestServicePreservesPartialDeliveryAndRetriesRemaining(t *testing.T) {
	slots := []clinic.Slot{{Date: "2026-12-08", Time: "16:00"}, {Date: "2026-12-08", Time: "16:30"}, {Date: "2026-12-08", Time: "17:00"}}
	sender := &selectiveSender{failTime: "16:30"}
	store := testStore(t)
	service, err := New(sender, &fakeSchedule{slots: slots}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Check(context.Background()); err == nil {
		t.Fatal("expected second delivery failure")
	}
	data, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 1 || len(data.Notified) != 1 || !data.Notified[slots[0].Key()] {
		t.Fatalf("partial state: %+v sent=%v", data, sender.sent)
	}
	sender.failTime = ""
	service, err = New(sender, &fakeSchedule{slots: slots}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(sender.sent) != 3 {
		t.Fatalf("repeated successful delivery: %+v", sender.sent)
	}
	for i, slot := range slots {
		if sender.sent[i] != slot {
			t.Fatalf("delivery order: %+v", sender.sent)
		}
	}
}

func (f *fakeSender) SendClosed(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f.closeErr != nil {
		return f.closeErr
	}
	if f.err != nil {
		return f.err
	}
	f.closed++
	return nil
}
func (s *selectiveSender) SendClosed(context.Context) error { return nil }

func TestServiceClosedNotificationsAndRestart(t *testing.T) {
	store := testStore(t)
	sender := &fakeSender{}
	schedule := &fakeSchedule{}
	service, err := New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if err := service.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	check()
	check()
	if sender.closed != 0 {
		t.Fatal("startup empty schedule sent closure")
	}
	schedule.slots = []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}, {Date: "2026-12-08", Time: "17:00"}}
	check()
	schedule.slots = schedule.slots[:1]
	check()
	if sender.closed != 0 {
		t.Fatal("sent closure while one slot remains")
	}
	service, err = New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	schedule.slots = nil
	check()
	check()
	if sender.closed != 1 {
		t.Fatalf("closure count=%d", sender.closed)
	}
	service, err = New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	check()
	if sender.closed != 1 {
		t.Fatal("restart duplicated closure")
	}
	schedule.slots = []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}}
	check()
	if len(sender.sent) != 3 {
		t.Fatalf("reopening not delivered: %v", sender.sent)
	}
	schedule.slots = nil
	check()
	check()
	if sender.closed != 2 {
		t.Fatalf("second closure count=%d", sender.closed)
	}
}

func TestServiceRetriesClosureAfterFailure(t *testing.T) {
	store := testStore(t)
	sender := &fakeSender{}
	schedule := &fakeSchedule{slots: []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}}}
	service, err := New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	schedule.slots = nil
	sender.closeErr = errors.New("offline")
	if err = service.Check(context.Background()); !errors.Is(err, sender.closeErr) {
		t.Fatalf("closure error=%v", err)
	}
	data, err := store.Load()
	if err != nil || !data.Available || len(data.Notified) != 0 {
		t.Fatalf("pending closure: %+v %v", data, err)
	}
	service, err = New(sender, schedule, store)
	if err != nil {
		t.Fatal(err)
	}
	sender.closeErr = nil
	if err = service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sender.closed != 1 {
		t.Fatal("closure not retried")
	}
	data, err = store.Load()
	if err != nil || data.Available {
		t.Fatalf("closure not persisted: %+v %v", data, err)
	}
}

func TestServiceClosureStateSaveFailure(t *testing.T) {
	store := testStore(t)
	sender := &fakeSender{}
	schedule := &fakeSchedule{slots: []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}}}
	repository := &failingRepository{Repository: store, err: errors.New("disk failed")}
	service, err := New(sender, schedule, repository)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	schedule.slots = nil
	repository.failSave = repository.saves + 2
	if err = service.Check(context.Background()); !errors.Is(err, repository.err) {
		t.Fatalf("save closure error=%v", err)
	}
	data, _ := store.Load()
	if !data.Available || sender.closed != 1 {
		t.Fatal("wrong pending state")
	}
}

func TestServiceMigratesOldState(t *testing.T) {
	store := testStore(t)
	data, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	data.Notified["2026-12-08 16:30"] = true
	if err = store.Save(data); err != nil {
		t.Fatal(err)
	}
	sender := &fakeSender{}
	service, err := New(sender, &fakeSchedule{}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if sender.closed != 1 {
		t.Fatal("old state did not cause closure")
	}
}

func TestServiceLogsOnlyInitialStateAndChanges(t *testing.T) {
	var output bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&output)
	defer log.SetOutput(previous)
	sender := &fakeSender{}
	schedule := &fakeSchedule{}
	service, err := New(sender, schedule, testStore(t))
	if err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if err := service.Check(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	check()
	check()
	schedule.slots = []clinic.Slot{{Date: "2026-12-08", Time: "16:30"}}
	check()
	check()
	schedule.slots = []clinic.Slot{{Date: "2026-12-08", Time: "17:00"}}
	check()
	check()
	schedule.slots = nil
	check()
	check()
	if strings.Count(output.String(), "Свободных слотов:") != 4 {
		t.Fatalf("repeated logs: %s", output.String())
	}
	if !strings.Contains(output.String(), "16:30") || !strings.Contains(output.String(), "17:00") {
		t.Fatalf("slot changes not logged: %s", output.String())
	}
}
