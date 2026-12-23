package mods

import "testing"

func TestMatches(t *testing.T) {
	if !matches("0.6.13+mc1.21.1", "<=0.6.13") || matches("0.6.14", "<=0.6.13") || !matches("0.6.2", "0.6.x") {
		t.Fatal("predicado mal evaluado")
	}
}
