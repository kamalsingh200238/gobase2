package event

import "github.com/google/uuid"

type UserRegisteredEventData struct {
	UserID                uuid.UUID `json:"user_id"`
	UserEmail             string    `json:"user_email"`
	UserName              string    `json:"user_name"`
	EmailVerificationLink string    `json:"email_verification_link"`
}

func (p *Publisher) PublishUserRegistered(userID uuid.UUID, email, name, emailVerficationLink string) error {
	data := UserRegisteredEventData{
		UserID:                userID,
		UserEmail:             email,
		UserName:              name,
		EmailVerificationLink: emailVerficationLink,
	}

	return p.publish(UserRegisteredEvent, data)
}
