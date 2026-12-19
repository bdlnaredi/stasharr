package models

import "testing"

func TestScenePart(t *testing.T) {
	s := Scene{ID: 7, OSHash: "0123456789abcdef"}
	if s.IsPart() {
		t.Fatal("a scene with no part is the whole file")
	}
	if got := s.GetHash(HashAlgorithmOshash); got != "0123456789abcdef" {
		t.Fatalf("whole scene hash %q", got)
	}

	start, end := 60.0, 300.0
	s.PartStart, s.PartEnd = &start, &end
	if !s.IsPart() {
		t.Fatal("expected a part")
	}
	a, l, ok := s.PartWindow()
	if !ok || a != 60 || l != 240 {
		t.Fatalf("window %v %v %v", a, l, ok)
	}
	// parts get their own generated file names
	if got := s.GetHash(HashAlgorithmOshash); got != "0123456789abcdef-p7" {
		t.Fatalf("part hash %q", got)
	}

	bad := 30.0
	s.PartEnd = &bad
	if s.IsPart() {
		t.Fatal("an end before the start is not a part")
	}
}
