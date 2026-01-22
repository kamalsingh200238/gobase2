package emailcomponents

type TableAlignment struct {
	value string
}

func (e *TableAlignment) String() string {
	return e.value
}

var (
	LeftTableAlign   = TableAlignment{value: "left"}
	CenterTableAlign = TableAlignment{value: "center"}
	RightTableAlign  = TableAlignment{value: "right"}
)
