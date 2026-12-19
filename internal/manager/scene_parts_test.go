package manager

import "testing"

func TestCheckPart(t *testing.T) {
	if _, _, err := checkPart(10, 12, 100); err == nil {
		t.Error("a 2 second part should be refused")
	}
	if _, _, err := checkPart(10, 150, 100); err == nil {
		t.Error("a part past the end should be refused")
	}
	a, b, err := checkPart(-3, 100.5, 100)
	if err != nil || a != 0 || b != 100 {
		t.Errorf("got %v %v %v, want 0 100 nil", a, b, err)
	}
	if clock(3725) != "1:02:05" || clock(65) != "1:05" {
		t.Error("clock")
	}
}
