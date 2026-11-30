package maps

import (
	"testing"

	"github.com/kivutar/goro/res"
)

func TestMapLampScaleTonesDownOnlyListedMaps(t *testing.T) {
	comodo := &res.RSW{}
	comodo.Files.GND = "comodo.gnd"
	if got := mapLampScale(comodo); got != comodoLampScale || got >= 1 {
		t.Fatalf("comodo lamp scale = %v", got)
	}
	upper := &res.RSW{}
	upper.Files.GND = "data\\Comodo.GND"
	if got := mapLampScale(upper); got != comodoLampScale {
		t.Fatalf("path and case not normalised: %v", got)
	}
	for _, name := range []string{"pay_dun00.gnd", "prt_sewb1.gnd", "comodo2.gnd", ""} {
		other := &res.RSW{}
		other.Files.GND = name
		if got := mapLampScale(other); got != 1 {
			t.Fatalf("%q lamp scale = %v, want 1", name, got)
		}
	}
	if mapLampScale(nil) != 1 {
		t.Fatal("nil RSW scaled")
	}
}
