package domain_test

import (
	"testing"

	"github.com/confstack/terraform-provider-confstack/internal/domain"
)

func TestRedactValues(t *testing.T) {
	tests := []struct {
		name    string
		msg     string
		secrets []string
		want    string
	}{
		{"exact match", "value 'hunter2' does not match pattern", []string{"hunter2"}, "value '(sensitive)' does not match pattern"},
		{"embedded in url", "'postgres://app:s3cr3t@host/db' is not one of [...]", []string{"s3cr3t"}, "'postgres://app:(sensitive)@host/db' is not one of [...]"},
		{"overlapping secrets", "token=abcdef", []string{"abc", "abcdef"}, "token=(sensitive)"},
		{"short secret does not mangle placeholder", "got 'longsecret'", []string{"longsecret", "s"}, "got '(sensitive)'"},
		{"empty secret ignored", "nothing to hide", []string{""}, "nothing to hide"},
		{"no secrets", "msg", nil, "msg"},
		{"multiple occurrences", "a=x1 b=x1", []string{"x1"}, "a=(sensitive) b=(sensitive)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := domain.RedactValues(tt.msg, tt.secrets); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
