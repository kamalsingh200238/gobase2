package auth

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/gookit/validate"
	"github.com/jackc/pgx/v5"
	"github.com/kamalsingh200238/gobase/db"
	"github.com/kamalsingh200238/gobase/internal/response"
	routename "github.com/kamalsingh200238/gobase/internal/route-name"
	"github.com/kamalsingh200238/gobase/internal/validation"
	"github.com/kamalsingh200238/gobase/pkg/ui/pages"
	"github.com/labstack/echo/v4"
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
	subLogger := requestLogger(c)
	sess, err := a.getSession(c)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}
	if sess == nil {
		subLogger.Error().Msg("found a nil session")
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
	subLogger := requestLogger(c)
	var req registerUserReq
	if err := c.Bind(&req); err != nil {
		subLogger.Error().Err(err).Msg("failed to read form data from request")
		return response.InternalServerError(c)
	}

	// Get session to retrieve CSRF token for re-rendering if needed
	sess, err := a.getSession(c)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to get session")
		return response.InternalServerError(c)
	}
	if sess == nil {
		subLogger.Error().Msg("found a nil session")
		return response.InternalServerError(c)
	}

	v := validate.Struct(req)
	if !v.Validate() {
		errs := validation.FormatValidationErrors(v.Errors.All())
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.RegisterPage(
				c,
				pages.RegisterFormData{FullName: req.FullName, Email: req.Email},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	if req.Password != req.ConfirmPassword {
		errs := map[string]string{
			"ConfirmPassword": "Passwords do not match",
		}
		return response.Render(
			c,
			http.StatusBadRequest,
			pages.RegisterPage(
				c,
				pages.RegisterFormData{FullName: req.FullName, Email: req.Email},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	// Generate hash before transaction to prevent timing attacks
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		subLogger.Error().Err(err).Msg("failed to hash password")
		return response.InternalServerError(c)
	}

	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		_, err := qtx.GetUserByEmail(c.Request().Context(), req.Email)
		if err == nil {
			return ErrEmailTaken
		}

		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		id, err := uuid.NewV7()
		if err != nil {
			return err
		}

		user, err := qtx.CreateUser(c.Request().Context(), db.CreateUserParams{
			ID:           id,
			FullName:     req.FullName,
			Email:        req.Email,
			PasswordHash: string(hashedPassword),
		})
		if err != nil {
			return err
		}

		if err = a.regenerateSession(c, &user); err != nil {
			return err
		}

		// Handle Remember Me
		if req.RememberMe {
			if err := a.IssueRememberToken(c, user.ID); err != nil {
				return err
			}
		}

		// TODO: ADD VERIFY EMAIL LINK
		err = a.eventPublisher.PublishUserRegistered(user.ID, user.Email, user.FullName, "")
		if err != nil {
			return err
		}

		subLogger.Info().
			Str("user_id", user.ID.String()).
			Bool("remember_me", req.RememberMe).
			Msg("user registered successfully")

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrEmailTaken) {
			return response.Render(
				c,
				http.StatusBadRequest,
				pages.RegisterPage(
					c,
					pages.RegisterFormData{FullName: req.FullName, Email: req.Email},
					map[string]string{"Email": "Email is already taken"},
					sess.Payload.CSRF,
				),
			)
		}

		subLogger.Error().Err(err).Msg("failed to register user")
		return response.InternalServerError(c)
	}

	return response.Redirect(c, c.Echo().Reverse(routename.HomePage))
}
