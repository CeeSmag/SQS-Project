// Package web embeds HTML templates and self-hosted static assets (fonts, CSS,
// JavaScript, and original/official SVG & PNG artwork) directly into the
// compiled binary so the application remains stateless with zero runtime disk
// dependencies.
package web

import "embed"

// Assets exposes all embedded templates and static files.
//
//go:embed templates/*.html static/css/*.css static/js/*.js static/img/*.svg static/img/*.png static/fonts/*.woff2
var Assets embed.FS
