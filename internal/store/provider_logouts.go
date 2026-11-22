package store

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"nilswitt.dev/tileserve-go/internal/logout"
)

// providerLogoutModel is a sign-out at the OpenID provider, received by this
// server or announced by another service over the message broker. Rows expire
// (logout.Service prunes them). AnnouncedAt nil marks a logout this server
// received and has still to announce: the table is also the outbox.
type providerLogoutModel struct {
	ID          string     `gorm:"column:id;primaryKey"`
	Issuer      string     `gorm:"column:issuer;not null"`
	Subject     string     `gorm:"column:subject;not null;default:''"`
	SID         string     `gorm:"column:sid;not null;default:''"`
	IssuedAt    time.Time  `gorm:"column:issued_at;not null;index"`
	Origin      string     `gorm:"column:origin;not null"`
	ReceivedAt  time.Time  `gorm:"column:received_at;not null;default:now()"`
	AnnouncedAt *time.Time `gorm:"column:announced_at"`
}

func (providerLogoutModel) TableName() string { return "provider_logouts" }

func (m providerLogoutModel) logout() logout.Logout {
	return logout.Logout{ID: m.ID, Issuer: m.Issuer, Subject: m.Subject, SID: m.SID, IssuedAt: m.IssuedAt, Origin: m.Origin}
}

var _ logout.Store = (*Store)(nil)

// AddProviderLogout stores l unless its ID is known; announce leaves it to be
// announced. It reports whether l was new.
func (s *Store) AddProviderLogout(ctx context.Context, l logout.Logout, announce bool) (bool, error) {
	row := providerLogoutModel{
		ID: l.ID, Issuer: l.Issuer, Subject: l.Subject, SID: l.SID, IssuedAt: l.IssuedAt, Origin: l.Origin,
		ReceivedAt: time.Now(),
	}
	if !announce {
		row.AnnouncedAt = &row.ReceivedAt
	}

	res := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if res.Error != nil {
		return false, fmt.Errorf("store provider logout: %w", res.Error)
	}

	return res.RowsAffected == 1, nil
}

// ProviderLogoutsSince returns the logouts issued after t.
func (s *Store) ProviderLogoutsSince(ctx context.Context, t time.Time) ([]logout.Logout, error) {
	return s.findProviderLogouts(ctx, s.db.WithContext(ctx).Where("issued_at > ?", t))
}

// UnannouncedProviderLogouts returns the logouts still to announce, oldest
// first.
func (s *Store) UnannouncedProviderLogouts(ctx context.Context) ([]logout.Logout, error) {
	return s.findProviderLogouts(ctx, s.db.WithContext(ctx).Where("announced_at IS NULL").Order("received_at"))
}

func (s *Store) findProviderLogouts(_ context.Context, q *gorm.DB) ([]logout.Logout, error) {
	var rows []providerLogoutModel
	if err := q.Find(&rows).Error; err != nil {
		return nil, fmt.Errorf("list provider logouts: %w", err)
	}

	out := make([]logout.Logout, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.logout())
	}

	return out, nil
}

// MarkProviderLogoutAnnounced records that the logout id was announced.
func (s *Store) MarkProviderLogoutAnnounced(ctx context.Context, id string) error {
	err := s.db.WithContext(ctx).Model(&providerLogoutModel{}).
		Where("id = ? AND announced_at IS NULL", id).
		Update("announced_at", gorm.Expr("now()")).Error
	if err != nil {
		return fmt.Errorf("mark provider logout announced: %w", err)
	}

	return nil
}

// DeleteProviderLogoutsBefore forgets the logouts issued before t.
func (s *Store) DeleteProviderLogoutsBefore(ctx context.Context, t time.Time) error {
	if err := s.db.WithContext(ctx).Where("issued_at < ?", t).Delete(&providerLogoutModel{}).Error; err != nil {
		return fmt.Errorf("delete expired provider logouts: %w", err)
	}

	return nil
}
