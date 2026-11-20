package jobs

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/TajAlasfiyaa/markaz/internal/schedule"
	"github.com/TajAlasfiyaa/markaz/internal/wa"
)

// GroupSender reads and changes groups. *wa.Manager implements it.
type GroupSender interface {
	Group(ctx context.Context, deviceID int64, groupJID string) (wa.Group, error)
	SetGroupClosed(ctx context.Context, deviceID int64, groupJID string, closed bool) error
}

// ScheduleTickArgs looks for scheduled messages whose time has come.
type ScheduleTickArgs struct{}

func (ScheduleTickArgs) Kind() string { return "schedule_tick" }

// ScheduleTickWorker queues one send job per due message.
type ScheduleTickWorker struct {
	river.WorkerDefaults[ScheduleTickArgs]
	deps Deps
}

func (w *ScheduleTickWorker) Work(ctx context.Context, _ *river.Job[ScheduleTickArgs]) error {
	due, err := w.deps.Schedule.DueIDs(ctx, time.Now())
	if err != nil {
		return err
	}
	if len(due) == 0 {
		return nil
	}
	params := make([]river.InsertManyParams, len(due))
	for i, d := range due {
		params[i] = river.InsertManyParams{Args: SendScheduledArgs{MessageID: d.ID, SendAt: d.SendAt}}
	}
	_, err = river.ClientFromContext[pgx.Tx](ctx).InsertMany(ctx, params)
	return err
}

// SendScheduledArgs sends one message at one time. The time is part of the
// args, so a resend at a new time is a new job, while the next tick never
// queues the same send twice.
type SendScheduledArgs struct {
	MessageID int64     `json:"message_id"`
	SendAt    time.Time `json:"send_at"`
}

func (SendScheduledArgs) Kind() string { return "send_scheduled" }

func (SendScheduledArgs) InsertOpts() river.InsertOpts {
	// Retries with backoff while the number is offline; once the grace
	// window passes, the next attempt marks the message missed.
	return river.InsertOpts{MaxAttempts: 20, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// SendScheduledWorker opens the group if asked, sends, and closes it if asked.
type SendScheduledWorker struct {
	river.WorkerDefaults[SendScheduledArgs]
	deps Deps
}

func (w *SendScheduledWorker) Work(ctx context.Context, job *river.Job[SendScheduledArgs]) error {
	st := w.deps.Schedule
	d, err := st.Load(ctx, job.Args.MessageID, job.Args.SendAt)
	if errors.Is(err, schedule.ErrNotFound) {
		return nil // sent, edited or deleted since
	}
	if err != nil {
		return err
	}
	if time.Now().After(d.GraceUntil) {
		return st.Finish(ctx, d.ID, schedule.StatusMissed, "فات الموعد والرقم ما كان متصل")
	}
	if !d.Allowed {
		return st.Finish(ctx, d.ID, schedule.StatusFailed, "اشتراك الرسائل المجدولة ما شغال")
	}

	// Permissions change, so check the group right before sending.
	g, err := w.deps.Groups.Group(ctx, d.DeviceID, d.GroupJID)
	if err != nil {
		return fmt.Errorf("check group: %w", err) // retried, e.g. while the number is offline
	}
	switch {
	case d.GroupAction != schedule.ActionNone && !g.IsAdmin:
		return st.Finish(ctx, d.ID, schedule.StatusFailed, "الرقم ما أدمن في القروب، فما بقدر يفتحه أو يقفله")
	case d.GroupAction == schedule.ActionNone && !g.CanPost():
		return st.Finish(ctx, d.ID, schedule.StatusFailed, "القروب مقفول للمشرفين بس، والرقم ما أدمن")
	}

	if d.GroupAction == schedule.ActionOpen {
		if err := w.deps.Groups.SetGroupClosed(ctx, d.DeviceID, d.GroupJID, false); err != nil {
			return fmt.Errorf("open group: %w", err)
		}
	}
	if _, err := w.deps.Sender.SendText(ctx, d.DeviceID, d.GroupJID, d.Body); err != nil {
		return fmt.Errorf("send: %w", err)
	}
	if d.GroupAction == schedule.ActionClose {
		if err := w.deps.Groups.SetGroupClosed(ctx, d.DeviceID, d.GroupJID, true); err != nil {
			// The message went out; record it, and say the group stayed open.
			return st.Finish(ctx, d.ID, schedule.StatusSent, "اترسلت، لكن القروب ما اتقفل: "+err.Error())
		}
	}
	return st.Finish(ctx, d.ID, schedule.StatusSent, "")
}
