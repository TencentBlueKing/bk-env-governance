package types

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
	nonstd "github.com/go-playground/validator/v10/non-standard/validators"
)

var structValidator = newStructValidator()

func newStructValidator() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name, _, _ := strings.Cut(fld.Tag.Get("json"), ",")
		if name == "" || name == "-" {
			return fld.Name
		}
		return name
	})
	_ = v.RegisterValidation("notblank", nonstd.NotBlank)
	return v
}

// ValidateStruct 校验 struct 上的 validate tag，返回首个字段错误（*PluginError）。
//
// 校验前会默认 trim 所有 string 及 []string 元素（去除首尾空格）。
// 若某字段需保留首尾空格，设置 trim:"false" 跳过。
func ValidateStruct(s any) error {
	trimStringFields(reflect.ValueOf(s))
	if err := structValidator.Struct(s); err != nil {
		var verrs validator.ValidationErrors
		if errors.As(err, &verrs) && len(verrs) > 0 {
			fe := verrs[0]
			return ErrValidation(fe.Field(), validationReason(fe))
		}
		return ErrInternal(err)
	}
	return nil
}

func trimStringFields(v reflect.Value) {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return
	}

	t := v.Type()
	for i := 0; i < v.NumField(); i++ {
		field := v.Field(i)
		sf := t.Field(i)
		if !field.CanSet() || sf.Tag.Get("trim") == "false" {
			continue
		}
		switch field.Kind() {
		case reflect.String:
			field.SetString(strings.TrimSpace(field.String()))
		case reflect.Slice:
			if field.Type().Elem().Kind() == reflect.String {
				for j := 0; j < field.Len(); j++ {
					elem := field.Index(j)
					elem.SetString(strings.TrimSpace(elem.String()))
				}
			}
		case reflect.Struct:
			trimStringFields(field)
		}
	}
}

func validationReason(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required", "notblank":
		return "cannot be empty"
	case "oneof":
		return fmt.Sprintf("must be %s", strings.Join(strings.Fields(fe.Param()), " or "))
	default:
		if fe.Param() != "" {
			return fmt.Sprintf("failed rule '%s=%s'", fe.Tag(), fe.Param())
		}
		return fmt.Sprintf("failed rule '%s'", fe.Tag())
	}
}
