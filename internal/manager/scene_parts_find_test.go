package manager

import "testing"

// two looks, A then B, each with camera cuts; a black, silent break at 300
func TestPickParts(t *testing.T) {
	var frames []findFrame
	look := func(t float64, k int) findFrame {
		f := findFrame{t: t, luma: 0.5}
		f.hist[k] = 0.7
		f.hist[k+1] = 0.3
		return f
	}
	for s := 0.0; s < 600; s += 4 {
		switch {
		case s >= 300 && s < 302:
			frames = append(frames, findFrame{t: s, luma: 0.01, black: true})
		case s < 300:
			frames = append(frames, look(s, 2+int(s/4)%2)) // cuts between two angles
		default:
			frames = append(frames, look(s, 20+int(s/4)%2))
		}
	}
	got := pickParts(frames, [][2]float64{{300, 302}}, 600)
	if len(got) != 2 {
		t.Fatalf("got %d parts: %+v", len(got), got)
	}
	if got[0].Start != 0 || got[0].End != 300 || got[1].Start != 304 && got[1].Start != 302 || got[1].End != 600 {
		t.Fatalf("parts %+v", got)
	}

	// one look all the way: one part
	frames = nil
	for s := 0.0; s < 600; s += 4 {
		frames = append(frames, look(s, 5+int(s/4)%2))
	}
	if got := pickParts(frames, nil, 600); len(got) != 1 {
		t.Fatalf("one scene split into %d", len(got))
	}
}
