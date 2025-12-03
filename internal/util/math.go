package util

import "math"

// Round returns value rounded to the specified number of decimal places.
func Round(value float64, precision int) float64 {
	if precision < 0 {
		return value
	}
	factor := math.Pow10(precision)
	return math.Round(value*factor) / factor
}
