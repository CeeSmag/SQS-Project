package web_test

import (
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ceesmag/sqs-project/web"
)

var (
	hexColor = regexp.MustCompile(`#[0-9A-Fa-f]{8}\b|#[0-9A-Fa-f]{6}\b|#[0-9A-Fa-f]{3,4}\b`)
	// alphaHex matches 4- and 8-digit hex colors, which carry translucency.
	alphaHex = regexp.MustCompile(`#[0-9A-Fa-f]{8}\b|#[0-9A-Fa-f]{4}\b`)
)

// themeEndMarker is the section header that closes the @layer theme block
// in main.css. Every color literal must appear before it.
const themeEndMarker = "Reset & base"

// TestAssets_CSSColorsLiveInThemeTokens keeps every color literal inside the
// design-token block so components can only reference semantic tokens.
func TestAssets_CSSColorsLiveInThemeTokens(t *testing.T) {
	t.Parallel()

	css, err := fs.ReadFile(web.Assets, "static/css/main.css")
	if err != nil {
		t.Fatalf("reading main.css: %v", err)
	}
	tokens, components, found := strings.Cut(string(css), themeEndMarker)
	if !found {
		t.Fatalf("main.css lacks the %q section marker", themeEndMarker)
	}
	if len(hexColor.FindAllString(tokens, -1)) == 0 {
		t.Fatal("main.css theme block defines no colors")
	}
	for _, c := range hexColor.FindAllString(components, -1) {
		t.Errorf("main.css uses color literal %s outside the theme tokens", c)
	}
}

// TestAssets_DarkTokensStayInSync checks that the explicit dark theme
// (data-theme="dark") and the system dark theme (prefers-color-scheme) declare
// the same tokens, so a manual switch and the OS setting look identical.
func TestAssets_DarkTokensStayInSync(t *testing.T) {
	t.Parallel()

	css, err := fs.ReadFile(web.Assets, "static/css/main.css")
	if err != nil {
		t.Fatalf("reading main.css: %v", err)
	}
	body := string(css)
	explicit := declarationsAfter(t, body, `:root[data-theme="dark"] {`)
	system := declarationsAfter(t, body, `:root:not([data-theme="light"]) {`)
	if len(explicit) < 10 {
		t.Fatalf("explicit dark block has only %d declarations", len(explicit))
	}
	if !slices.Equal(explicit, system) {
		t.Errorf("dark token blocks differ:\nexplicit: %v\nsystem:   %v", explicit, system)
	}
}

// declarationsAfter returns the trimmed declarations of the first rule that
// opens with selector.
func declarationsAfter(t *testing.T, css, selector string) []string {
	t.Helper()

	_, rest, found := strings.Cut(css, selector)
	if !found {
		t.Fatalf("main.css lacks rule %q", selector)
	}
	block, _, found := strings.Cut(rest, "}")
	if !found {
		t.Fatalf("rule %q is not closed", selector)
	}
	decls := make([]string, 0)
	for line := range strings.SplitSeq(block, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			decls = append(decls, line)
		}
	}
	return decls
}

// TestAssets_UseFlatColors rejects hard-coded colors in markup and scripts
// and blended or translucent color sources anywhere in the embedded assets.
func TestAssets_UseFlatColors(t *testing.T) {
	t.Parallel()

	svgEffects := []string{
		"<linearGradient", "<radialGradient", "<filter", "opacity=", "opacity:",
		"rgba(", "hsla(", "feGaussianBlur", "mix-blend-mode",
	}
	tests := []struct {
		name      string
		pattern   string
		allowed   []string // nil allows any opaque hex color
		forbidden []string
	}{
		{
			name:    "templates hard-code only the brand theme color",
			pattern: "templates/*.html",
			allowed: []string{"#2563EB"},
		},
		{
			name:    "scripts hard-code no colors",
			pattern: "static/js/*.js",
			allowed: []string{},
		},
		{
			name:      "svg art is flat and opaque",
			pattern:   "static/img/*.svg",
			forbidden: svgEffects,
		},
		{
			name:    "stylesheets use opaque colors only",
			pattern: "static/css/*.css",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			matches, err := fs.Glob(web.Assets, tt.pattern)
			if err != nil {
				t.Fatalf("glob %q: %v", tt.pattern, err)
			}
			if len(matches) == 0 {
				t.Fatalf("pattern %q matched no embedded files", tt.pattern)
			}
			for _, name := range matches {
				data, err := fs.ReadFile(web.Assets, name)
				if err != nil {
					t.Fatalf("reading %s: %v", name, err)
				}
				body := string(data)
				for _, c := range alphaHex.FindAllString(body, -1) {
					t.Errorf("%s uses translucent color %s", name, c)
				}
				if tt.allowed != nil {
					for _, c := range hexColor.FindAllString(body, -1) {
						if !slices.Contains(tt.allowed, strings.ToUpper(c)) {
							t.Errorf("%s hard-codes color %s", name, c)
						}
					}
				}
				for _, banned := range tt.forbidden {
					if strings.Contains(body, banned) {
						t.Errorf("%s contains simulated color effect %q", name, banned)
					}
				}
			}
		})
	}
}

