package tex

import (
	"fmt"
	"unicode"
)

type arrayFormat struct {
	align      []alignment
	vertical   []int
	horizontal []int
}

func parseArrayFormat(spec string) (*arrayFormat, error) {
	f := &arrayFormat{vertical: []int{0}}
	for _, r := range spec {
		var align alignment
		switch r {
		case 'l':
			align = alignLeft
		case 'c':
			align = alignCenter
		case 'r':
			align = alignRight
		case '|':
			f.vertical[len(f.align)]++
			continue
		default:
			if unicode.IsSpace(r) {
				continue
			}
			return nil, fmt.Errorf("tex: unsupported array column %q", r)
		}
		f.align = append(f.align, align)
		f.vertical = append(f.vertical, 0)
	}
	if len(f.align) == 0 {
		return nil, fmt.Errorf("tex: array needs at least one column")
	}
	return f, nil
}

func (p *parser) arrayRowRules() int {
	count := 0
	for {
		p.skipSpace()
		pos := p.pos
		if p.peek() == '\\' && p.command() == "hline" {
			count++
			continue
		}
		p.pos = pos
		return count
	}
}

func arrayRuleBand(count int, th float32) float32 {
	return float32(count)*th + float32(max(0, count-1))*th*2
}

func (f *arrayFormat) columns(widths []float32, size, th float32) (width float32, starts, rules []float32) {
	starts = make([]float32, len(widths))
	for j, count := range f.vertical {
		for k := range count {
			rules = append(rules, width+float32(k)*3*th)
		}
		width += arrayRuleBand(count, th)
		if j < len(widths) {
			starts[j] = width + size*0.5
			width += widths[j] + size
		}
	}
	return width, starts, rules
}

func (f *arrayFormat) rowRules(i int) int {
	if i < len(f.horizontal) {
		return f.horizontal[i]
	}
	return 0
}

func (b *Box) arrayHorizontalRules(count int, midY, x, w, th float32) {
	y := midY - arrayRuleBand(count, th)/2
	for k := range count {
		b.Ops = append(b.Ops, Op{Kind: "rule", X: x, Y: y + float32(k)*3*th, W: w, H: th})
	}
}
