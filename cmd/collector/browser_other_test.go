//go:build !windows

package main

import (
	"slices"
	"testing"
)

func TestMacWindowArgs(t *testing.T) {
	for _, test := range []struct {
		name, frame string
		want        []string
	}{
		{"menu and dock", "[0,25,1440,850]\n", []string{"--window-size=1200,818", "--window-position=120,41"}},
		{"small", "[0,28,1024,670]", []string{"--window-size=992,638", "--window-position=16,44"}},
		{"left", "[-1920,25,1920,1040]", []string{"--window-size=1200,840", "--window-position=-1560,125"}},
		{"above", "[0,-1055,1920,1040]", []string{"--window-size=1200,840", "--window-position=360,-955"}},
		{"incomplete", "[0,0,900]", nil},
		{"no display", "[0,0,0,0]", nil},
		{"unavailable", "not available", nil},
	} {
		if got := macWindowArgs([]byte(test.frame)); !slices.Equal(got, test.want) {
			t.Errorf("%s: got %q, want %q", test.name, got, test.want)
		}
	}
}
