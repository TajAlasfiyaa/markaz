package wa

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
)

// Inbound is an incoming message, already filtered and de-duplicated.
type Inbound struct {
	TenantID  int64
	DeviceID  int64
	MessageID string
	Chat      string // JID of the chat to answer in
	Sender    string // JID of the person who wrote
	PushName  string
	IsGroup   bool
	Text      string
	// Media is "image", "document", "audio", "video" or "" for plain text.
	Media     string
	Timestamp time.Time
}

// Handler receives what the WhatsApp side sees. The bot logic implements it.
type Handler interface {
	HandleInbound(ctx context.Context, msg Inbound)
	// HandleStaffReply fires when someone answers a chat from the phone
	// itself, so the bot can step aside in that chat.
	HandleStaffReply(ctx context.Context, tenantID, deviceID int64, chat string)
}

// LogHandler only logs. It stands in until the bot logic exists.
type LogHandler struct{ Log *slog.Logger }

func (h LogHandler) HandleInbound(_ context.Context, msg Inbound) {
	h.Log.Info("inbound message", "tenant", msg.TenantID, "device", msg.DeviceID,
		"group", msg.IsGroup, "media", msg.Media, "chars", len([]rune(msg.Text)))
}

func (h LogHandler) HandleStaffReply(_ context.Context, tenantID, deviceID int64, _ string) {
	h.Log.Info("staff replied from phone", "tenant", tenantID, "device", deviceID)
}

func inboundFrom(d Device, e *events.Message) Inbound {
	msg := e.Message
	in := Inbound{
		TenantID:  d.TenantID,
		DeviceID:  d.ID,
		MessageID: e.Info.ID,
		Chat:      e.Info.Chat.String(),
		Sender:    e.Info.Sender.String(),
		PushName:  e.Info.PushName,
		IsGroup:   e.Info.IsGroup,
		Timestamp: e.Info.Timestamp,
	}
	switch {
	case msg.GetConversation() != "":
		in.Text = msg.GetConversation()
	case msg.GetExtendedTextMessage() != nil:
		in.Text = msg.GetExtendedTextMessage().GetText()
	case msg.GetImageMessage() != nil:
		in.Media, in.Text = "image", msg.GetImageMessage().GetCaption()
	case msg.GetDocumentMessage() != nil:
		in.Media, in.Text = "document", msg.GetDocumentMessage().GetCaption()
	case msg.GetVideoMessage() != nil:
		in.Media, in.Text = "video", msg.GetVideoMessage().GetCaption()
	case msg.GetAudioMessage() != nil:
		in.Media = "audio"
	}
	return in
}

// waLogger adapts slog to whatsmeow's logger interface.
type waLogger struct{ l *slog.Logger }

func newWALogger(l *slog.Logger) waLog.Logger { return waLogger{l: l.With("component", "whatsmeow")} }

func (w waLogger) Errorf(msg string, args ...any) { w.l.Error(fmt.Sprintf(msg, args...)) }
func (w waLogger) Warnf(msg string, args ...any)  { w.l.Warn(fmt.Sprintf(msg, args...)) }
func (w waLogger) Infof(msg string, args ...any)  { w.l.Debug(fmt.Sprintf(msg, args...)) }
func (w waLogger) Debugf(string, ...any)          {}
func (w waLogger) Sub(module string) waLog.Logger { return waLogger{l: w.l.With("module", module)} }
