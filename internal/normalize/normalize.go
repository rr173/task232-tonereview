// Package normalize 实现基频归一化：Hz 转半音、说话人基线估计与 z-score 标准化。
package normalize

import (
	"fmt"
	"math"
	"sort"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

// RefHz 半音转换参考频率：取 100Hz 作为 ST=0 的锚点。
const RefHz = 100.0

// HzToSemitone 将基频（Hz）转为相对参考频率的半音值。
func HzToSemitone(hz float64) float64 {
	if hz <= 0 {
		return 0
	}
	return 12.0 * math.Log2(hz/RefHz)
}

// SpeakerBaseline 说话人基频基线：半音空间的均值与标准差。
type SpeakerBaseline struct {
	SpeakerID   int64   `json:"speaker_id"`
	BatchID     int64   `json:"batch_id"`
	Name        string  `json:"name"`
	MeanST      float64 `json:"mean_st"`
	StdST       float64 `json:"std_st"`
	SampleCount int     `json:"sample_count"`
}

// Estimator 负责估计说话人基线与归一化片段轮廓。
type Estimator struct {
	st *store.Store
}

// NewEstimator 构造归一化估计器。
func NewEstimator(st *store.Store) *Estimator { return &Estimator{st: st} }

// RecomputeBaseline 依据说话人在批次内的全部可用片段重新估计基线。
// 基线 = 所有可用片段采样点半音值的均值与标准差；样本不足则拒绝更新。
func (e *Estimator) RecomputeBaseline(speakerID int64) (*SpeakerBaseline, error) {
	sp, err := e.st.GetSpeaker(speakerID)
	if err != nil {
		return nil, err
	}
	us, err := e.st.ListUtterances(sp.BatchID, speakerID)
	if err != nil {
		return nil, err
	}
	var vals []float64
	for _, u := range us {
		// 基线只纳入可用片段：噪声/排除/待校验片段的基频不可信，纳入会污染
		// 后续归一化的均值与标准差（z-score 失真）。
		if u.State != model.UtteranceUsable {
			continue
		}
		samples, err := e.st.ListF0Samples(u.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range samples {
			vals = append(vals, HzToSemitone(p.F0Hz))
		}
	}
	if len(vals) < 6 {
		return nil, fmt.Errorf("%w: need >= 6 samples for baseline, got %d", model.ErrInsufficientF0, len(vals))
	}
	mean := mean(vals)
	std := stddev(vals, mean)
	if std < 0.5 {
		std = 0.5 // 防止除零/过小标准差放大噪声
	}
	_, err = e.st.UpdateSpeakerBaseline(speakerID, mean, std, len(vals))
	if err != nil {
		return nil, err
	}
	return &SpeakerBaseline{
		SpeakerID:   sp.ID,
		BatchID:     sp.BatchID,
		Name:        sp.Name,
		MeanST:      mean,
		StdST:       std,
		SampleCount: len(vals),
	}, nil
}

// NormalizeUtterance 将片段基频点转半音并按说话人基线 z-score 化。
func (e *Estimator) NormalizeUtterance(utteranceID int64) ([]model.NormalizedPoint, error) {
	u, err := e.st.GetUtterance(utteranceID)
	if err != nil {
		return nil, err
	}
	sp, err := e.st.GetSpeaker(u.SpeakerID)
	if err != nil {
		return nil, err
	}
	if sp.SampleCount == 0 || sp.BaseStdST <= 0 {
		return nil, fmt.Errorf("%w: baseline not computed for speaker %d", model.ErrInsufficientF0, sp.ID)
	}
	samples, err := e.st.ListF0Samples(utteranceID)
	if err != nil {
		return nil, err
	}
	out := make([]model.NormalizedPoint, 0, len(samples))
	for _, p := range samples {
		stVal := HzToSemitone(p.F0Hz)
		z := (stVal - sp.BaseMeanST) / sp.BaseStdST
		out = append(out, model.NormalizedPoint{TimeMS: p.TimeMS, Semitone: stVal, ZScore: z})
	}
	return out, nil
}

// NormalizeBatch 归一化批次内全部片段，返回处理数量。
func (e *Estimator) NormalizeBatch(batchID int64) (int, error) {
	us, err := e.st.ListUtterances(batchID, 0)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, u := range us {
		if u.State != model.UtteranceUsable {
			continue
		}
		if _, err := e.NormalizeUtterance(u.ID); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// mean 计算均值。
func mean(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	sum := 0.0
	for _, x := range v {
		sum += x
	}
	return sum / float64(len(v))
}

// stddev 计算样本标准差（n-1）。
func stddev(v []float64, m float64) float64 {
	if len(v) < 2 {
		return 0
	}
	sum := 0.0
	for _, x := range v {
		d := x - m
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(v)-1))
}

// Resample 将 z-score 轮廓按时间插值为固定 N 点，供跨片段比较。
func Resample(pts []model.NormalizedPoint, n int) []float64 {
	if len(pts) == 0 || n <= 0 {
		return nil
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].TimeMS < pts[j].TimeMS })
	start := float64(pts[0].TimeMS)
	end := float64(pts[len(pts)-1].TimeMS)
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		t := start + (end-start)*float64(i)/float64(max(n-1, 1))
		out[i] = interpolate(pts, t)
	}
	return out
}

// interpolate 在有序点上线性插值指定时刻的 z-score。
func interpolate(pts []model.NormalizedPoint, t float64) float64 {
	if t <= float64(pts[0].TimeMS) {
		return pts[0].ZScore
	}
	for i := 1; i < len(pts); i++ {
		if t <= float64(pts[i].TimeMS) {
			t0 := float64(pts[i-1].TimeMS)
			t1 := float64(pts[i].TimeMS)
			if t1 == t0 {
				return pts[i].ZScore
			}
			w := (t - t0) / (t1 - t0)
			return pts[i-1].ZScore*(1-w) + pts[i].ZScore*w
		}
	}
	return pts[len(pts)-1].ZScore
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
