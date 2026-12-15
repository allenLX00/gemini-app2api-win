package main

import "testing"

func TestLayout(t *testing.T) {
	for _, w := range []int{600, 640, 760, 900, 1200, 1800} {
		p, c := layout(w)
		seen := map[int]bool{}
		for i, a := range p {
			r := a.rect
			if seen[a.id] || r.x < 0 || r.y < 0 || r.x+r.w > w || r.y+r.h > fullHeight || r.w <= 0 || r.h <= 0 {
				t.Fatalf("width %d bad placement %+v", w, a)
			}
			seen[a.id] = true
			if a.card {
				inside := false
				for _, b := range c {
					if r.x >= b.x && r.y >= b.y && r.x+r.w <= b.x+b.w && r.y+r.h <= b.y+b.h {
						inside = true
					}
				}
				if !inside {
					t.Fatalf("outside card: %+v", a)
				}
			}
			for _, b := range p[:i] {
				s := b.rect
				if r.x < s.x+s.w && s.x < r.x+r.w && r.y < s.y+s.h && s.y < r.y+r.h {
					t.Fatalf("overlap %d %d", a.id, b.id)
				}
			}
		}
		for _, id := range []int{101, 103, 104, 105, 106, 107, 108, 109, 110, 111, idAddress, idStatus, idDetail, idFeedback, idTheme, idNetworkMode, idNetworkAddress, idNetworkProbe, idNetworkApply, idOAuthLog} {
			if !seen[id] {
				t.Fatal("missing", id)
			}
		}
	}
}
func TestScaleAndScroll(t *testing.T) {
	for _, d := range []int{96, 120, 144, 192, 240} {
		if scaled(96, d) != d {
			t.Fatal(d)
		}
	}
	if clampScroll(-5, 400) != 0 || clampScroll(9999, 400) != fullHeight-400 || maxScroll(fullHeight+1) != 0 {
		t.Fatal("scroll bounds")
	}
}

func TestCompactAgentPanel(t *testing.T) {
	p, c := layout(760)
	if len(p) > 46 || fullHeight >= 1400 || len(c) != 5 || c[4].h > 280 {
		t.Fatalf("agent list grew: %d %+v", len(p), c)
	}
	for _, id := range []int{idAgentSelect, idAgentState, idAgentCopy, idAgentInstall, idAgentRestore, idAddon, idModelSelect, idTestModel, idOpenCodeAPI} {
		n := 0
		for _, s := range p {
			if s.id == id {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("control %d count %d", id, n)
		}
	}
}
