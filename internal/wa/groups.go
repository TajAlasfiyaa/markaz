package wa

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"go.mau.fi/whatsmeow/types"
)

// Group is a WhatsApp group a number belongs to, and what it may do there.
type Group struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
	// IsAdmin means the number can open and close the group.
	IsAdmin bool `json:"is_admin"`
	// IsAnnounce means only admins can post: the group is closed.
	IsAnnounce bool      `json:"is_announce"`
	CheckedAt  time.Time `json:"checked_at"`
}

// CanPost reports whether the number can send to the group as it is now.
func (g Group) CanPost() bool { return g.IsAdmin || !g.IsAnnounce }

// Groups fetches the number's groups from WhatsApp.
func (m *Manager) Groups(ctx context.Context, deviceID int64) ([]Group, error) {
	s := m.session(deviceID)
	if s == nil {
		return nil, ErrNotConnected
	}
	infos, err := s.client.GetJoinedGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("list groups: %w", err)
	}
	groups := make([]Group, 0, len(infos))
	for _, info := range infos {
		groups = append(groups, s.groupOf(info))
	}
	return groups, nil
}

// Group fetches one group's current state. Permissions change, so the
// scheduler checks right before every send.
func (m *Manager) Group(ctx context.Context, deviceID int64, groupJID string) (Group, error) {
	s := m.session(deviceID)
	if s == nil {
		return Group{}, ErrNotConnected
	}
	jid, err := types.ParseJID(groupJID)
	if err != nil {
		return Group{}, err
	}
	info, err := s.client.GetGroupInfo(ctx, jid)
	if err != nil {
		return Group{}, fmt.Errorf("group info: %w", err)
	}
	return s.groupOf(info), nil
}

// SetGroupClosed closes a group to everyone but admins, or opens it.
func (m *Manager) SetGroupClosed(ctx context.Context, deviceID int64, groupJID string, closed bool) error {
	s := m.session(deviceID)
	if s == nil {
		return ErrNotConnected
	}
	jid, err := types.ParseJID(groupJID)
	if err != nil {
		return err
	}
	return s.client.SetGroupAnnounce(ctx, jid, closed)
}

func (s *session) groupOf(info *types.GroupInfo) Group {
	me, myLID := s.client.Store.GetJID(), s.client.Store.GetLID()
	g := Group{JID: info.JID.String(), Name: info.Name, IsAnnounce: info.IsAnnounce, CheckedAt: time.Now()}
	for _, p := range info.Participants {
		mine := (!me.IsEmpty() && (p.JID.User == me.User || p.PhoneNumber.User == me.User)) ||
			(!myLID.IsEmpty() && (p.JID.User == myLID.User || p.LID.User == myLID.User))
		if mine {
			g.IsAdmin = p.IsAdmin || p.IsSuperAdmin
			break
		}
	}
	return g
}

// SaveGroups replaces the stored list of a device's groups.
func (s *DeviceStore) SaveGroups(ctx context.Context, tenantID, deviceID int64, groups []Group) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM device_groups WHERE tenant_id = $1 AND device_id = $2`, tenantID, deviceID); err != nil {
			return err
		}
		for _, g := range groups {
			if _, err := tx.Exec(ctx,
				`INSERT INTO device_groups (device_id, group_jid, tenant_id, name, is_admin, is_announce, checked_at)
				 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
				deviceID, g.JID, tenantID, g.Name, g.IsAdmin, g.IsAnnounce, g.CheckedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

// StoredGroups returns a tenant device's groups as last fetched, admin
// groups first.
func (s *DeviceStore) StoredGroups(ctx context.Context, tenantID, deviceID int64) ([]Group, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT group_jid, name, is_admin, is_announce, checked_at FROM device_groups
		  WHERE tenant_id = $1 AND device_id = $2 ORDER BY is_admin DESC, name`, tenantID, deviceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Group])
}
