package web

import (
	"math"
	"strings"
	"testing"
)

// The tests below pin the CSS Color 5 colour functions that step 4 of
// Acceptance Criterion 246 adds to the cascade resolver: the two-colour
// color-mix() in Oklab and the relative colour syntax of oklch(). The expected
// values are computed by hand, outside the resolver: an achromatic Oklab colour
// of lightness L is the sRGB grey whose linear value is L cubed, so a mix of
// white and black resolves to a grey that needs no matrix to predict, and a
// relative colour whose channels are fixed expressions of a literal origin
// equals the absolute oklch() those expressions evaluate to.

// TestColorMix_NormalisesPercentagesAndMixesPremultiplied checks every
// percentage rule of CSS Color 5 and the premultiplied interpolation.
func TestColorMix_NormalisesPercentagesAndMixesPremultiplied(t *testing.T) {
	for _, tc := range []struct {
		name, value, hex string
		alpha            float64
	}{
		// L = 0.5 → linear 0.125 → #636363.
		{"both given, summing to 100%", "color-mix(in oklab, #ffffff 50%, #000000 50%)", "#636363", 1},
		{"both omitted are 50% each", "color-mix(in oklab, #ffffff, #000000)", "#636363", 1},
		// L = 0.25 → linear 0.015625 → #222222.
		{"an omitted percentage is 100% minus the other", "color-mix(in oklab, #ffffff 25%, #000000)", "#222222", 1},
		{"the first omitted", "color-mix(in oklab, #ffffff, #000000 75%)", "#222222", 1},
		// A sum above 100% is scaled down: 80/80 is 50/50, alpha unchanged.
		{"a sum above 100% is scaled to 100%", "color-mix(in oklab, #ffffff 80%, #000000 80%)", "#636363", 1},
		// A sum below 100% scales the alpha: 30/30 is 50/50 at alpha 0.6.
		{"a sum below 100% scales the alpha", "color-mix(in oklab, #ffffff 30%, #000000 30%)", "#636363", 0.6},
		// Premultiplied: white at alpha 0.5 and opaque black, 50/50. The alpha
		// is 0.75 and L = (1 × 0.5 × 0.5) / 0.75 = 1/3 → linear 1/27 → #363636.
		// A non-premultiplied mix would give L = 0.5, #636363.
		{"premultiplied alpha", "color-mix(in oklab, rgb(255 255 255 / 0.5) 50%, #000000 50%)", "#363636", 0.75},
		// transparent adds only alpha: the colour at alpha p/100.
		{"transparent second", "color-mix(in oklab, #066fd1 40%, transparent)", "#066fd1", 0.4},
		{"transparent first", "color-mix(in oklab, transparent, #066fd1 25%)", "#066fd1", 0.25},
		// A calc() percentage, as the vendored text-opacity mixes write it.
		{"a calc() percentage", "color-mix(in oklab, #066fd1 calc(1 * 100%), transparent)", "#066fd1", 1},
	} {
		got, err := parseColour(tc.value, nil)
		if err != nil {
			t.Errorf("%s: %s: %v", tc.name, tc.value, err)
			continue
		}
		opaque := got
		opaque.a = 1
		if opaque.hex() != tc.hex || math.Abs(got.a-tc.alpha) > 1e-9 {
			t.Errorf("%s: %s resolves to %s at alpha %.4f, want %s at alpha %.4f", tc.name, tc.value, opaque.hex(), got.a, tc.hex, tc.alpha)
		}
	}
}

// TestRelativeOKLCH_EvaluatesChannelExpressions checks the channel keywords,
// min(), max(), calc() with each operator, percentages, the alpha channel, and
// nesting, each against the absolute oklch() colour it must equal.
func TestRelativeOKLCH_EvaluatesChannelExpressions(t *testing.T) {
	for _, tc := range []struct{ name, relative, absolute string }{
		{"the keywords alone reproduce the origin", "oklch(from oklch(60% 0.1 120deg) l c h)", "oklch(60% 0.1 120deg)"},
		{"calc() with -, *, +", "oklch(from oklch(60% 0.1 120deg) calc(l - 0.1) calc(c * 2) calc(h + 30))", "oklch(50% 0.2 150deg)"},
		{"calc() with / and parentheses", "oklch(from oklch(60% 0.1 120deg) calc((l + 0.2) / 2) calc(c / 2) h)", "oklch(40% 0.05 120deg)"},
		{"min() caps the lightness", "oklch(from oklch(80% 0.1 200deg) min(l, 0.47) c h)", "oklch(47% 0.1 200deg)"},
		{"max() floors the lightness", "oklch(from oklch(54.6% 0.1724 254.2deg) max(l, 0.7) calc(c * 0.84) h)", "oklch(70% 0.144816 254.2deg)"},
		{"max() of an already higher lightness", "oklch(from oklch(80% 0.1 200deg) max(l, 0.7) c h)", "oklch(80% 0.1 200deg)"},
		{"percentages: 100% L is 1, 100% C is 0.4", "oklch(from #000000 50% 50% 90deg)", "oklch(50% 0.2 90deg)"},
		{"an explicit alpha over the alpha keyword", "oklch(from oklch(60% 0.1 120deg / 0.25) l c h / calc(alpha * 2))", "oklch(60% 0.1 120deg / 0.5)"},
		{"an omitted alpha is the origin's", "oklch(from oklch(60% 0.1 120deg / 0.25) l c h)", "oklch(60% 0.1 120deg / 0.25)"},
		{"the origin is resolved by the same steps", "oklch(from light-dark(#ffffff, oklch(60% 0.1 120deg)) calc(l + 0.1) c h)", "oklch(70% 0.1 120deg)"},
		{"a lightness above 1 is clamped", "oklch(from oklch(90% 0.05 40deg) calc(l + 0.5) c h)", "oklch(100% 0.05 40deg)"},
	} {
		got, err := parseColour(tc.relative, nil)
		if err != nil {
			t.Errorf("%s: %s: %v", tc.name, tc.relative, err)
			continue
		}
		want, err := parseColour(tc.absolute, nil)
		if err != nil {
			t.Fatalf("%s: the expected %s does not parse: %v", tc.name, tc.absolute, err)
		}
		if got.hex() != want.hex() || math.Abs(got.a-want.a) > 1e-9 {
			t.Errorf("%s: %s resolves to %s, want %s (%s)", tc.name, tc.relative, got.hex(), want.hex(), tc.absolute)
		}
	}
}

