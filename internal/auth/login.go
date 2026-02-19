package auth

import (
	"errors"
	"net/http"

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

type loginReq struct {
	Email    string `form:"email"    validate:"required|email"`
	Password string `form:"password" validate:"required"`
}

func (r loginReq) Messages() map[string]string {
	return validate.MS{
		"Email.required":    "Email is required",
		"Email.email":       "Email is invalid",
		"Password.required": "Password is required",
	}
}

// ShowLoginPage renders the login page.
// It retrieves the current session to obtain the CSRF token for form submission.
func (a *AuthService) ShowLoginPage(c echo.Context) error {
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
		pages.LoginPage(c, pages.LoginFormData{}, map[string]string{}, sess.Payload.CSRF),
	)
}

// Login handles user authentication.
// It validates credentials, regenerates the session (prevents session fixation),
// and issues a remember token if requested.
func (a *AuthService) Login(c echo.Context) error {
	subLogger := requestLogger(c)

	var req loginReq
	if err := c.Bind(&req); err != nil {
		subLogger.Error().Err(err).Msg("failed to read form data from request")
		return response.InternalServerError(c)
	}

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
			pages.LoginPage(
				c,
				pages.LoginFormData{Email: req.Email},
				errs,
				sess.Payload.CSRF,
			),
		)
	}

	var user db.User
	err = a.db.WithTransaction(c.Request().Context(), func(qtx *db.Queries) error {
		var err error
		user, err = qtx.GetUserByEmail(c.Request().Context(), req.Email)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalidCredentials
			}
			return err
		}

		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
			return ErrInvalidCredentials
		}

		return nil
	})
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			return response.Render(
				c,
				http.StatusBadRequest,
				pages.LoginPage(
					c,
					pages.LoginFormData{Email: req.Email},
					map[string]string{"Password": "Invalid credentials"},
					sess.Payload.CSRF,
				),
			)
		}

		subLogger.Error().Err(err).Msg("failed to authenticate user")
		return response.InternalServerError(c)
	}

	// Capture intended URL before regenerateSession destroys the old session
	intendedURL := sess.Payload.IntendedURL

	if err := a.regenerateSession(c, &user); err != nil {
		subLogger.Error().Err(err).Msg("failed to regenerate session after login")
		return response.InternalServerError(c)
	}

	subLogger.Info().
		Str("user_id", user.ID.String()).
		Msg("user logged in successfully")

	redirectTo := c.Echo().Reverse(routename.HomePage)
	if isValidIntendedURL(intendedURL) {
		redirectTo = intendedURL
	}

	return response.Redirect(c, redirectTo)
}
