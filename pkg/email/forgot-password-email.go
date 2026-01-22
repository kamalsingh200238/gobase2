package email

import (
	"context"
	"encoding/json"

	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/kamalsingh200238/gobase/pkg/ui/emails"
	"github.com/rs/zerolog/log"
)

func (s *EmailService) SendPasswordResetEmail(ctx context.Context, task *asynq.Task) error {
	var eventData event.Event
	if err := json.Unmarshal(task.Payload(), &eventData); err != nil {
		log.Err(err).Msg("failed to marshal event payload")
		return err
	}

	var data event.UserForgotPasswordEventData
	if err := json.Unmarshal(eventData.Data, &data); err != nil {
		log.Err(err).Msg("failed to unmarshal user forgot password event")
		return err
	}

	subLogger := log.With().
		Str("id", eventData.ID.String()).
		Str("email", data.UserEmail).
		Any("type", eventData.Type).
		Time("createdAt", eventData.CreatedAt).Logger()

	subLogger.Info().Msg("sending password reset email")
	err := s.sendEmail(
		s.defaultFrom,
		[]string{data.UserEmail},
		[]string{},
		[]string{},
		"Your Gobase Password Reset Request",
		emails.PasswordResetEmail(data.UserName, data.UserEmail, data.ResetPasswordLink),
	)
	if err != nil {
		subLogger.Err(err).Msg("failed to send password reset email")
		return err
	}
	subLogger.Info().Msg("sent password reset email successfully")

	return nil
}
