package gameOfLife

import "testing"

func TestAliveBitmask(t *testing.T) {
	tests := []struct {
		name   string
		region Region
		active map[LifeCell]struct{}
		want   string
	}{
		{
			name:   "five by three region",
			region: Region{X: 10, Y: 20, Width: 5, Height: 3},
			active: map[LifeCell]struct{}{
				{X: 10, Y: 20}: {}, // index 0, first bit
				{X: 12, Y: 20}: {}, // index 2, third bit
				{X: 14, Y: 20}: {}, // index 4, first bit of the next digit
				{X: 11, Y: 21}: {}, // index 6, third bit of the next digit
				{X: 13, Y: 22}: {}, // index 13, second bit of the last digit
				{X: 9, Y: 20}:  {}, // outside the region
				{X: 10, Y: 23}: {}, // outside the region
			},
			want: "5502",
		},
		{
			name:   "single column",
			region: Region{X: 100, Y: 200, Width: 1, Height: 4},
			active: map[LifeCell]struct{}{{X: 100, Y: 200}: {}, {X: 100, Y: 202}: {}, {X: 101, Y: 200}: {}},
			want:   "5",
		},
		{
			name:   "four columns and two rows",
			region: Region{X: 0, Y: 0, Width: 4, Height: 2},
			active: map[LifeCell]struct{}{{X: 0, Y: 0}: {}, {X: 3, Y: 0}: {}, {X: 1, Y: 1}: {}},
			want:   "92",
		},
		{
			name:   "six columns",
			region: Region{X: 10, Y: 10, Width: 6, Height: 1},
			active: map[LifeCell]struct{}{{X: 10, Y: 10}: {}, {X: 12, Y: 10}: {}, {X: 14, Y: 10}: {}, {X: 15, Y: 10}: {}},
			want:   "53",
		},
		{
			name:   "empty region",
			region: Region{X: 20, Y: 30, Width: 3, Height: 2},
			active: map[LifeCell]struct{}{},
			want:   "00",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := aliveBitmask(test.active, test.region); got != test.want {
				t.Fatalf("aliveBitmask() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestFormatChangesFormat3(t *testing.T) {
	region := Region{X: 10, Y: 20, Width: 5, Height: 2}
	changes := []CellChange{
		{X: 10, Y: 20, Alive: true},  // index 0
		{X: 12, Y: 20, Alive: false}, // index 2
		{X: 12, Y: 20, Alive: true},  // same cell; last value wins
		{X: 11, Y: 21, Alive: false}, // index 6
		{X: 9, Y: 20, Alive: true},   // outside the region
		{X: 10, Y: 22, Alive: true},  // outside the region
	}

	got := formatChanges(changes, region, 3, nil)
	if got.format != 3 {
		t.Fatalf("formatChanges().format = %d, want 3", got.format)
	}

	values, ok := got.changes.([2]string)
	if !ok {
		t.Fatalf("formatChanges().changes has type %T, want [2]string", got.changes)
	}

	if want := [2]string{"540", "3"}; values != want {
		t.Fatalf("formatChanges().changes = %v, want %v", values, want)
	}
}

func TestBitsToHex(t *testing.T) {
	tests := []struct {
		name string
		bits []bool
		want string
	}{
		{name: "empty", bits: nil, want: ""},
		{name: "partial nibble", bits: []bool{true, false, true}, want: "5"},
		{name: "multiple nibbles", bits: []bool{true, true, true, true, false, true, false, false}, want: "F2"},
		{name: "trailing partial nibble", bits: []bool{false, false, false, false, true}, want: "01"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := bitsToHex(test.bits); got != test.want {
				t.Fatalf("bitsToHex(%v) = %q, want %q", test.bits, got, test.want)
			}
		})
	}
}
