package emailcomponents

type EmailButtonAlignment struct {
	value string
}

func (e *EmailButtonAlignment) String() string {
	return e.value
}

var (
	LeftEmailButtonAlign   = EmailButtonAlignment{value: "left"}
	CenterEmailButtonAlign = EmailButtonAlignment{value: "center"}
	RightEmailButtonAlign  = EmailButtonAlignment{value: "right"}
)

type EmailButtonVariant struct {
	value string
}

func (e *EmailButtonVariant) String() string {
	return e.value
}

var (
	PrimaryEmailButton = EmailButtonVariant{value: "primary"}
	SuccessEmailButton = EmailButtonVariant{value: "success"}
	WarnEmailButton    = EmailButtonVariant{value: "warn"}
	ErrorEmailButton   = EmailButtonVariant{value: "error"}
)
