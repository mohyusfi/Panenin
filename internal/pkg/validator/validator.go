package validator

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

// Validator wraps go-playground/validator to produce Indonesian field-error maps.
type Validator struct {
	validate *validator.Validate
}

// New creates a configured Validator using json tag names for field keys.
func New() *Validator {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name := strings.SplitN(fld.Tag.Get("json"), ",", 2)[0]
		if name == "-" || name == "" {
			return fld.Name
		}
		return name
	})
	return &Validator{validate: v}
}

// Struct validates a DTO struct and returns field-level error messages if invalid.
func (v *Validator) Struct(s any) map[string]string {
	err := v.validate.Struct(s)
	if err == nil {
		return nil
	}

	var valErrs validator.ValidationErrors
	if !errors.As(err, &valErrs) {
		return map[string]string{"request": "Input tidak valid"}
	}

	out := make(map[string]string, len(valErrs))
	for _, fe := range valErrs {
		field := fe.Field()
		if _, exists := out[field]; exists {
			continue
		}
		out[field] = formatMessage(fe)
	}
	return out
}

func formatMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s wajib diisi", fe.Field())
	case "email":
		return "format email tidak valid"
	case "min":
		return fmt.Sprintf("%s minimal %s karakter", fe.Field(), fe.Param())
	case "max":
		return fmt.Sprintf("%s maksimal %s karakter", fe.Field(), fe.Param())
	case "oneof":
		opts := strings.ReplaceAll(fe.Param(), " ", ", ")
		return fmt.Sprintf("%s harus salah satu dari: %s", fe.Field(), opts)
	case "gt":
		return fmt.Sprintf("%s harus lebih besar dari %s", fe.Field(), fe.Param())
	case "gte":
		return fmt.Sprintf("%s minimal bernilai %s", fe.Field(), fe.Param())
	default:
		return fmt.Sprintf("%s tidak valid", fe.Field())
	}
}
