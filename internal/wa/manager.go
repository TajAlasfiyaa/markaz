// Package wa runs the WhatsApp connections, one whatsmeow client per linked
// number, behind a small API the rest of the app uses.
package wa

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	wastore "go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"

	"github.com/TajAlasfiyaa/markaz/internal/config"
)

var (
	ErrNotConnected  = errors.New("device is not connected")
	ErrAlreadyLinked = errors.New("device already has a linked number")
	ErrLeaseHeld     = errors.New("device connection is held by another process")
)

// PairUpdate is one step of linking a number by QR code.
type PairUpdate struct {
	// Kind is "code" (show Code as a QR), "success", or "error".
	Kind    string
	Code    string
	Timeout time.Duration
	Message string
}

// Manager owns every live WhatsApp connection in this process.
type Manager struct {
	cfg       config.WA
	owner     string
	devices   *DeviceStore
	container *sqlstore.Container
	handler   Handler
	log       *slog.Logger

	mu       sync.Mutex
	sessions map[int64]*session
}

type session struct {
	m         *Manager
	device    Device
	client    *whatsmeow.Client
	pacer     *Pacer
	stopRenew context.CancelFunc
}

// NewManager wires a manager. container stores whatsmeow's keys; owner names
// this process in device leases.
func NewManager(cfg config.WA, owner string, devices *DeviceStore, container *sqlstore.Container, handler Handler, log *slog.Logger) *Manager {
	return &Manager{
		cfg:       cfg,
		owner:     owner,
		devices:   devices,
		container: container,
		handler:   handler,
		log:       log,
		sessions:  map[int64]*session{},
	}
}

// Start connects every linked number this process can lease. A number that
// fails to connect is logged and skipped so the others still come up.
func (m *Manager) Start(ctx context.Context) error {
	if err := m.connectLinked(ctx); err != nil {
		return err
	}
	go m.reconnectLoop(ctx)
	return nil
}

// connectLinked connects every linked number this process does not hold yet.
func (m *Manager) connectLinked(ctx context.Context) error {
	linked, err := m.devices.Linked(ctx)
	if err != nil {
		return fmt.Errorf("list linked devices: %w", err)
	}
	for _, d := range linked {
		if m.session(d.ID) != nil {
			continue
		}
		err := m.connect(ctx, d)
		switch {
		case errors.Is(err, ErrLeaseHeld):
			// Another process holds it, or a crashed one whose lease has not
			// expired yet; the next pass tries again.
			m.log.Debug("device held elsewhere", "device", d.ID)
		case err != nil:
			m.log.Warn("device not connected", "device", d.ID, "err", err)
		}
	}
	return nil
}

// reconnectLoop picks up numbers whose lease freed up: after a crash, a lost
// lease, or a dropped connection.
func (m *Manager) reconnectLoop(ctx context.Context) {
	t := time.NewTicker(m.cfg.LeaseTTL)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.connectLinked(ctx); err != nil {
				m.log.Warn("reconnect linked devices", "err", err)
			}
		}
	}
}

// Close disconnects every number and releases the leases.
func (m *Manager) Close() {
	m.mu.Lock()
	sessions := make([]*session, 0, len(m.sessions))
	for _, s := range m.sessions {
		sessions = append(sessions, s)
	}
	m.mu.Unlock()
	for _, s := range sessions {
		m.drop(s)
	}
}

func (m *Manager) connect(ctx context.Context, d Device) error {
	if err := m.lease(ctx, d.ID); err != nil {
		return err
	}
	jid, err := types.ParseJID(d.JID)
	if err != nil {
		m.release(d.ID)
		return fmt.Errorf("parse jid %q: %w", d.JID, err)
	}
	keys, err := m.container.GetDevice(ctx, jid)
	if err != nil {
		m.release(d.ID)
		return fmt.Errorf("load whatsmeow device: %w", err)
	}
	if keys == nil {
		// The keys are gone, so the number must be linked again.
		m.release(d.ID)
		return m.devices.SetStatus(ctx, d.ID, StatusLoggedOut)
	}
	s := m.newSession(d, keys)
	if err := s.client.Connect(); err != nil {
		m.drop(s)
		return fmt.Errorf("connect: %w", err)
	}
	return nil
}

