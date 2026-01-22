// Package toast handles types and function for toast
package toast

type Toast struct {
	Heading  string
	Variant  string
	Messages []string
	Duration int
	Closable bool
}
