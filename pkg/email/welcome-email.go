package email

import (
	"context"
	"encoding/json"

	"github.com/hibiken/asynq"
	"github.com/kamalsingh200238/gobase/pkg/event"
	"github.com/kamalsingh200238/gobase/pkg/ui/emails"
	"github.com/rs/zerolog/log"
)

func (s *EmailService) SendWelcomeEmail(ctx context.Context, task *asynq.Task) error {
	var eventData event.Event
	if err := json.Unmarshal(task.Payload(), &eventData); err != nil {
		log.Err(err).Msg("failed to marshal event payload")
		return err
	}

	var data event.UserRegisteredEventData
	if err := json.Unmarshal(eventData.Data, &data); err != nil {
		log.Err(err).Msg("failed to unmarshal user registered event")
		return err
	}

	subLogger := log.With().Any("event", eventData).Logger()

	subLogger.Info().Msg("sending welcome email")
	err := s.sendEmail(
		s.defaultFrom,
		[]string{data.UserEmail},
		[]string{},
		[]string{},
		"Welcome to gobase",
		emails.WelcomeEmail(data.UserName, data.UserEmail, data.EmailVerificationLink),
	)
	if err != nil {
		log.Err(err).Any("event", eventData).Any("data", data).Msg("failed to send welcome email")
		return err
	}
	subLogger.Info().Msg("welcome email sent")

	return nil
}