// Pair links a new number to device by QR code. The returned channel streams
// QR codes until the phone scans one, pairing fails, or ctx ends.
func (m *Manager) Pair(ctx context.Context, tenantID, deviceID int64) (<-chan PairUpdate, error) {
	d, err := m.devices.Get(ctx, tenantID, deviceID)
	if err != nil {
		return nil, err
	}
	if d.JID != "" && d.Status != StatusLoggedOut {
		return nil, ErrAlreadyLinked
	}
	if err := m.lease(ctx, d.ID); err != nil {
		return nil, err
	}

	s := m.newSession(d, m.container.NewDevice())
	qr, err := s.client.GetQRChannel(context.WithoutCancel(ctx))
	if err == nil {
		err = s.client.Connect()
	}
	if err != nil {
		m.drop(s)
		return nil, fmt.Errorf("start pairing: %w", err)
	}
	out := make(chan PairUpdate)
	go func() {
		defer close(out)
		send := func(u PairUpdate) bool {
			select {
			case out <- u:
				return true
			case <-ctx.Done():
				return false
			}
		}
		for {
			select {
			case <-ctx.Done():
				m.abandonPairing(s)
				return
			case item, ok := <-qr:
				if !ok {
					return
				}
				switch item.Event {
				case whatsmeow.QRChannelEventCode:
					if !send(PairUpdate{Kind: "code", Code: item.Code, Timeout: item.Timeout}) {
						m.abandonPairing(s)
						return
					}
				case whatsmeow.QRChannelEventPasskeyRequest, whatsmeow.QRChannelEventPasskeyResponse:
					m.log.Info("pairing passkey step", "device", d.ID, "event", item.Event)
				case whatsmeow.QRChannelSuccess.Event:
					jid := s.client.Store.GetJID()
					bg := context.WithoutCancel(ctx)
					if err := m.devices.SetPaired(bg, d.ID, jid.String(), m.cfg.PairCooldown); err != nil {
						m.log.Error("save paired device", "device", d.ID, "err", err)
					}
					now := time.Now()
					s.device.JID = jid.String()
					s.device.PairedAt = &now
					m.log.Info("number linked", "device", d.ID, "tenant", tenantID)
					send(PairUpdate{Kind: "success"})
					return
				default:
					m.abandonPairing(s)
					msg := item.Event
					if item.Error != nil {
						msg = item.Error.Error()
					}
					send(PairUpdate{Kind: "error", Message: msg})
					return
				}
			}
		}
	}()
	return out, nil
}

// abandonPairing stops a pairing that did not finish. The device row never
// left its unlinked state, so there is nothing to undo there.
func (m *Manager) abandonPairing(s *session) {
	m.drop(s)
}

// SendText sends a text message from deviceID to the chat `to` (a JID string),
// paced and with a typing indicator first. It returns the message id.
func (m *Manager) SendText(ctx context.Context, deviceID int64, to, text string) (string, error) {
	s := m.session(deviceID)
	if s == nil {
		return "", ErrNotConnected
	}
	jid, err := types.ParseJID(to)
	if err != nil {
		return "", fmt.Errorf("parse recipient: %w", err)
	}
	if err := s.pacer.Wait(ctx); err != nil {
		return "", err
	}
	_ = s.client.SendChatPresence(ctx, jid, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	if err := sleepCtx(ctx, TypingDuration(text)); err != nil {
		return "", err
	}

	// Record the id before sending: the echo of our own message can arrive
	// before SendMessage returns, and must not look like a staff reply.
	id := s.client.GenerateMessageID()
	if err := m.devices.RecordBotMessage(ctx, deviceID, id); err != nil {
		return "", fmt.Errorf("record bot message: %w", err)
	}
	_, err = s.client.SendMessage(ctx, jid, &waE2E.Message{Conversation: proto.String(text)}, whatsmeow.SendRequestExtra{ID: id})
	_ = s.client.SendChatPresence(ctx, jid, types.ChatPresencePaused, "")
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	return id, nil
}

// MaxMediaBytes caps a downloaded attachment. Receipts and ID photos are far
// smaller; anything bigger is not what the bot asked for.
const MaxMediaBytes = 15 << 20

// ErrTooLarge means an attachment is over MaxMediaBytes.
var ErrTooLarge = errors.New("attachment too large")

// DownloadMedia fetches the image or document attached to msg.
func (m *Manager) DownloadMedia(ctx context.Context, msg Inbound) ([]byte, error) {
	if msg.media == nil {
		return nil, errors.New("message has no downloadable media")
	}
	if sized, ok := msg.media.(interface{ GetFileLength() uint64 }); ok && sized.GetFileLength() > MaxMediaBytes {
		return nil, ErrTooLarge
	}
	s := m.session(msg.DeviceID)
	if s == nil {
		return nil, ErrNotConnected
	}
	data, err := s.client.Download(ctx, msg.media)
	if err != nil {
		return nil, fmt.Errorf("download: %w", err)
	}
	if len(data) > MaxMediaBytes {
		return nil, ErrTooLarge
	}
	return data, nil
}

// MarkRead sends the blue ticks for msg, as a person reading it would.
func (m *Manager) MarkRead(ctx context.Context, msg Inbound) error {
	s := m.session(msg.DeviceID)
	if s == nil {
		return ErrNotConnected
	}
	chat, err := types.ParseJID(msg.Chat)
	if err != nil {
		return err
	}
	sender, err := types.ParseJID(msg.Sender)
	if err != nil {
		return err
	}
	return s.client.MarkRead(ctx, []types.MessageID{msg.MessageID}, time.Now(), chat, sender)
}

func (m *Manager) newSession(d Device, keys *wastore.Device) *session {
	client := whatsmeow.NewClient(keys, newWALogger(m.log.With("device", d.ID)))
	// Linking an old number would otherwise pull years of history we never use.
	client.ManualHistorySyncDownload = true

	renewCtx, cancel := context.WithCancel(context.Background())
	s := &session{
		m:         m,
		device:    d,
		client:    client,
		pacer:     NewPacer(m.cfg.MinGap, m.cfg.MaxGap, m.cfg.MaxPerMinute),
		stopRenew: cancel,
	}
	client.AddEventHandler(s.handleEvent)

	m.mu.Lock()
	m.sessions[d.ID] = s
	m.mu.Unlock()
	go m.renewLease(renewCtx, s)
	return s
}

func (m *Manager) session(deviceID int64) *session {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sessions[deviceID]
}

// drop disconnects a session, forgets it and releases its lease.
func (m *Manager) drop(s *session) {
	m.mu.Lock()
	if m.sessions[s.device.ID] == s {
		delete(m.sessions, s.device.ID)
	}
	m.mu.Unlock()
	s.stopRenew()
	s.client.Disconnect()
	m.release(s.device.ID)
}

func (m *Manager) lease(ctx context.Context, deviceID int64) error {
	ok, err := m.devices.AcquireLease(ctx, deviceID, m.owner, m.cfg.LeaseTTL)
	if err != nil {
		return fmt.Errorf("acquire lease: %w", err)
	}
	if !ok {
		return ErrLeaseHeld
	}
	return nil
}

func (m *Manager) release(deviceID int64) {
	if err := m.devices.ReleaseLease(context.Background(), deviceID, m.owner); err != nil {
		m.log.Warn("release lease", "device", deviceID, "err", err)
	}
}

// renewLease extends the lease until ctx ends. Losing the lease means another
// process took the number over, so this one disconnects.
func (m *Manager) renewLease(ctx context.Context, s *session) {
	t := time.NewTicker(m.cfg.LeaseTTL / 3)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := m.lease(ctx, s.device.ID); err != nil {
				if ctx.Err() != nil {
					return
				}
				m.log.Error("lost device lease, disconnecting", "device", s.device.ID, "err", err)
				m.drop(s)
				return
			}
		}
	}
}

