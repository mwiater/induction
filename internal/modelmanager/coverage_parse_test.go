package modelmanager

import "testing"

func TestParseByteSizeUnitsAndErrors(t *testing.T) {
	tests := []struct {
		input string
		want  int64
		err   bool
	}{
		{"", 0, false}, {"1 KB", 1000, false}, {"2MiB", 2 << 20, false}, {"3.5 GB", 3500000000, false}, {"4B", 4, false},
		{"10", 0, true}, {"-1 MB", 0, true}, {"not-a-size", 0, true},
	}
	for _, test := range tests {
		got, err := ParseByteSize(test.input)
		if (err != nil) != test.err || got != test.want {
			t.Errorf("ParseByteSize(%q) = %d, %v; want %d, error=%v", test.input, got, err, test.want, test.err)
		}
	}
}

func TestEstimateFitClassifications(t *testing.T) {
	if got := EstimateFit(0, 100, 0, 0).Classification; got != FitUnknown {
		t.Fatalf("zero artifact = %q", got)
	}
	if got := EstimateFit(70, 100, 0, 0).Classification; got != FitLikely {
		t.Fatalf("likely fit = %q", got)
	}
	if got := EstimateFit(95, 100, 0, 0).Classification; got != FitMarginal {
		t.Fatalf("marginal fit = %q", got)
	}
	if got := EstimateFit(101, 100, 0, 0).Classification; got != FitTooLarge {
		t.Fatalf("too large fit = %q", got)
	}
	if got := EstimateFit(40, 0, 60, .1); got.Classification != FitLikely || got.AvailableVRAMBytes != 60 {
		t.Fatalf("VRAM fit = %#v", got)
	}
}
