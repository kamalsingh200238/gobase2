// Package validation contains code for validation and helper functions
package validation

import (
	"strings"
	"unicode"

	"github.com/gookit/validate"
)

func Init() {
	validate.Config(func(opt *validate.GlobalOption) {
		opt.StopOnError = false
	})
	validate.AddValidator("password", isStrongPassword)
	validate.AddGlobalMessages(validate.MS{
		"password": "{field} is not strong enough. Please ensure it meets all criteria",
	})
}

func FormatValidationErrors(rawError map[string]map[string]string) map[string]string {
	finalErrorsMap := make(map[string]string)

	for field, errs := range rawError {
		e := []string{}
		for _, singleError := range errs {
			e = append(e, singleError)
		}
		finalErrorsMap[field] = strings.Join(e, ", ")
	}

	return finalErrorsMap
}

func isStrongPassword(val any) bool {
	s, ok := val.(string)
	if !ok {
		return false
	}

	var (
		hasUpper   bool
		hasLower   bool
		hasNumber  bool
		hasSpecial bool
	)

	for _, char := range s {
		switch {
		case unicode.IsUpper(char):
			hasUpper = true
		case unicode.IsLower(char):
			hasLower = true
		case unicode.IsNumber(char):
			hasNumber = true
		case unicode.IsPunct(char) || unicode.IsSymbol(char):
			hasSpecial = true
		}
	}

	if !hasUpper || !hasLower || !hasNumber || !hasSpecial {
		return false
	}

	return true
}
