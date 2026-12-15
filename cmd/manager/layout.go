package main

// Logical pixels (DIPs). A single scrolling column keeps the primary action
// first and preserves a useful layout on small and high-DPI displays.
type bounds struct{ x, y, w, h int }
type placement struct {
	id   int
	rect bounds
	card bool
	font int // 0 body, 1 title, 2 section, 3 caption
}

const (
	minWidth   = 600
	idTitle    = 201
	idSubtitle = 202
	idService  = 203
	idStatus   = 204
	idDetail   = 205
	idConnect  = 206
	idHint     = 207
	idAddress  = 208
	idMore     = 209
	idFeedback = 210
	idFooter   = 211
)

func layout(width int) ([]placement, []bounds) {
	if width < minWidth {
		width = minWidth
	}
	w := width - 48
	if w > 880 {
		w = 880
	}
	x := (width - w) / 2
	in := x + 20
	inner := w - 40
	third := (inner - 16) / 3
	small := (inner - 24) / 5
	login := inner - 3*small - 24
	var p []placement
	add := func(id, x, y, w, h int, card bool, font int) {
		p = append(p, placement{id, bounds{x, y, w, h}, card, font})
	}
	add(idTitle, x, 20, w, 42, false, 1)
	add(idSubtitle, x, 66, w, 24, false, 3)
	add(idService, in, 116, inner, 24, true, 2)
	add(idStatus, in, 148, inner, 25, true, 2)
	add(idDetail, in, 180, inner, 62, true, 0)
	add(101, in, 250, login, 36, true, 0)
	add(103, in+login+8, 250, small, 36, true, 0)
	add(108, in+login+small+16, 250, small, 36, true, 0)
	add(109, in+login+2*small+24, 250, small, 36, true, 0)
	add(idConnect, in, 324, inner, 28, true, 2)
	add(idHint, in, 355, inner, 24, true, 3)
	add(idAddress, in, 387, inner-third-8, 36, true, 0)
	add(105, in+inner-third, 387, third, 36, true, 0)
	add(104, in, 433, inner, 40, true, 0)
	add(idFeedback, in, 481, inner, 34, true, 0)
	add(idMore, in, 520, inner, 26, true, 0)
	add(106, in, 548, third, 34, true, 0)
	add(107, in+third+8, 548, third, 34, true, 0)
	add(111, in+2*(third+8), 548, inner-2*(third+8), 34, true, 0)
	add(110, in, 590, inner, 34, true, 0)
	add(idAgents, in, 670, inner, 28, true, 2)
	add(idAgentHint, in, 704, inner, 36, true, 3)
	for i := range agentProfiles {
		y := 748 + i*84
		add(agentID(i, 0), in, y, inner, 22, true, 0)
		add(agentID(i, 1), in, y+27, inner-3*(88+8), 42, true, 3)
		for k := 2; k <= 4; k++ {
			add(agentID(i, k), in+inner-3*88-16+(k-2)*96, y+29, 88, 36, true, 0)
		}
	}
	add(idFooter, x, 1440, w, 42, false, 3)
	return p, []bounds{{x, 100, w, 202}, {x, 308, w, 332}, {x, 652, w, 772}}
}

const fullHeight = 1502
const idAgents = 212
const idAgentHint = 213

func agentID(i, k int) int { return 300 + i*5 + k }

func scaled(v, dpi int) int {
	if v < 0 {
		return -scaled(-v, dpi)
	}
	return (v*dpi + 48) / 96
}
func maxScroll(height int) int {
	if height >= fullHeight {
		return 0
	}
	return fullHeight - height
}
func clampScroll(v, height int) int {
	if v < 0 {
		return 0
	}
	if v > maxScroll(height) {
		return maxScroll(height)
	}
	return v
}
