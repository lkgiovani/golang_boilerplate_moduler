package userspersistence

import (
	"database/sql"
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/users/usersdomain"
)

type userModel struct {
	ID            int64 `gorm:"primaryKey;autoIncrement"`
	Name          string
	Email         string
	Password      *string
	ImgURL        *string `gorm:"column:img_url"`
	Admin         bool
	Active        bool
	EmailVerified bool
	Source        string
	Metadata      json.RawMessage `gorm:"type:jsonb"`
	LastAccess    *time.Time
	CreatedAt     time.Time
	UpdatedAt     sql.NullTime
}

func (userModel) TableName() string { return "users" }

func toModel(u *usersdomain.User) *userModel {
	s := u.Snapshot()
	model := &userModel{
		ID: s.ID, Name: s.Name, Email: s.Email, Password: s.PasswordHash, ImgURL: s.ImgURL,
		Admin: s.Admin, Active: s.Active, EmailVerified: s.EmailVerified, Source: s.Source,
		Metadata: s.Metadata, LastAccess: s.LastAccess, CreatedAt: s.CreatedAt,
	}
	if s.UpdatedAt != nil {
		model.UpdatedAt = sql.NullTime{Time: *s.UpdatedAt, Valid: true}
	}
	return model
}

func toDomain(m *userModel) *usersdomain.User {
	s := usersdomain.UserSnapshot{
		ID: m.ID, Name: m.Name, Email: m.Email, PasswordHash: m.Password, ImgURL: m.ImgURL,
		Admin: m.Admin, Active: m.Active, EmailVerified: m.EmailVerified, Source: m.Source,
		Metadata: m.Metadata, LastAccess: m.LastAccess, CreatedAt: m.CreatedAt,
	}
	if m.UpdatedAt.Valid {
		updated := m.UpdatedAt.Time
		s.UpdatedAt = &updated
	}
	return usersdomain.RestoreUser(s)
}
