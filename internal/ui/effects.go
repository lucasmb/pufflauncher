package ui

import "github.com/hajimehoshi/ebiten/v2"

// postFX darkens the corners and adds CRT scanlines, both strengths set by the theme.
var postFXSrc = []byte(`//kage:unit pixels
package main

var Size vec2
var Vignette float
var Scanlines float
var Scale float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	c := imageSrc0At(src)
	d := distance(dst.xy/Size, vec2(0.5, 0.5))
	c.rgb *= 1 - Vignette*smoothstep(0.35, 0.85, d)
	c.rgb *= 1 - Scanlines*(0.5+0.5*cos(dst.y/Scale*3.14159265))
	return c
}
`)

// drawFX copies canvas to screen through the post-effects shader.
func (a *app) drawFX(screen, canvas *ebiten.Image) {
	op := &ebiten.DrawRectShaderOptions{}
	op.Images[0] = canvas
	op.Uniforms = map[string]any{
		"Size":      []float32{float32(a.w), float32(a.h)},
		"Vignette":  float32(a.th.Effects.Vignette),
		"Scanlines": float32(a.th.Effects.Scanlines),
		"Scale":     float32(a.scale),
	}
	screen.DrawRectShader(a.w, a.h, a.fx, op)
}
