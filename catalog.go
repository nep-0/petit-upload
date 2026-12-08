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

type catalogMatch struct {
	names []string
	edit  bool // A character correction, not a structural interpretation.
}

var (
	priceSuffix = regexp.MustCompile(`[ \t]*[-‐‑–—:]?[ \t]*[0-9]+(?:\.[0-9]+)?[ \t]*[rRwW万]?(?:[ \t]*[-‐‑–—:][ \t]*(?:商店|店)[内外])?$`)
	seedCount   = regexp.MustCompile(`^(?:([二两三四五六七八九2-9])色(.+种子)|(.+种子)\s*[（(]([二两三四五六七八九2-9])色[)）])$`)
)

func catalogName(name string) string {
	return strings.Join(strings.Fields(width.Fold.String(name)), " ")
}

func (c catalog) resolve(raw string) catalogMatch {
	name := catalogName(raw)
	if c[name] != "" {
		return catalogMatch{names: []string{name}}
	}
	if len(c) == 0 || name == "" || utf8.RuneCountInString(name) > 120 {
		return catalogMatch{}
	}
	if clean := strings.TrimRight(name, " -‐‑–—_.,，。·"); clean != name && c[clean] != "" {
		return catalogMatch{names: []string{clean}}
	}
	if clean := strings.TrimSpace(priceSuffix.ReplaceAllString(name, "")); clean != name && c[clean] != "" {
		return catalogMatch{names: []string{clean}}
	}
	if variants := c.seedVariants(name); len(variants) != 0 {
		return catalogMatch{names: variants}
	}
	if parts := strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("/、,，;；|+", r) }); len(parts) > 1 {
		_, sharedSeed := strings.CutSuffix(strings.TrimSpace(parts[len(parts)-1]), "种子")
		for i, part := range parts {
			part = strings.TrimSpace(part)
			if c[part] == "" && sharedSeed {
				part += "种子"
			} else if sharedSeed && !strings.HasSuffix(part, "种子") && c[part+"种子"] != "" {
				part += "种子"
			}
			if c[part] == "" {
				return catalogMatch{}
			}
			parts[i] = part
		}
		return catalogMatch{names: parts}
	}
	if names, ambiguous := c.split(name); ambiguous || len(names) > 1 {
		return catalogMatch{names: names}
	}
	if candidate := c.correct(name); candidate != "" {
		return catalogMatch{names: []string{candidate}, edit: true}
	}
	return catalogMatch{}
}

const seedColors = "白黄青橙橘紫红粉蓝绿黑灰褐棕金银"

func seedColor(s string) bool {
	r, size := utf8.DecodeRuneInString(s)
	return size == len(s) && strings.ContainsRune(seedColors, r)
}

func (c catalog) seedVariants(name string) []string {
	if match := seedCount.FindStringSubmatch(name); match != nil {
		count, base := match[1], match[2]
		if base == "" {
			count, base = match[4], match[3]
		}
		r, _ := utf8.DecodeRuneInString(count)
		want := 2
		if r != '两' {
			if r < utf8.RuneSelf {
				want = int(r - '0')
			} else {
				want = strings.Index("零一二三四五六七八九", count) / len("零")
			}
		}
		var names []string
		for _, color := range seedColors {
			if variant := string(color) + base; c[variant] != "" {
				names = append(names, variant)
			}
		}
		if len(names) == want {
			return names
		}
		return nil
	}
	base, tail, ok := strings.Cut(name, "种子")
	if !ok {
		return nil
	}
	base += "种子"
	tail = strings.TrimSpace(tail)
	if body, open := strings.CutPrefix(tail, "("); open {
		var closed bool
		tail, closed = strings.CutSuffix(body, ")")
		if !closed {
			return nil
		}
	}
	colors := strings.FieldsFunc(tail, func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("/、,，", r) })
	if len(colors) < 2 {
		return nil
	}
	for i, color := range colors {
		color = strings.TrimSuffix(color, "色")
		if !seedColor(color) || c[color+base] == "" {
			return nil
		}
		colors[i] = color + base
	}
	return colors
}

// split counts full segmentations, saturating at two. Whitespace may separate
// items but is not removed inside a catalog name.
func (c catalog) split(name string) ([]string, bool) {
	type step struct{ end, ways int }
	steps := make([]step, len(name)+1)
	steps[len(name)].ways = 1
	for i := len(name) - 1; i >= 0; i-- {
		if !utf8.RuneStart(name[i]) || name[i] == ' ' {
			continue
		}
		for j := i + 1; j <= len(name); j++ {
			if j < len(name) && !utf8.RuneStart(name[j]) {
				continue
			}
			next := j
			if next < len(name) && name[next] == ' ' {
				next++
			}
			if steps[next].ways != 0 && c[name[i:j]] != "" {
				steps[i] = step{j, min(2, steps[i].ways+steps[next].ways)}
				if steps[i].ways == 2 {
					break
				}
			}
		}
	}
	if steps[0].ways != 1 {
		return nil, steps[0].ways == 2
	}
	var names []string
	for i := 0; i < len(name); {
		end := steps[i].end
		names = append(names, name[i:end])
		i = end
		if i < len(name) && name[i] == ' ' {
			i++
		}
	}
	return names, false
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

func (c catalog) checkOCR(raw string) (name, suggestion string) {
	match := c.resolve(raw)
	if len(match.names) != 1 {
		return raw, ""
	}
	if match.edit {
		return raw, match.names[0]
	}
	return match.names[0], ""
}
