package naming

import "testing"

func TestValidateComponentInstanceName_AllowsLetterDigitUnderscore(t *testing.T) {
	for _, name := range []string{"a", "mysql", "Mysql1", "mysql_k8s", "A_b_1"} {
		if err := ValidateComponentInstanceName(name); err != nil {
			t.Fatalf("%q should be accepted: %v", name, err)
		}
	}
}

func TestValidateComponentInstanceName_RejectsHyphenAndUnsafe(t *testing.T) {
	for _, name := range []string{
		"mysql-k8s",
		"cluster-main",
		"_mysql",
		"1mysql",
		"mysql main",
		"mysql\nmain",
		"",
	} {
		if err := ValidateComponentInstanceName(name); err == nil {
			t.Fatalf("%q should be rejected", name)
		}
	}
}

func TestValidateTemplateName_AllowsKebabCase(t *testing.T) {
	for _, name := range []string{"mysql", "helm-release", "target-group"} {
		if err := ValidateTemplateName(name); err != nil {
			t.Fatalf("%q should be accepted as template name: %v", name, err)
		}
	}
}

func TestValidateProvider_AllowsHyphen(t *testing.T) {
	for _, name := range []string{"system", "dbm", "my-provider"} {
		if err := ValidateProvider(name); err != nil {
			t.Fatalf("%q should be accepted as provider: %v", name, err)
		}
	}
}
