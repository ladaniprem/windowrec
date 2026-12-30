package config

import "testing"

func TestAllIsCumulative(t *testing.T) {
	all := All()
	if len(all) != 9 {
		t.Fatalf("want 9 cfgs, got %d", len(all))
	}
	for i := 1; i < len(all); i++ {
		if all[i-1].Composite && !all[i].Composite {
			t.Errorf("%s lost composite carried from %s", all[i].Name, all[i-1].Name)
		}
		if all[i-1].Rounded && !all[i].Rounded {
			t.Errorf("%s lost rounded carried from %s", all[i].Name, all[i-1].Name)
		}
		if all[i-1].Shadow && !all[i].Shadow {
			t.Errorf("%s lost shadow carried from %s", all[i].Name, all[i-1].Name)
		}
		if all[i-1].Zoom && !all[i].Zoom {
			t.Errorf("%s lost zoom carried from %s", all[i].Name, all[i-1].Name)
		}
		if all[i-1].Cursor && !all[i].Cursor {
			t.Errorf("%s lost cursor carried from %s", all[i].Name, all[i-1].Name)
		}
	}
}

func TestC8HasEveryLayer(t *testing.T) {
	c := C8()
	if !c.Composite || !c.Rounded || !c.Shadow || c.BgBlur != 0.5 ||
		!c.Zoom || !c.LayoutAnim || !c.Cursor || c.MblurN != 8 {
		t.Fatalf("C8 is incomplete: %+v", c)
	}
	if _, ok := ByName("nope"); ok {
		t.Fatal("unknown name must not resolve")
	}
}
