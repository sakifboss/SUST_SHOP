// Package validate holds shared input validation: struct tags (go-playground/validator)
// mapped to machine error codes, BD phone normalization, districts and slugs.
package validate

import (
	"errors"
	"reflect"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
)

var (
	once sync.Once
	v    *validator.Validate
)

func instance() *validator.Validate {
	once.Do(func() {
		v = validator.New(validator.WithRequiredStructEnabled())
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				return ""
			}
			if name == "" {
				return f.Name
			}
			return name
		})
		_ = v.RegisterValidation("bdphone", func(fl validator.FieldLevel) bool {
			_, ok := NormalizeBDPhone(fl.Field().String())
			return ok
		})
		_ = v.RegisterValidation("slug", func(fl validator.FieldLevel) bool {
			return IsSlug(fl.Field().String())
		})
		_ = v.RegisterValidation("district", func(fl validator.FieldLevel) bool {
			return IsDistrict(fl.Field().String())
		})
		_ = v.RegisterValidation("notblank", func(fl validator.FieldLevel) bool {
			return strings.TrimSpace(fl.Field().String()) != ""
		})
	})
	return v
}

// Struct validates s and returns a map of JSON field name → machine code, or nil.
func Struct(s any) map[string]string {
	err := instance().Struct(s)
	if err == nil {
		return nil
	}
	var verrs validator.ValidationErrors
	if !errors.As(err, &verrs) {
		return map[string]string{"_": "invalid"}
	}
	out := make(map[string]string, len(verrs))
	for _, fe := range verrs {
		field := fieldPath(fe.Namespace())
		if _, exists := out[field]; !exists {
			out[field] = code(fe)
		}
	}
	return out
}

// fieldPath drops the struct name: "createReq.items[0].quantity" → "items[0].quantity".
func fieldPath(ns string) string {
	if _, rest, ok := strings.Cut(ns, "."); ok {
		return rest
	}
	return ns
}

func code(fe validator.FieldError) string {
	isString := fe.Kind() == reflect.String
	switch fe.Tag() {
	case "required", "required_if", "required_with", "notblank":
		return "required"
	case "min", "gte", "gt":
		if isString {
			return "too_short"
		}
		if fe.Kind() == reflect.Slice {
			return "too_few"
		}
		return "too_small"
	case "max", "lte", "lt":
		if isString {
			return "too_long"
		}
		if fe.Kind() == reflect.Slice {
			return "too_many"
		}
		return "too_large"
	case "oneof":
		return "invalid_choice"
	case "email":
		return "invalid_email"
	case "bdphone":
		return "invalid_bd_phone"
	case "slug":
		return "invalid_slug"
	case "district":
		return "invalid_district"
	case "uuid", "uuid4":
		return "invalid_uuid"
	}
	return "invalid"
}

// Merge adds entries of b into a (a wins) and returns a; nil-safe.
func Merge(a, b map[string]string) map[string]string {
	if len(b) == 0 {
		return a
	}
	if a == nil {
		a = map[string]string{}
	}
	for k, val := range b {
		if _, ok := a[k]; !ok {
			a[k] = val
		}
	}
	return a
}
