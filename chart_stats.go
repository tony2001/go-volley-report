package volleyreport

import (
	"image/color"
	"math"
)

// performanceColor follows volleyreport's frac2col, including its three-attempt
// special case and the 95% prop.test interval-width confidence gate.
func performanceColor(n, total, side int, low, high float64) color.RGBA {
	neutral := color.RGBA{32, 32, 32, 255}
	poor := color.RGBA{128, 0, 0, 255}
	good := color.RGBA{0, 128, 0, 255}
	if n < 0 || total <= 0 || n > total {
		return neutral
	}
	if total == 3 {
		if (n < 1 && side == 0) || (n > 2 && side < 0) {
			return poor
		}
		if n > 2 && side >= 0 {
			return good
		}
		return neutral
	}
	if total < 4 || proportionIntervalWidth(n, total) >= 0.8 {
		return neutral
	}
	rate := float64(n) / float64(total)
	if (rate < low && side == 0) || (rate > high && side < 0) {
		return poor
	}
	if rate > high && side >= 0 {
		return good
	}
	return neutral
}

// proportionIntervalWidth reproduces the two-sided 95% Wilson interval with
// continuity correction used by R's one-sample stats::prop.test(n, total).
func proportionIntervalWidth(n, total int) float64 {
	const z = 1.959963984540054
	sampleSize := float64(total)
	p := float64(n) / sampleSize
	correction := min(0.5, math.Abs(float64(n)-sampleSize*0.5)) / sampleSize
	z22n := z * z / (2 * sampleSize)
	lower, upper := 0.0, 1.0
	if pc := p - correction; pc > 0 {
		lower = (pc + z22n - z*math.Sqrt(pc*(1-pc)/sampleSize+z22n/(2*sampleSize))) / (1 + 2*z22n)
	}
	if pc := p + correction; pc < 1 {
		upper = (pc + z22n + z*math.Sqrt(pc*(1-pc)/sampleSize+z22n/(2*sampleSize))) / (1 + 2*z22n)
	}
	return min(upper, 1) - max(lower, 0)
}
