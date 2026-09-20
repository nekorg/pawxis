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
