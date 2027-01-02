package manager

import "testing"

func TestSpreadOut(t *testing.T) {
	var list []supercutCandidate
	for i := 0; i < 9; i++ {
		list = append(list, supercutCandidate{start: float64(i * 100), end: float64(i*100 + 25)})
	}
	got := spreadOut(list, 3)
	if len(got) != 3 {
		t.Fatalf("got %d moments", len(got))
	}
	// the middle one first, then the start and the end
	if got[0].start != 400 || got[1].start != 0 || got[2].start != 800 {
		t.Fatalf("moments %+v", got)
	}
	short := list[:2]
	if got := spreadOut(short, 3); len(got) != 2 {
		t.Fatalf("a short list should be kept as it is")
	}
}