// TestColourFunctions_NestAsTheVendoredBadgeTextDoes resolves the exact shape
// Tabler 1.8.0 writes for a bg-*-lt badge's text in the dark theme — a
// relative oklch() inside a light-dark() inside a two-colour color-mix() — and
// compares it with the colour computed by hand: the relative colour is
// oklch(70% 0.144816 254.2deg), and 9% white in Oklab lifts its lightness to
// 0.09 + 0.91 × 0.7 = 0.727 and scales its chroma by 0.91, to 0.13178256.
func TestColourFunctions_NestAsTheVendoredBadgeTextDoes(t *testing.T) {
	const nested = "color-mix(in oklab, #fff 9%, light-dark(oklch(from oklch(54.6% 0.1724 254.2deg) min(l, 0.47) calc(c * 0.84) h), " +
		"oklch(from oklch(54.6% 0.1724 254.2deg) max(l, 0.7) calc(c * 0.84) h)))"
	got, err := parseColour(nested, nil)
	if err != nil {
		t.Fatalf("%s: %v", nested, err)
	}
	want, err := parseColour("oklch(72.7% 0.13178256 254.2deg)", nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.hex() != want.hex() {
		t.Errorf("the nested badge text resolves to %s, want %s", got.hex(), want.hex())
	}
}

// TestColourFunctions_RefuseWhatStepFourDoesNotName proves every form outside
// step 4 fails instead of being measured.
func TestColourFunctions_RefuseWhatStepFourDoesNotName(t *testing.T) {
	for value, why := range map[string]string{
		"color-mix(in srgb, #ffffff 40%, #066fd1)":        "a colour space other than Oklab",
		"color-mix(in oklch, #ffffff 40%, #066fd1)":       "a colour space other than Oklab",
		"color-mix(in oklab, #ffffff, #066fd1, #000000)":  "more than two colours",
		"color-mix(in oklab, #ffffff 0%, #066fd1 0%)":     "percentages summing to 0%",
		"color-mix(in oklab, #ffffff 120%, #066fd1)":      "a percentage above 100%",
		"color-mix(in oklab, #ffffff -10%, #066fd1)":      "a negative percentage",
		"color-mix(in oklab, #ffffff 10% 20%, #066fd1)":   "two percentages on one side",
		"color-mix(in oklab, 40%, #066fd1)":               "a side naming no colour",
		"rgb(from #066fd1 r g b)":                         "relative syntax in rgb()",
		"oklab(from #066fd1 l a b)":                       "relative syntax in oklab()",
		"oklch(from #066fd1 round(l, 0.1) c h)":           "a function other than min(), max(), calc()",
		"oklch(from #066fd1 clamp(0, l, 1) c h)":          "a function other than min(), max(), calc()",
		"oklch(from #066fd1 l c b)":                       "a keyword that is not a channel of oklch()",
		"oklch(from #066fd1 none c h)":                    "the none keyword",
		"oklch(from #066fd1 l + 0.1 c h)":                 "an operator outside calc()",
		"oklch(from #066fd1 calc(l / 0) c h)":             "a division by zero",
		"oklch(from #066fd1 l c 10%)":                     "a percentage hue",
		"oklch(from #066fd1 1px c h)":                     "a length unit",
		"oklch(from #066fd1 l c)":                         "a missing channel",
		"oklch(from rebeccapurple l c h)":                 "an origin the resolver cannot parse",
		"color-mix(in oklab, rebeccapurple 50%, #066fd1)": "a mixed colour the resolver cannot parse",
	} {
		if got, err := parseColour(value, nil); err == nil {
			t.Errorf("%s (%s) resolved to %s instead of failing", value, why, got.hex())
		} else if strings.TrimSpace(err.Error()) == "" {
			t.Errorf("%s (%s) failed with an empty error", value, why)
		}
	}
}
