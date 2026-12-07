// Package vers reads version numbers as ZFlashKit, ZFlashCli and ZFlashCore
// carry them: numbers between dots, as "0.2.1". The first two are the line
// of a version, and what is of the same line is made for each other.
package vers

import (
	"strconv"
	"strings"
)

// numbers returns the numbers of a version. What follows a number without a
// dot, as the "-rc1" of "0.2.0-rc1", ends the version there.
func numbers(version string) []int {
	var out []int
	for _, part := range strings.Split(strings.TrimPrefix(version, "v"), ".") {
		digits := part
		for i, r := range part {
			if r < '0' || r > '9' {
				digits = part[:i]
				break
			}
		}
		n, err := strconv.Atoi(digits)
		if err != nil {
			break
		}
		out = append(out, n)
		if digits != part {
			break
		}
	}
	return out
}

// Pair returns the first two numbers of a version. It reports false for a
// version that has not two.
func Pair(version string) (major, minor int, ok bool) {
	n := numbers(version)
	if len(n) < 2 {
		return 0, 0, false
	}
	return n[0], n[1], true
}

// Line is the first two numbers of a version, as "0.2" of "0.2.1", or ""
// for a version that has not two.
func Line(version string) string {
	major, minor, ok := Pair(version)
	if !ok {
		return ""
	}
	return strconv.Itoa(major) + "." + strconv.Itoa(minor)
}

// Compare tells two versions apart by their numbers: negative when a is the
// older, positive when it is the newer, zero when they are the same. A
// number that is not there counts as zero.
func Compare(a, b string) int {
	x, y := numbers(a), numbers(b)
	for i := 0; i < len(x) || i < len(y); i++ {
		var p, q int
		if i < len(x) {
			p = x[i]
		}
		if i < len(y) {
			q = y[i]
		}
		if p != q {
			return p - q
		}
	}
	return 0
}
