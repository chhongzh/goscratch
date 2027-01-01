package runtime

import (
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

type valueKind uint8

const (
	numberKind valueKind = iota
	stringKind
	boolKind
)

type Value struct {
	text string
	num  float64
	kind valueKind
}

func Num(number float64) Value { return Value{num: number} }

func Str(text string) Value { return Value{text: text, kind: stringKind} }

func Bool(truth bool) Value {
	if truth {
		return Value{num: 1, kind: boolKind}
	}
	return Value{kind: boolKind}
}

func (value Value) Number() float64 {
	number := value.numeric()
	if math.IsNaN(number) {
		return 0
	}
	return number
}

func (value Value) numeric() float64 {
	if value.kind == stringKind {
		return parseNumber(trimNumeric(value.text))
	}
	return value.num
}

func trimNumeric(text string) string {
	return strings.TrimFunc(text, func(letter rune) bool {
		switch letter {
		case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
			return true
		}
		return letter >= '\u2000' && letter <= '\u200a'
	})
}

func parseNumber(text string) float64 {
	switch text {
	case "":
		return 0
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	if len(text) > 2 && text[0] == '0' {
		base := 0
		switch text[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			digits := text[2:]
			if digits[0] == '+' || digits[0] == '-' {
				return math.NaN()
			}
			if number, err := strconv.ParseUint(digits, base, 64); err == nil {
				return float64(number)
			}
			if number, ok := new(big.Int).SetString(digits, base); ok {
				result, _ := number.Float64()
				return result
			}
			return math.NaN()
		}
	}
	unsigned := text
	if text[0] == '+' || text[0] == '-' {
		unsigned = text[1:]
	}
	if unsigned == "" || (unsigned[0] != '.' && (unsigned[0] < '0' || unsigned[0] > '9')) || strings.ContainsAny(unsigned, "_xXpP") {
		return math.NaN()
	}
	if number, err := strconv.ParseFloat(text, 64); err == nil || math.IsInf(number, 0) {
		return number
	}
	return math.NaN()
}

func (value Value) String() string {
	switch value.kind {
	case stringKind:
		return value.text
	case boolKind:
		return strconv.FormatBool(value.num != 0)
	}
	number := value.num
	switch {
	case number == 0:
		return "0"
	case math.IsInf(number, 1):
		return "Infinity"
	case math.IsInf(number, -1):
		return "-Infinity"
	case math.IsNaN(number):
		return "NaN"
	case math.Abs(number) >= 1e-6 && math.Abs(number) < 1e21:
		return strconv.FormatFloat(number, 'f', -1, 64)
	default:
		text := strconv.FormatFloat(number, 'e', -1, 64)
		exponent := strings.LastIndexByte(text, 'e') + 2
		if text[exponent] == '0' {
			return text[:exponent] + text[exponent+1:]
		}
		return text
	}
}

func (value Value) Bool() bool {
	if value.kind == stringKind {
		return value.text != "" && value.text != "0" && !strings.EqualFold(value.text, "false")
	}
	return value.num != 0 && !math.IsNaN(value.num)
}

func Compare(left, right Value) int {
	leftNumber, rightNumber := left.numeric(), right.numeric()
	if math.IsNaN(leftNumber) || math.IsNaN(rightNumber) ||
		(leftNumber == 0 && left.kind == stringKind && trimNumeric(left.text) == "") ||
		(rightNumber == 0 && right.kind == stringKind && trimNumeric(right.text) == "") {
		leftText, rightText := strings.ToLower(left.String()), strings.ToLower(right.String())
		return slices.Compare(utf16.Encode([]rune(leftText)), utf16.Encode([]rune(rightText)))
	}
	switch {
	case leftNumber < rightNumber:
		return -1
	case leftNumber > rightNumber:
		return 1
	default:
		return 0
	}
}

func Mod(number, divisor float64) float64 {
	remainder := math.Mod(number, divisor)
	if remainder/divisor < 0 {
		return remainder + divisor
	}
	return remainder
}

func Round(number float64) float64 {
	if number < 0 && number >= -0.5 {
		return math.Copysign(0, -1)
	}
	lower := math.Floor(number)
	if number-lower >= 0.5 {
		return lower + 1
	}
	return lower
}

func (value Value) isIntegerInput() bool {
	if value.kind == stringKind {
		return !strings.ContainsRune(value.text, '.')
	}
	return !math.IsInf(value.num, 0) && math.Trunc(value.num) == value.num
}

func Random(first, second Value) float64 {
	low, high := first.Number(), second.Number()
	if high < low {
		low, high = high, low
	}
	if low == high {
		return low
	}
	if first.isIntegerInput() && second.isIntegerInput() {
		return low + math.Floor(rand.Float64()*(high-low+1))
	}
	return low + rand.Float64()*(high-low)
}

func Math(operator string, number float64) float64 {
	const radiansPerDegree = math.Pi / 180
	switch strings.ToLower(operator) {
	case "abs":
		return math.Abs(number)
	case "floor":
		return math.Floor(number)
	case "ceiling":
		return math.Ceil(number)
	case "sqrt":
		return math.Sqrt(number)
	case "sin":
		return math.Round(math.Sin(number*radiansPerDegree)*1e10) / 1e10
	case "cos":
		return math.Round(math.Cos(number*radiansPerDegree)*1e10) / 1e10
	case "tan":
		angle := Mod(number, 360)
		if angle == 90 {
			return math.Inf(1)
		}
		if angle == 270 {
			return math.Inf(-1)
		}
		return math.Round(math.Tan(angle*radiansPerDegree)*1e10) / 1e10
	case "asin":
		return math.Asin(number) / radiansPerDegree
	case "acos":
		return math.Acos(number) / radiansPerDegree
	case "atan":
		return math.Atan(number) / radiansPerDegree
	case "ln":
		return math.Log(number)
	case "log":
		return math.Log10(number)
	case "e ^":
		return math.Exp(number)
	case "10 ^":
		return math.Pow(10, number)
	default:
		return 0
	}
}

func Letter(index float64, text string) string {
	if !(index >= 1) || index-1 >= float64(len(text)) {
		return ""
	}
	remaining := int(index - 1)
	for _, letter := range text {
		if remaining == 0 || (remaining == 1 && letter > 0xffff) {
			if letter > 0xffff {
				return "\ufffd"
			}
			return string(letter)
		}
		remaining--
		if letter > 0xffff {
			remaining--
		}
	}
	return ""
}

func Length(text string) int {
	length := 0
	for _, letter := range text {
		length++
		if letter > 0xffff {
			length++
		}
	}
	return length
}

func Contains(text, part string) bool {
	return strings.Contains(strings.ToLower(text), strings.ToLower(part))
}
