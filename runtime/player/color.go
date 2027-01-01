package player

const colorShaderSource = `//kage:unit pixels
package main

func shiftHue(rgb vec3, shift float) vec3 {
	peak := max(rgb.r, max(rgb.g, rgb.b))
	spread := peak - min(rgb.r, min(rgb.g, rgb.b))
	hue := 0.0
	saturation := spread / max(peak, 0.00001)
	if peak < 0.055 {
		peak = 0.055
		saturation = 1.0
	} else if saturation < 0.09 {
		saturation = 0.09
	} else if peak == rgb.r {
		hue = (rgb.g - rgb.b) / spread
	} else if peak == rgb.g {
		hue = (rgb.b - rgb.r) / spread + 2.0
	} else {
		hue = (rgb.r - rgb.g) / spread + 4.0
	}
	phase := fract(vec3(hue / 6.0 + shift) + vec3(0.0, 2.0/3.0, 1.0/3.0))
	wheel := clamp(abs(phase*6.0-3.0)-1.0, 0.0, 1.0)
	return peak * mix(vec3(1.0), wheel, saturation)
}

func Fragment(dst vec4, src vec2, effects vec4) vec4 {
	base := floor(src - 0.5) + 0.5
	rate := src - base
	upper := mix(imageSrc0At(base), imageSrc0At(base+vec2(1,0)), rate.x)
	lower := mix(imageSrc0At(base+vec2(0,1)), imageSrc0At(base+vec2(1,1)), rate.x)
	pixel := mix(upper, lower, rate.y)
	rgb := pixel.rgb / max(pixel.a, 0.00001)
	if effects.r != 0.0 {
		rgb = shiftHue(rgb, effects.r)
	}
	rgb = clamp(rgb+effects.g, 0.0, 1.0)
	return vec4(rgb, 1.0) * (pixel.a * effects.a)
}
`
