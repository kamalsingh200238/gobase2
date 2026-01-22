package toast

type ToastVariant struct {
	value string
	icon  string
}

func (v ToastVariant) String() string {
	return v.value
}

func (v ToastVariant) Icon() string {
	return v.icon
}

var (
	PrimaryToastVariant = ToastVariant{value: "primary", icon: "info-circle"}
	SuccessToastVariant = ToastVariant{value: "success", icon: "check2-circle"}
	NeutralToastVariant = ToastVariant{value: "neutral", icon: "gear"}
	WarningToastVariant = ToastVariant{value: "warning", icon: "exclamation-triangle"}
	DangerToastVariant  = ToastVariant{value: "danger", icon: "exclamation-octagon"}
)
