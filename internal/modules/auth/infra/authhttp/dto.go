package authhttp

import (
	"encoding/json"
	"time"

	"golang_boilerplate_module/internal/modules/auth/application/authusecases"
	"golang_boilerplate_module/internal/modules/users/userscontract"
)

// Request bodies.

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	DeviceID string `json:"device_id"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	DeviceID string `json:"device_id"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
	DeviceID     string `json:"device_id"`
}

type confirmEmailRequest struct {
	Token string `json:"token" form:"token"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// Response bodies.

type userResponse struct {
	ID            int64           `json:"id"`
	Name          string          `json:"name"`
	Email         string          `json:"email"`
	ImgURL        *string         `json:"img_url"`
	Admin         bool            `json:"admin"`
	Active        bool            `json:"active"`
	EmailVerified bool            `json:"email_verified"`
	Source        string          `json:"source"`
	Metadata      json.RawMessage `json:"metadata,omitempty"`
	LastAccess    *time.Time      `json:"last_access,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     *time.Time      `json:"updated_at,omitempty"`
}

type tokenPairResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type sessionResponse struct {
	User      userResponse      `json:"user"`
	TokenPair tokenPairResponse `json:"token_pair"`
}

type pendingVerificationResponse struct {
	User    userResponse `json:"user"`
	Message string       `json:"message"`
}

type refreshResponse struct {
	TokenPair tokenPairResponse `json:"token_pair"`
}

func toUserResponse(a userscontract.Account) userResponse {
	return userResponse{
		ID: a.ID, Name: a.Name, Email: a.Email, ImgURL: a.ImgURL, Admin: a.Admin, Active: a.Active,
		EmailVerified: a.EmailVerified, Source: a.Source, Metadata: a.Metadata, LastAccess: a.LastAccess,
		CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt,
	}
}

func toTokenPairResponse(t authusecases.TokensOutput) tokenPairResponse {
	return tokenPairResponse{AccessToken: t.AccessToken, RefreshToken: t.RefreshToken, ExpiresIn: t.ExpiresIn}
}
