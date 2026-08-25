package normalize

import (
	"math"
	"testing"

	"task232-tonereview/internal/model"
)

func TestHzToSemitone(t *testing.T) {
	cases := []struct {
		hz   float64
		want float64
	}{
		{100.0, 0.0},   // 参考频率本身 -> 0 ST
		{200.0, 12.0},  // 两倍频 -> 12 ST（八度）
		{50.0, -12.0},  // 半频 -> -12 ST
		{0.0, 0.0},     // 非法输入安全返回 0
		{-5.0, 0.0},    // 负值安全返回 0
	}
	for _, c := range cases {
		got := HzToSemitone(c.hz)
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("HzToSemitone(%v) = %v, want %v", c.hz, got, c.want)
		}
	}
}

func TestResampleInterpolation(t *testing.T) {
	pts := []model.NormalizedPoint{
		{TimeMS: 0, Semitone: 12, ZScore: 0.0},
		{TimeMS: 100, Semitone: 13, ZScore: 1.0},
		{TimeMS: 200, Semitone: 14, ZScore: 2.0},
	}
	out := Resample(pts, 3)
	if len(out) != 3 {
		t.Fatalf("Resample len = %d, want 3", len(out))
	}
	if math.Abs(out[0]) > 1e-9 {
		t.Errorf("first point = %v, want 0", out[0])
	}
	if math.Abs(out[2]-2.0) > 1e-9 {
		t.Errorf("last point = %v, want 2", out[2])
	}
	// 中间点应是线性插值 1.0
	if math.Abs(out[1]-1.0) > 1e-9 {
		t.Errorf("mid point = %v, want 1", out[1])
	}
}

func TestResampleSinglePoint(t *testing.T) {
	pts := []model.NormalizedPoint{{TimeMS: 10, Semitone: 5, ZScore: 0.7}}
	out := Resample(pts, 4)
	if len(out) != 4 {
		t.Fatalf("len = %d, want 4", len(out))
	}
	for _, v := range out {
		if math.Abs(v-0.7) > 1e-9 {
			t.Errorf("single-point resample = %v, want 0.7", v)
		}
	}
}
