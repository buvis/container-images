package controller

import "testing"

func TestCachePVCName(t *testing.T) {
	koolna := minimalKoolna()
	got := cachePVCName(koolna)
	want := "test-cache"
	if got != want {
		t.Errorf("cachePVCName: got %q, want %q", got, want)
	}
}