func (s *session) handleEvent(evt any) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m := s.m
	switch e := evt.(type) {
	case *events.Connected:
		m.setStatus(ctx, s, StatusConnected)
	case *events.Disconnected:
		m.setStatus(ctx, s, StatusDisconnected)
	case *events.LoggedOut:
		m.log.Warn("number logged out", "device", s.device.ID, "reason", e.Reason)
		m.setStatus(ctx, s, StatusLoggedOut)
		go m.drop(s)
	case *events.StreamReplaced:
		m.log.Warn("connection replaced by another client", "device", s.device.ID)
		m.setStatus(ctx, s, StatusDisconnected)
		go m.drop(s)
	case *events.Message:
		m.onMessage(ctx, s, e)
	}
}

func (m *Manager) setStatus(ctx context.Context, s *session, status string) {
	if err := m.devices.SetStatus(ctx, s.device.ID, status); err != nil {
		m.log.Warn("save device status", "device", s.device.ID, "status", status, "err", err)
	}
}

func (m *Manager) onMessage(ctx context.Context, s *session, e *events.Message) {
	info := e.Info
	if info.Chat.Server == types.BroadcastServer {
		return // statuses and broadcast lists
	}
	log := m.log.With("device", s.device.ID, "message", info.ID)

	// After a reconnect WhatsApp delivers what arrived while we were away,
	// and right after pairing it replays the phone's recent chats. Recent
	// messages still get an answer; older ones, and anything from before the
	// number was linked, are left to a person.
	if isStale(info.Timestamp, time.Now(), m.cfg.OfflineWindow, s.device.PairedAt) {
		return
	}

	if info.IsFromMe {
		bot, err := m.devices.IsBotMessage(ctx, s.device.ID, info.ID)
		if err != nil {
			log.Warn("check bot message", "err", err)
			return
		}
		if !bot && !info.IsGroup {
			m.handler.HandleStaffReply(ctx, s.device.TenantID, s.device.ID, info.Chat.String())
		}
		return
	}

	fresh, err := m.devices.MarkProcessed(ctx, s.device.ID, info.ID)
	if err != nil {
		log.Warn("mark processed", "err", err)
		return
	}
	if !fresh {
		return
	}
	m.handler.HandleInbound(ctx, inboundFrom(s.device, e))
}

// isStale reports whether a message sent at sent is too old to act on: older
// than the offline window, or sent before the number was paired.
func isStale(sent, now time.Time, window time.Duration, pairedAt *time.Time) bool {
	if now.Sub(sent) > window {
		return true
	}
	return pairedAt != nil && sent.Before(*pairedAt)
}
