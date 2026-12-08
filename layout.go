package main

import (
	"image"
	"slices"
	"strings"
	"unicode"
)

// These coordinates describe the game content area, not the desktop or window chrome.
const (
	referenceWidth  = 1568
	referenceHeight = 882
)

type item struct {
	Name       string          `json:"name"`
	Confidence float32         `json:"confidence"`
	Region     image.Rectangle `json:"-"`
}

type recognizeLine func(image.Image, image.Rectangle) (item, error)

type shopFrame struct {
	img       image.Image
	bounds    image.Rectangle
	recognize recognizeLine
}

func recognizeShop(img image.Image, recognize recognizeLine, excluded []string) ([]item, error) {
	frame := shopFrame{img, gameViewport(img), recognize}
	title, err := frame.read(25, 23, 215, 76)
	if err != nil {
		return nil, err
	}
	var items []item
	if textKey(title.Name) == "格连商店" {
		items, err = frame.readGrid()
	} else {
		items, err = frame.readPrompt()
	}
	if err != nil {
		return nil, err
	}
	kept := items[:0]
	for _, entry := range items {
		if !ignoredText(entry.Name, excluded) {
			kept = append(kept, entry)
		}
	}
	return kept, nil
}

func (f shopFrame) point(x, y int) image.Point {
	return f.bounds.Min.Add(image.Pt(
		(x*f.bounds.Dx()+referenceWidth/2)/referenceWidth,
		(y*f.bounds.Dy()+referenceHeight/2)/referenceHeight,
	))
}

func (f shopFrame) read(x0, y0, x1, y1 int) (item, error) {
	box := image.Rectangle{Min: f.point(x0, y0), Max: f.point(x1, y1)}
	text, err := f.recognize(f.img, box)
	text.Region = box
	return text, err
}

func (f shopFrame) readGrid() ([]item, error) {
	// The columns stay fixed while scrolling. Pick one shared horizontal
	// offset, then read the detected labels in visual order.
	var best []image.Point
	for _, dx := range [...]int{0, -4, 4, -8, 8, -12, 12, -16, 16, -20, 20, -24, 24} {
		var labels []image.Point
		for _, col := range [...]int{728, 924, 1120, 1316} {
			x := col + dx
			// Leave room above the edge for a complete label below the tabs.
			for edge := 178; edge <= referenceHeight-8; edge++ {
				if f.cardLabelEdge(x, edge) {
					labels = append(labels, image.Pt(x, edge))
					edge += 32 // Do not count the same price strip twice.
				}
			}
		}
		if len(labels) > len(best) {
			best = labels
		}
	}
	if len(best) == 0 {
		return nil, problem("shop title found, but no complete item labels were detected")
	}
	slices.SortFunc(best, func(a, b image.Point) int { return a.Y - b.Y })
	var items []item
	for len(best) > 0 {
		end := 1
		for end < len(best) && best[end].Y-best[0].Y <= 8 {
			end++
		}
		row := best[:end]
		slices.SortFunc(row, func(a, b image.Point) int { return a.X - b.X })
		for _, label := range row {
			name, err := f.read(label.X+20, label.Y-26, label.X+160, label.Y-1)
			if err != nil {
				return nil, err
			}
			items = append(items, name)
		}
		best = best[end:]
	}
	return items, nil
}

func (f shopFrame) cardLabelEdge(x, edge int) bool {
	// Both ends of a full label have cream above the same dark price strip.
	// The second cream sample rejects slivers of cards clipped by scrolling.
	return f.cardColor(x+14, edge-7, true) && f.cardColor(x+161, edge-7, true) &&
		f.cardColor(x+14, edge-22, true) && f.cardColor(x+161, edge-22, true) &&
		f.cardColor(x+14, edge+2, false) && f.cardColor(x+161, edge+2, false)
}

func (f shopFrame) cardColor(x, y int, cream bool) bool {
	p := f.point(x, y)
	r, g, b, _ := f.img.At(p.X, p.Y).RGBA()
	r, g, b = r>>8, g>>8, b>>8
	if cream {
		return r >= 212 && r <= 250 && g >= 209 && g <= 247 && b >= 187 && b <= 225
	}
	return r >= 48 && r <= 90 && g >= 46 && g <= 88 && b >= 41 && b <= 83 && r >= g && r-g <= 8
}

func (f shopFrame) readPrompt() ([]item, error) {
	// Look for the Buy label near its usual position. The name moves with
	// the button; crop relative to the matching anchor, not the screenshot edge.
	for _, delta := range [...]image.Point{
		{}, {Y: -14}, {Y: 14}, {X: -16}, {X: 16},
		{X: -16, Y: -14}, {X: -16, Y: 14}, {X: 16, Y: -14}, {X: 16, Y: 14},
		{Y: -28}, {Y: 28}, {X: -32}, {X: 32},
	} {
		read := func(x0, y0, x1, y1 int) (item, error) {
			return f.read(x0+delta.X, y0+delta.Y, x1+delta.X, y1+delta.Y)
		}
		label, err := read(1090, 527, 1158, 564)
		if err != nil {
			return nil, err
		}
		if textKey(label.Name) != "购买" {
			continue
		}
		name, err := read(1059, 456, 1320, 511)
		if err != nil {
			return nil, err
		}
		return []item{name}, nil
	}
	return nil, problem("neither the shop grid nor the purchase prompt was recognized")
}

// gameViewport removes centered black bars when they are present on both edges.
func gameViewport(img image.Image) image.Rectangle {
	b := img.Bounds()
	trim := func(size, span int, dark func(int, int) bool) int {
		for i := range size / 6 {
			for sample := range 9 {
				p := (sample + 1) * span / 10
				if !dark(i, p) || !dark(size-1-i, p) {
					return i
				}
			}
		}
		return 0
	}
	black := func(x, y int) bool {
		r, g, b, _ := img.At(x, y).RGBA()
		return max(r, g, b) <= 8*257
	}
	dx := trim(b.Dx(), b.Dy(), func(x, y int) bool { return black(b.Min.X+x, b.Min.Y+y) })
	b.Min.X += dx
	b.Max.X -= dx
	dy := trim(b.Dy(), b.Dx(), func(y, x int) bool { return black(b.Min.X+x, b.Min.Y+y) })
	b.Min.Y += dy
	b.Max.Y -= dy
	return b
}

func textKey(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), ""))
}

func ignoredText(name string, excluded []string) bool {
	key := textKey(name)
	switch key {
	case "格连商店", "购买", "试穿", "查看服装详情", "查看家具详情", "备忘所需", "杂货小物", "缤纷园艺", "星球建设":
		return true
	case "":
		return false
	}
	if strings.HasPrefix(key, "uid:") || strings.HasPrefix(key, "uid：") {
		return true
	}
	if strings.IndexFunc(key, func(r rune) bool { return !unicode.IsDigit(r) }) < 0 {
		return true
	}
	for _, value := range excluded {
		if key == textKey(value) {
			return true
		}
	}
	return false
}
