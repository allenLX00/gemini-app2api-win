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
	add(idHint, in, 354, inner, 24, true, 3)
	add(idAddress, in, 384, inner-third-8, 34, true, 0)
	add(105, in+inner-third, 384, third, 34, true, 0)
	add(104, in, 426, inner, 36, true, 0)
	add(106, in, 470, third, 32, true, 0)
	add(107, in+third+8, 470, third, 32, true, 0)
	add(111, in+2*(third+8), 470, inner-2*(third+8), 32, true, 0)
	add(idFeedback, in, 508, inner, 32, true, 3)
	add(idAPI, in, 572, inner, 26, true, 2)
	add(idAPIAddress, in, 602, inner, 24, true, 0)
	add(idModelSelect, in, 634, inner-third-8, 34, true, 0)
	add(idTestModel, in+inner-third, 634, third, 34, true, 0)
	add(idModelResult, in, 674, inner, 48, true, 3)
	add(110, in, 728, inner-third-8, 34, true, 0)
	add(idOpenCodeAPI, in+inner-third, 728, third, 34, true, 0)
	add(idAgents, in, 806, inner, 26, true, 2)
	add(idAgentHint, in, 836, inner, 32, true, 3)
	add(idAgentSelect, in, 874, inner, 36, true, 0)
	add(idAgentState, in, 918, inner, 38, true, 3)
	add(idAgentCopy, in, 964, third, 36, true, 0)
	add(idAgentInstall, in+third+8, 964, third, 36, true, 0)
	add(idAgentRestore, in+2*(third+8), 964, inner-2*(third+8), 36, true, 0)
	add(idAddon, in, 1010, inner, 36, true, 0)
	add(idFooter, x, 1076, w, 42, false, 3)
	return p, []bounds{{x, 100, w, 202}, {x, 308, w, 240}, {x, 556, w, 222}, {x, 790, w, 274}}
}

const fullHeight = 1130
const idAgents = 212
const idAgentHint = 213

const (
	idAPI = 214 + iota
	idAPIAddress
	idModelSelect
	idTestModel
	idModelResult
	idOpenCodeAPI
	idAgentSelect
	idAgentState
	idAgentCopy
	idAgentInstall
	idAgentRestore
	idAddon
)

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