// TestAssets_CSSHasNoSimulatedColorEffects rejects color functions and soft
// effects (smooth gradients, glows, blur, translucency) so every surface is a
// flat, solid color.
// TestAssets_NoUniversityBranding guards the CEE Tracker rename: no embedded
// template, stylesheet, script or image names the university the course
// belongs to.
func TestAssets_NoUniversityBranding(t *testing.T) {
	t.Parallel()

	err := fs.WalkDir(web.Assets, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(name, ".woff2") {
			return err
		}
		if strings.Contains(strings.ToLower(name), "okan") {
			t.Errorf("asset %s is named after the university", name)
		}
		data, err := fs.ReadFile(web.Assets, name)
		if err != nil {
			return err
		}
		if strings.Contains(strings.ToLower(string(data)), "okan") {
			t.Errorf("asset %s mentions the university", name)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking assets: %v", err)
	}
}

func TestAssets_CSSHasNoSimulatedColorEffects(t *testing.T) {
	t.Parallel()

	css, err := fs.ReadFile(web.Assets, "static/css/main.css")
	if err != nil {
		t.Fatalf("reading main.css: %v", err)
	}
	body := string(css)
	for _, banned := range []string{
		"rgb(", "rgba(", "hsl(", "hsla(", "oklch(", "color-mix(",
		"linear-gradient(", "conic-gradient(", "backdrop-filter", "opacity:", "filter:",
		"text-shadow", "mix-blend-mode",
	} {
		if strings.Contains(body, banned) {
			t.Errorf("main.css contains banned color effect %q", banned)
		}
	}
}

// TestAssets_MenuBackdropKeepsPageVisible guards a regression: an opaque
// backdrop behind the phone menu hid the whole page, which looked blank.
func TestAssets_MenuBackdropKeepsPageVisible(t *testing.T) {
	t.Parallel()

	css, err := fs.ReadFile(web.Assets, "static/css/main.css")
	if err != nil {
		t.Fatalf("reading main.css: %v", err)
	}
	_, rest, found := strings.Cut(string(css), ".mobile-menu::backdrop {")
	if !found {
		t.Fatal("main.css has no .mobile-menu::backdrop rule")
	}
	rule, _, _ := strings.Cut(rest, "}")
	if !strings.Contains(rule, "background: transparent;") {
		t.Errorf(".mobile-menu::backdrop must be transparent, got:%s", rule)
	}
}

// TestAssets_PanelColumnsCanShrink guards a regression: a column sized by its
// widest table slid under the side panel, which then covered the content.
func TestAssets_PanelColumnsCanShrink(t *testing.T) {
	t.Parallel()

	css, err := fs.ReadFile(web.Assets, "static/css/main.css")
	if err != nil {
		t.Fatalf("reading main.css: %v", err)
	}
	for _, selector := range []string{".stack {", ".form-grid {"} {
		_, rest, found := strings.Cut(string(css), "\n  "+selector)
		if !found {
			t.Fatalf("main.css has no %s rule", selector)
		}
		rule, _, _ := strings.Cut(rest, "}")
		if !strings.Contains(rule, "grid-template-columns: minmax(0, 1fr);") {
			t.Errorf("%s must let its column shrink, got:%s", selector, rule)
		}
	}
}
