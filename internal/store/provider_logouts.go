package store

import (
	"context"
	"fmt"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"nilswitt.dev/tmd-kit/logout"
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

// ProviderLogouts is the store of the back-channel logouts tmd-kit's
// logout.Service keeps (see Store.ProviderLogouts).
type ProviderLogouts struct{ s *Store }

var _ logout.Store = ProviderLogouts{}

// ProviderLogouts returns the logouts table as a logout.Store.
func (s *Store) ProviderLogouts() ProviderLogouts { return ProviderLogouts{s: s} }

// Add stores l unless its ID is known; announce leaves it to be announced. It
// reports whether l was new.
func (p ProviderLogouts) Add(ctx context.Context, l logout.Logout, announce bool) (bool, error) {
	row := providerLogoutModel{
		ID: l.ID, Issuer: l.Issuer, Subject: l.Subject, SID: l.SID, IssuedAt: l.IssuedAt, Origin: l.Origin,
		ReceivedAt: time.Now(),
	}
	if !announce {
		row.AnnouncedAt = &row.ReceivedAt
	}

	res := p.s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if res.Error != nil {
		return false, fmt.Errorf("store provider logout: %w", res.Error)
	}

	return res.RowsAffected == 1, nil
}

// Since returns the logouts issued after t.
func (p ProviderLogouts) Since(ctx context.Context, t time.Time) ([]logout.Logout, error) {
	return p.find(ctx, p.s.db.WithContext(ctx).Where("issued_at > ?", t))
}

// Unannounced returns the logouts still to announce, oldest first.
func (p ProviderLogouts) Unannounced(ctx context.Context) ([]logout.Logout, error) {
	return p.find(ctx, p.s.db.WithContext(ctx).Where("announced_at IS NULL").Order("received_at"))
}

func (p ProviderLogouts) find(_ context.Context, q *gorm.DB) ([]logout.Logout, error) {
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

// MarkAnnounced records that the logout id was announced.
func (p ProviderLogouts) MarkAnnounced(ctx context.Context, id string) error {
	err := p.s.db.WithContext(ctx).Model(&providerLogoutModel{}).
		Where("id = ? AND announced_at IS NULL", id).
		Update("announced_at", gorm.Expr("now()")).Error
	if err != nil {
		return fmt.Errorf("mark provider logout announced: %w", err)
	}

	return nil
}

// DeleteBefore forgets the logouts issued before t.
func (p ProviderLogouts) DeleteBefore(ctx context.Context, t time.Time) error {
	if err := p.s.db.WithContext(ctx).Where("issued_at < ?", t).Delete(&providerLogoutModel{}).Error; err != nil {
		return fmt.Errorf("delete expired provider logouts: %w", err)
	}

	return nil
}
