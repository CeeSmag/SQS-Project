package i18n_test

import (
	"reflect"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
)

// TestAccountText_Complete makes sure every sign-in label exists in both
// languages.
func TestAccountText_Complete(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
	}{
		{name: "turkish", lang: i18n.LangTR},
		{name: "english", lang: i18n.LangEN},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			val := reflect.ValueOf(i18n.Get(tt.lang).Account)
			for i := range val.NumField() {
				if val.Field(i).String() == "" {
					t.Errorf("account text has empty %s", val.Type().Field(i).Name)
				}
			}
		})
	}
}
