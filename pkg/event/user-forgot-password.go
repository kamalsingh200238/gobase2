package event

type UserForgotPasswordEventData struct {
	UserName          string `json:"user_name"`
	UserEmail         string `json:"user_email"`
	ResetToken        string `json:"reset_token"`
	ResetPasswordLink string `json:"reset_password_link"`
}

func (p *Publisher) PublishUserForgotPassword(name, email, resetPasswordLink string) error {
	data := UserForgotPasswordEventData{
		UserName:          name,
		UserEmail:         email,
		ResetPasswordLink: resetPasswordLink,
	}

	return p.publish(UserForgotPasswordEvent, data)
}
