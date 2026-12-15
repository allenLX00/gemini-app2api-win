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
	add(idSubtitle, x, 66, w-188, 24, false, 3)
	add(idTheme, x+w-180, 64, 180, 32, false, 0)
	add(idService, in, 116, inner, 24, true, 2)
	add(idStatus, in, 148, inner, 25, true, 2)
	add(idDetail, in, 180, inner, 62, true, 0)
	add(101, in, 250, login, 36, true, 0)
	add(103, in+login+8, 250, small, 36, true, 0)
	add(108, in+login+small+16, 250, small, 36, true, 0)
	add(109, in+login+2*small+24, 250, small, 36, true, 0)
	add(idNetworkTitle, in, 324, inner, 26, true, 2)
	add(idNetworkMode, in, 358, third+12, 34, true, 0)
	add(idNetworkAddress, in+third+20, 358, inner-third-20, 34, true, 0)
	add(idNetworkProbe, in, 400, third, 34, true, 0)
	add(idNetworkApply, in+third+8, 400, third, 34, true, 0)
	add(idOAuthLog, in+2*(third+8), 400, inner-2*(third+8), 34, true, 0)
	add(idNetworkNotice, in, 440, inner, 38, true, 3)
	add(idConnect, in, 506, inner, 28, true, 2)
	add(idHint, in, 536, inner, 24, true, 3)
	add(idAddress, in, 566, inner-third-8, 34, true, 0)
	add(105, in+inner-third, 566, third, 34, true, 0)
	add(104, in, 608, inner, 36, true, 0)
	add(106, in, 652, third, 32, true, 0)
	add(107, in+third+8, 652, third, 32, true, 0)
	add(111, in+2*(third+8), 652, inner-2*(third+8), 32, true, 0)
	add(idFeedback, in, 690, inner, 32, true, 3)
	add(idAPI, in, 754, inner, 26, true, 2)
	add(idAPIAddress, in, 784, inner, 24, true, 0)
	add(idModelSelect, in, 816, inner-third-8, 34, true, 0)
	add(idTestModel, in+inner-third, 816, third, 34, true, 0)
	add(idModelResult, in, 856, inner, 48, true, 3)
	add(110, in, 910, inner-third-8, 34, true, 0)
	add(idOpenCodeAPI, in+inner-third, 910, third, 34, true, 0)
	add(idAgents, in, 988, inner, 26, true, 2)
	add(idAgentHint, in, 1018, inner, 32, true, 3)
	add(idAgentSelect, in, 1056, inner, 36, true, 0)
	add(idAgentState, in, 1100, inner, 38, true, 3)
	add(idAgentCopy, in, 1146, third, 36, true, 0)
	add(idAgentInstall, in+third+8, 1146, third, 36, true, 0)
	add(idAgentRestore, in+2*(third+8), 1146, inner-2*(third+8), 36, true, 0)
	add(idAddon, in, 1192, inner, 36, true, 0)
	add(idFooter, x, 1258, w, 42, false, 3)
	return p, []bounds{{x, 100, w, 202}, {x, 308, w, 174}, {x, 490, w, 240}, {x, 738, w, 222}, {x, 972, w, 274}}
}

const fullHeight = 1312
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
	idNetworkTitle
	idNetworkMode
	idNetworkAddress
	idNetworkProbe
	idNetworkApply
	idNetworkNotice
	idTheme
	idOAuthLog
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
