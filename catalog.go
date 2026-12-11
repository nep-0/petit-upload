package main

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/width"
)

type catalog map[string]string

var priceSuffix = regexp.MustCompile(`[ \t]*[-‐‑–—:]?[ \t]*[0-9]+(?:\.[0-9]+)?[ \t]*[rRwW万]?(?:[ \t]*[-‐‑–—:][ \t]*(?:商店|店)[内外])?$`)
var giftBoxNumber = regexp.MustCompile(`^(?:[一二三四五六七八九]|[二三四五六七八九]?十[一二三四五六七八九]?)$`)

const seedColors = "白黄青橙橘紫红粉蓝绿黑灰褐棕金银"

var giftBoxNumerals = [...]string{"一", "二", "三", "四", "五", "六", "七", "八", "九", "十"}

const giftBoxLabel = "创想礼盒"

func catalogName(name string) string {
	return strings.Join(strings.Fields(width.Fold.String(name)), " ")
}

func (c catalog) checkOCR(raw string) (name string, suggestions []string) {
	name = catalogName(raw)
	if c[name] != "" {
		return name, nil
	}
	if fixed, options, ok := c.giftBoxOCR(name); ok {
		if fixed != "" {
			return fixed, nil
		}
		return raw, options
	}
	if len(c) == 0 || name == "" || utf8.RuneCountInString(name) > 120 {
		return raw, nil
	}
	if clean := strings.TrimRight(name, " -‐‑–—_.,，。·"); clean != name && c[clean] != "" {
		return clean, nil
	}
	if clean := strings.TrimSpace(priceSuffix.ReplaceAllString(name, "")); clean != name && c[clean] != "" {
		return clean, nil
	}
	if candidate := c.correct(name); candidate != "" {
		return raw, []string{candidate}
	}
	return raw, nil
}

func (c catalog) giftBoxOCR(name string) (fixed string, suggestions []string, ok bool) {
	prefix, suffix, found := strings.Cut(name, giftBoxLabel)
	if !found || prefix == "" || strings.IndexFunc(prefix, func(r rune) bool { return !unicode.IsLetter(r) }) >= 0 {
		return "", nil, false
	}
	base := prefix + giftBoxLabel + "·"
	suffix = strings.Trim(suffix, " ·*.•・‧∙⋅。")
	if giftBoxNumber.MatchString(suffix) {
		return base + suffix, nil, true
	}
	r, size := utf8.DecodeRuneInString(suffix)
	if size != len(suffix) {
		return "", nil, true
	}
	if r >= '1' && r <= '9' {
		return "", []string{base + giftBoxNumerals[r-'1']}, true
	}
	if unicode.IsDigit(r) || r == '零' {
		return "", nil, true
	}
	// The original six variants are known even when the icon catalog lacks them.
	for i, numeral := range giftBoxNumerals {
		candidate := base + numeral
		if c[candidate] != "" || i < 3 && (prefix == "禾夏" || prefix == "塔法") {
			suggestions = append(suggestions, candidate)
		}
	}
	return "", suggestions, true
}

func (c catalog) correct(name string) string {
	runes := []rune(name)
	if len(runes) < 4 || len(runes) > 20 || strings.IndexFunc(name, func(r rune) bool { return !unicode.IsLetter(r) }) >= 0 {
		return ""
	}
	var match string
	last := len(runes) - 1
	if slices.Contains(runes[:last], runes[last]) && !strings.ContainsRune(seedColors, runes[last]) {
		short := string(runes[:last])
		if c[short] != "" {
			match = short
		}
	}
	for key := range c {
		if utf8.RuneCountInString(key) != len(runes) {
			continue
		}
		difference := 0
		for i, r := range []rune(key) {
			if r != runes[i] {
				if !unicode.IsLetter(r) || strings.ContainsRune(seedColors, r) || strings.ContainsRune(seedColors, runes[i]) {
					difference = 2
					break
				}
				difference++
			}
		}
		if difference == 1 {
			if match != "" {
				return ""
			}
			match = key
		}
	}
	return match
}
