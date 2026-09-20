package vaxis

import "testing"

func TestAppendPlacementEmitsTheOptionalKeysOnlyWhenSet(t *testing.T) {
	tests := map[string]struct {
		key  placementKey
		want string
	}{
		"plain": {
			placementKey{col: 3, row: 4},
			"\x1B_Ga=p,i=9,p=196612,C=1,q=2\x1B\\",
		},
		"x only": {
			placementKey{col: 3, row: 4, xOff: 5},
			"\x1B_Ga=p,i=9,p=196612,C=1,q=2,X=5\x1B\\",
		},
		"y only": {
			placementKey{col: 3, row: 4, yOff: 6},
			"\x1B_Ga=p,i=9,p=196612,C=1,q=2,Y=6\x1B\\",
		},
		"both": {
			placementKey{col: 3, row: 4, xOff: 5, yOff: 6},
			"\x1B_Ga=p,i=9,p=196612,C=1,q=2,X=5,Y=6\x1B\\",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := string(appendPlacement(nil, 9, tc.key)); got != tc.want {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestAppendDeletePlacement(t *testing.T) {
	want := "\x1B_Ga=d,d=i,i=9,p=196612,q=2\x1B\\"
	if got := string(appendDeletePlacement(nil, 9, placementKey{col: 3, row: 4})); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestAppendPlacementCarriesTheZIndex(t *testing.T) {
	got := string(appendPlacement(nil, 9, placementKey{col: 3, row: 4, z: -1}))
	want := "\x1B_Ga=p,i=9,p=196612,C=1,q=2,z=-1\x1B\\"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestZIndexIsPartOfThePlacementKey(t *testing.T) {
	// The frame diff skips a placement whose key is already placed. If z were
	// not in the key, moving an image under the text would be a no-op on the
	// wire and the image would stay on top.
	over := placementKey{col: 1, row: 2, id: 3, w: 4, h: 5}
	under := over
	under.z = -1
	if over == under {
		t.Fatal("two placements differing only in z compare equal")
	}
	seen := map[placementKey]bool{over: true}
	if seen[under] {
		t.Error("a z change does not miss the placement map, so it never reaches the terminal")
	}
}

func TestZIndexSurvivesFromTheImageToTheKey(t *testing.T) {
	k := &KittyImage{id: 3}
	k.SetZIndex(-1)
	if k.z != -1 {
		t.Fatalf("z = %d, want -1", k.z)
	}
	// Two placements of the same image at the same cell differ by z alone,
	// which is the case Draw has to carry through.
	if got := string(appendPlacement(nil, k.id, placementKey{id: k.id, z: k.z})); !contains(got, ",z=-1") {
		t.Errorf("placement %q lost the z index", got)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
