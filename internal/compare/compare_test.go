package compare

import "testing"

func TestRMSDistance(t *testing.T) {
	a := []float64{0, 0, 0}
	b := []float64{0, 0, 0}
	if d := RMSDistance(a, b); d != 0 {
		t.Errorf("identical RMS = %v, want 0", d)
	}
	c := []float64{1, 1, 1}
	if d := RMSDistance(a, c); d != 1 {
		t.Errorf("unit offset RMS = %v, want 1", d)
	}
	// 长度不同取较短
	short := []float64{1}
	if d := RMSDistance(a, short); d != 1 {
		t.Errorf("short RMS = %v, want 1", d)
	}
	// 空输入返回 MaxFloat
	if d := RMSDistance(nil, nil); d == 0 {
		t.Error("empty RMS should be MaxFloat")
	}
}

func TestOscillationCount(t *testing.T) {
	monotonic := []float64{0, 0.5, 1.0, 1.5}
	if n := oscillationCount(monotonic); n != 0 {
		t.Errorf("monotonic oscillation = %d, want 0", n)
	}
	flat := []float64{0.2, 0.2, 0.2}
	if n := oscillationCount(flat); n != 0 {
		t.Errorf("flat oscillation = %d, want 0", n)
	}
	oscillating := []float64{0, 1, -1, 1}
	if n := oscillationCount(oscillating); n != 2 {
		t.Errorf("oscillating count = %d, want 2", n)
	}
	descending := []float64{3, 2, 1}
	if n := oscillationCount(descending); n != 0 {
		t.Errorf("descending oscillation = %d, want 0", n)
	}
}

func TestMeanOf(t *testing.T) {
	contours := [][]float64{
		{0, 2},
		{2, 4},
	}
	center := MeanOf(contours)
	if len(center) != 2 || center[0] != 1 || center[1] != 3 {
		t.Errorf("MeanOf = %v, want [1 3]", center)
	}
	if MeanOf(nil) != nil {
		t.Error("MeanOf(nil) should be nil")
	}
}
