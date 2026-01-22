package emailcomponents

type EmailPanelVariant struct {
	value string
}

var (
	PrimaryEmailPanel = EmailPanelVariant{value: "primary"}
	SuccessEmailPanel = EmailPanelVariant{value: "success"}
	WarningEmailPanel = EmailPanelVariant{value: "warning"}
	ErrorEmailPanel   = EmailPanelVariant{value: "error"}
)

func (v *EmailPanelVariant) String() string {
	return v.value
}
