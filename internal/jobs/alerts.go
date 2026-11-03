package jobs

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/TajAlasfiyaa/markaz/internal/bot"
)

// AlertArgs is one staff alert to one phone.
type AlertArgs struct {
	TenantID  int64  `json:"tenant_id"`
	DeviceID  int64  `json:"device_id"`
	AlertKind string `json:"kind"`
	Phone     string `json:"phone"`
	Text      string `json:"text"`
}

func (AlertArgs) Kind() string { return "staff_alert" }

// An alert is only worth something while it is fresh: a few retries over
// about an hour, then it is dropped.
func (AlertArgs) InsertOpts() river.InsertOpts { return river.InsertOpts{MaxAttempts: 6} }

// Alerter queues bot alerts as jobs, one per phone, so a retry never
// repeats a message another phone already got.
type Alerter struct {
	Client *river.Client[pgx.Tx]
}

func (a Alerter) Alert(ctx context.Context, alert bot.Alert) error {
	params := make([]river.InsertManyParams, len(alert.Phones))
	for i, phone := range alert.Phones {
		params[i] = river.InsertManyParams{Args: AlertArgs{
			TenantID: alert.TenantID, DeviceID: alert.DeviceID, AlertKind: alert.Kind, Phone: phone, Text: alert.Text,
		}}
	}
	_, err := a.Client.InsertMany(ctx, params)
	return err
}

// AlertWorker sends a staff alert from the center's number and records it.
type AlertWorker struct {
	river.WorkerDefaults[AlertArgs]
	deps Deps
}

func (w *AlertWorker) Work(ctx context.Context, job *river.Job[AlertArgs]) error {
	a := job.Args
	if _, err := w.deps.Sender.SendText(ctx, a.DeviceID, a.Phone+"@s.whatsapp.net", a.Text); err != nil {
		return fmt.Errorf("send alert: %w", err)
	}
	_, err := w.deps.Pool.Exec(ctx,
		`INSERT INTO notifications (tenant_id, channel, kind, target, sent_at) VALUES ($1, 'whatsapp', $2, $3, now())`,
		a.TenantID, a.AlertKind, a.Phone)
	return err
}
