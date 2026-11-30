package format

import (
	"strconv"
	"strings"
)

func Ratio(value float64) string {
	number := strconv.FormatFloat(value, 'f', 2, 64)
	return strings.TrimRight(strings.TrimRight(number, "0"), ".") + ":1"
}
