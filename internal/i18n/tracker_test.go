package i18n_test

import (
	"reflect"
	"testing"

	"github.com/okan-ceng/faculty-pcb-showcase/internal/i18n"
)

// TestTrackerText_Complete makes sure every tracker label exists in both
// languages and that both languages name the same roles.
func TestTrackerText_Complete(t *testing.T) {
	t.Parallel()

	tr := reflect.ValueOf(i18n.Get(i18n.LangTR).Tracker)
	en := reflect.ValueOf(i18n.Get(i18n.LangEN).Tracker)
	typ := tr.Type()

	for i := range typ.NumField() {
		field := typ.Field(i)
		t.Run(field.Name, func(t *testing.T) {
			t.Parallel()

			for _, lv := range []struct {
				name string
				val  reflect.Value
			}{
				{name: "tr", val: tr.Field(i)},
				{name: "en", val: en.Field(i)},
			} {
				switch lv.val.Kind() {
				case reflect.String:
					if lv.val.String() == "" {
						t.Errorf("%s tracker text has empty %s", lv.name, field.Name)
					}
				case reflect.Map, reflect.Slice:
					if lv.val.Len() == 0 {
						t.Errorf("%s tracker text has empty %s", lv.name, field.Name)
					}
				}
			}

			if tr.Field(i).Kind() == reflect.Map && tr.Field(i).Len() != en.Field(i).Len() {
				t.Errorf("%s size differs: tr=%d en=%d", field.Name, tr.Field(i).Len(), en.Field(i).Len())
			}
		})
	}
}

func TestTrackerText_RoleName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		lang i18n.Lang
		code string
		want string
	}{
		{name: "turkish manager", lang: i18n.LangTR, code: "pm", want: "Proje Yöneticisi"},
		{name: "english qa", lang: i18n.LangEN, code: "qa", want: "QA Analyst"},
		{name: "unknown code falls back to itself", lang: i18n.LangEN, code: "owner", want: "owner"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Get(tt.lang).Tracker.RoleName(tt.code); got != tt.want {
				t.Errorf("RoleName(%q) = %q, want %q", tt.code, got, tt.want)
			}
		})
	}
}
