package auth

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"
	"github.com/gookit/validate"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
	"golang.org/x/crypto/bcrypt"
)

type registerUserReq struct {
	FullName        string `form:"full_name"             validate:"required"`
	Email           string `form:"email"                 validate:"required|email"`
	Password        string `form:"password"              validate:"min_len:8|password"`
	ConfirmPassword string `form:"password_confirmation" validate:"required"`
	RememberMe      bool   `form:"remember_me"           validate:"-"`
}

func (r registerUserReq) Messages() map[string]string {
	return validate.MS{
		"FullName.required": "Full Name is required",
		"Email.required":    "Email is required",
		"Email.email":       "Email is invalid",
		"Password.min_len":  "Password length less then 8 chars",
	}
}

func (a *AuthService) ShowRegisterPage(c echo.Context) error {
	sess, err := a.sessionManager.GetSession(c)
	if err != nil {
		log.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}
	if sess == nil {
		log.Error().Msg("register page requires a session")
		return response.InternalServerError(c)
	}
	return response.Render(
		c,
		http.StatusOK,
		pages.RegisterPage(c, pages.RegisterFormData{}, map[string]string{}, sess.Payload.CSRF),
	)
}

// Register handles user registration.
// It validates the form data, checks for existing users, creates a new user,
// generates a session, and publishes a registration event.
func (a *AuthService) Register(c echo.Context) error {
	var req registerUserReq
	if err := c.Bind(&req); err != nil {
		log.Err(err).Msg("error in reading form data from request")
		return echo.ErrInternalServerError
	}

	// Get session to retrieve CSRF token for re-rendering if needed
	sess, err := a.sessionManager.GetSession(c)
	if err != nil {
		return fmt.Errorf("failed to get session: %w", err)
	}
	if sess == nil {
		return fmt.Errorf("registration requires a session")
	}
	if sess.Payload.CSRF == "" {
		return fmt.Errorf("registration requires a CSRF token")
	}
	csrfToken := sess.Payload.CSRF

	v := validate.Struct(req)
	if !v.Validate() {
		errs := validation.FormatValidationErrors(v.Errors.All())
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.RegisterPage(c, pages.RegisterFormData{FullName: req.FullName, Email: req.Email}, errs, csrfToken),
		)
	}

	if req.Password != req.ConfirmPassword {
		errs := map[string]string{
			"ConfirmPassword": "Passwords do not match",
		}
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.RegisterPage(c, pages.RegisterFormData{FullName: req.FullName, Email: req.Email}, errs, csrfToken),
		)
	}

	// Generate hash before transaction to prevent timing attacks
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		_, err := qtx.GetUserByEmail(c.Request().Context(), req.Email)
		if err == nil {
			return ErrEmailTaken
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("error in checking for existing user: %w", err)
		}

		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("failed to generate uuid v7: %w", err)
		}

		user, err := qtx.CreateUser(c.Request().Context(), db.CreateUserParams{
			ID:           id,
			FullName:     req.FullName,
			Email:        req.Email,
			PasswordHash: string(hashedPassword),
		})
		if err != nil {
			return fmt.Errorf("failed to create user: %w", err)
		}

		if err = a.sessionManager.RegenerateSession(c, &user); err != nil {
			return fmt.Errorf("failed to regenerate session: %w", err)
		}

		// Handle Remember Me
		if req.RememberMe {
			if err := a.IssueRememberToken(c, user.ID); err != nil {
				return fmt.Errorf("failed to issue remember token: %w", err)
			}
		}

		// TODO: ADD VERIFY EMAIL LINK
		err = a.eventPublisher.PublishUserRegistered(user.ID, user.Email, user.FullName, "")
		if err != nil {
			return fmt.Errorf("failed to publish user registered event in queue: %w", err)
		}

		return nil
	})
	if err != nil {
		return err
	}

	return nil
}
