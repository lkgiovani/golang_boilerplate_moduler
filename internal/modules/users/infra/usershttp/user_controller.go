package usershttp

import (
	"encoding/json"
	"strconv"
	"time"

	"golang_boilerplate_module/internal/modules/users/application/usersusecases"
	"golang_boilerplate_module/internal/modules/users/usersdomain"
	"golang_boilerplate_module/internal/shared/application/usecase"
	"golang_boilerplate_module/internal/shared/infra/http/httpauth"

	"github.com/gofiber/fiber/v2"
)

type createUserRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type updateMeRequest struct {
	Name   *string `json:"name,omitempty"`
	ImgURL *string `json:"img_url,omitempty"`
}

type userSummaryResponse struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type profileResponse struct {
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

func toSummaryResponse(u usersusecases.UserOutput) userSummaryResponse {
	return userSummaryResponse{ID: u.ID, Name: u.Name, Email: u.Email}
}

func toProfileResponse(p usersusecases.ProfileOutput) profileResponse {
	return profileResponse{
		ID: p.ID, Name: p.Name, Email: p.Email, ImgURL: p.ImgURL, Admin: p.Admin, Active: p.Active,
		EmailVerified: p.EmailVerified, Source: p.Source, Metadata: p.Metadata, LastAccess: p.LastAccess,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

// UserController translates HTTP requests into users use case calls.
type UserController struct {
	createUser usecase.UseCase[usersusecases.CreateUserInput, usersusecases.UserOutput]
	getUser    usecase.UseCase[usersusecases.GetUserInput, usersusecases.UserOutput]
	getMe      usecase.UseCase[usersusecases.GetMeInput, usersusecases.ProfileOutput]
	updateMe   usecase.UseCase[usersusecases.UpdateMeInput, usersusecases.ProfileOutput]
}

func NewUserController(
	createUser usecase.UseCase[usersusecases.CreateUserInput, usersusecases.UserOutput],
	getUser usecase.UseCase[usersusecases.GetUserInput, usersusecases.UserOutput],
	getMe usecase.UseCase[usersusecases.GetMeInput, usersusecases.ProfileOutput],
	updateMe usecase.UseCase[usersusecases.UpdateMeInput, usersusecases.ProfileOutput],
) *UserController {
	return &UserController{createUser: createUser, getUser: getUser, getMe: getMe, updateMe: updateMe}
}

// GetMe handles GET /api/users/me (authenticated).
func (ctrl *UserController) GetMe(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return usersdomain.MissingUserIdentity()
	}
	profile, err := ctrl.getMe.Execute(c.UserContext(), usersusecases.GetMeInput{UserID: principal.UserID})
	if err != nil {
		return err
	}
	return c.JSON(toProfileResponse(profile))
}

// UpdateMe handles PUT /api/users/me (authenticated).
func (ctrl *UserController) UpdateMe(c *fiber.Ctx) error {
	principal, ok := httpauth.PrincipalFrom(c)
	if !ok {
		return usersdomain.MissingUserIdentity()
	}
	var req updateMeRequest
	if err := c.BodyParser(&req); err != nil {
		return usersdomain.InvalidRequestBody()
	}

	profile, err := ctrl.updateMe.Execute(c.UserContext(), usersusecases.UpdateMeInput{
		UserID: principal.UserID,
		Name:   req.Name,
		ImgURL: req.ImgURL,
	})
	if err != nil {
		return err
	}
	return c.JSON(toProfileResponse(profile))
}

// Create handles POST /api/users.
func (ctrl *UserController) Create(c *fiber.Ctx) error {
	var req createUserRequest
	if err := c.BodyParser(&req); err != nil {
		return usersdomain.InvalidRequestBody()
	}
	user, err := ctrl.createUser.Execute(c.UserContext(), usersusecases.CreateUserInput{Name: req.Name, Email: req.Email})
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusCreated).JSON(toSummaryResponse(user))
}

// GetByID handles GET /api/users/:id.
func (ctrl *UserController) GetByID(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return usersdomain.InvalidUserID()
	}
	user, err := ctrl.getUser.Execute(c.UserContext(), usersusecases.GetUserInput{ID: id})
	if err != nil {
		return err
	}
	return c.JSON(toSummaryResponse(user))
}
