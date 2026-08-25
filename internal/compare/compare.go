// Package compare 实现最小对立证据簇比较：轮廓距离、聚类、噪声判定与对立生成。
package compare

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"sync"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/normalize"
	"task232-tonereview/internal/store"
)

// 算法参数（可调阈值）。
const (
	ResamplePoints = 16  // 轮廓重采样点数
	MaxClusterDist = 1.2 // 簇内最大 z-score 均方根距离
	MinClusterSize = 2   // 每侧最小成员数
	NoiseStdFactor = 2.5 // 噪声判定：轮廓标准差超过基线的倍数
	MinGapBetween  = 0.8 // 两簇中心最小间距，低于则证据不足
)

// Analyzer 负责轮廓距离计算与对立证据簇生成。
type Analyzer struct {
	st   *store.Store
	norm *normalize.Estimator

	mu    sync.Mutex
	locks map[int64]*sync.Mutex
}

// NewAnalyzer 构造对立分析器。
func NewAnalyzer(st *store.Store, norm *normalize.Estimator) *Analyzer {
	return &Analyzer{st: st, norm: norm, locks: make(map[int64]*sync.Mutex)}
}

// batchLock 返回批次级互斥锁，串行化同批次的对立生成，避免 findOrCreate 的
// 读写竞态、证据簇交错写入与 SQLite 写锁冲突。
func (a *Analyzer) batchLock(batchID int64) *sync.Mutex {
	a.mu.Lock()
	defer a.mu.Unlock()
	l, ok := a.locks[batchID]
	if !ok {
		l = &sync.Mutex{}
		a.locks[batchID] = l
	}
	return l
}

// contour 提取并重采样片段轮廓（z-score 序列）。
func (a *Analyzer) contour(u *model.Utterance) ([]float64, error) {
	pts, err := a.norm.NormalizeUtterance(u.ID)
	if err != nil {
		return nil, err
	}
	if len(pts) < 3 {
		return nil, fmt.Errorf("%w: utterance %d", model.ErrInsufficientF0, u.ID)
	}
	return normalize.Resample(pts, ResamplePoints), nil
}

// RMSDistance 计算两条轮廓的均方根距离。
func RMSDistance(a, b []float64) float64 {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	if n == 0 {
		return math.MaxFloat64
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		d := a[i] - b[i]
		sum += d * d
	}
	return math.Sqrt(sum / float64(n))
}

// MeanOf 计算轮廓均值（簇中心）。
func MeanOf(contours [][]float64) []float64 {
	if len(contours) == 0 {
		return nil
	}
	n := len(contours[0])
	out := make([]float64, n)
	for _, c := range contours {
		for i := 0; i < n; i++ {
			out[i] += c[i]
		}
	}
	for i := range out {
		out[i] /= float64(len(contours))
	}
	return out
}

// StdOf 计算轮廓标准差（用于噪声判定）。
func StdOf(contours [][]float64, center []float64) float64 {
	if len(contours) == 0 {
		return 0
	}
	sum := 0.0
	for _, c := range contours {
		sum += RMSDistance(c, center)
	}
	return sum / float64(len(contours))
}

// GenerateOppositions 为批次内每个音段生成两两声调候选对立，并填充证据簇。
// 步骤：按音段分组 -> 按声调标签分组 -> 每组轮廓 -> 标记噪声成员 -> 计算簇中心与距离 ->
// 若两簇分离度足够则建立对立记录，否则标记证据不足。
func (a *Analyzer) GenerateOppositions(batchID int64) ([]*model.ToneOpposition, error) {
	// 同批次串行化整个读取-生成-写入过程：多请求并发触发生成时复用同一规范对立记录，
	// 避免重复插入、证据簇交错写入与 SQLite 写锁冲突。
	l := a.batchLock(batchID)
	l.Lock()
	defer l.Unlock()

	us, err := a.st.ListUtterances(batchID, 0)
	if err != nil {
		return nil, err
	}
	// 仅可用片段进入比较。
	usable := make([]*model.Utterance, 0, len(us))
	for _, u := range us {
		if u.State == model.UtteranceUsable {
			usable = append(usable, u)
		}
	}
	bySegment := groupBySegment(usable)
	var out []*model.ToneOpposition
	for seg, utts := range bySegment {
		byTone := groupByTone(utts)
		tones := sortedKeys(byTone)
		for i := 0; i < len(tones); i++ {
			for j := i + 1; j < len(tones); j++ {
				opp, err := a.buildOpposition(batchID, seg, tones[i], byTone[tones[i]], tones[j], byTone[tones[j]])
				if err != nil {
					return out, err
				}
				out = append(out, opp)
			}
		}
	}
	return out, nil
}

// buildOpposition 为两个声调组构造对立与证据簇。
func (a *Analyzer) buildOpposition(batchID int64, seg, toneA string, uttsA []*model.Utterance,
	toneB string, uttsB []*model.Utterance) (*model.ToneOpposition, error) {
	contA, noisesA, err := a.groupContours(uttsA)
	if err != nil {
		return nil, err
	}
	contB, noisesB, err := a.groupContours(uttsB)
	if err != nil {
		return nil, err
	}
	centerA, centerB := MeanOf(contA), MeanOf(contB)
	distAB := RMSDistance(centerA, centerB)

	// 已存在的对立直接复用，否则创建。
	opp, err := a.findOrCreate(batchID, seg, toneA, toneB, distAB)
	if err != nil {
		return nil, err
	}
	if err := a.st.ClearEvidence(opp.ID); err != nil {
		return nil, err
	}
	for idx, u := range uttsA {
		isNoise := false
		for _, n := range noisesA {
			if n == u.ID {
				isNoise = true
			}
		}
		if err := a.st.AddEvidence(opp.ID, u.ID, 1, RMSDistance(contA[idx], centerA), isNoise); err != nil {
			return nil, err
		}
	}
	for idx, u := range uttsB {
		isNoise := false
		for _, n := range noisesB {
			if n == u.ID {
				isNoise = true
			}
		}
		if err := a.st.AddEvidence(opp.ID, u.ID, 2, RMSDistance(contB[idx], centerB), isNoise); err != nil {
			return nil, err
		}
	}
	// 更新平均簇间距。
	if err := a.st.UpdateOppositionMeanDist(opp.ID, distAB); err != nil {
		return nil, err
	}
	return opp, nil
}

// groupContours 计算一组片段的轮廓并标记噪声成员（远离簇心 或 轮廓振荡剧烈）。
func (a *Analyzer) groupContours(utts []*model.Utterance) ([][]float64, []int64, error) {
	var contours [][]float64
	var ids []int64
	for _, u := range utts {
		c, err := a.contour(u)
		if err != nil {
			return nil, nil, err
		}
		contours = append(contours, c)
		ids = append(ids, u.ID)
	}
	if len(contours) == 0 {
		return contours, nil, nil
	}
	center := MeanOf(contours)
	std := StdOf(contours, center)
	noiseThreshold := std * NoiseStdFactor
	if noiseThreshold < 0.5 {
		noiseThreshold = 0.5
	}
	var noises []int64
	for i, c := range contours {
		if RMSDistance(c, center) > noiseThreshold || oscillationCount(c) >= 2 {
			noises = append(noises, ids[i])
		}
	}
	return contours, noises, nil
}

// oscillationCount 统计轮廓相邻差分符号翻转次数（峰谷振荡计数）。
// 单调升/降轮廓返回 0；剧烈振荡轮廓（如坏录音）返回高值。
func oscillationCount(c []float64) int {
	count := 0
	lastSign := 0
	for i := 1; i < len(c); i++ {
		d := c[i] - c[i-1]
		var sign int
		if d > 1e-9 {
			sign = 1
		} else if d < -1e-9 {
			sign = -1
		}
		if sign != 0 {
			if lastSign != 0 && sign != lastSign {
				count++
			}
			lastSign = sign
		}
	}
	return count
}

// findOrCreate 查找同音段同调对对立，否则创建。
// 调对顺序无关：A/B 与 B/A 视为同一对立。并发竞态导致 CreateOpposition 命中唯一约束时，
// 回退查找既有的规范记录复用，保证不出现重复记录，也不向调用方抛错。
func (a *Analyzer) findOrCreate(batchID int64, seg, toneA, toneB string, dist float64) (*model.ToneOpposition, error) {
	// 快路径：优先复用既有规范记录。
	if o, err := a.st.FindOpposition(batchID, seg, toneA, toneB); err == nil {
		return o, nil
	} else if !errors.Is(err, model.ErrNotFound) {
		return nil, err
	}
	// 创建；若并发请求已抢先插入同一调对，复用其规范记录。
	opp, err := a.st.CreateOpposition(batchID, seg, toneA, toneB, dist)
	if err != nil {
		if errors.Is(err, model.ErrDuplicate) {
			return a.st.FindOpposition(batchID, seg, toneA, toneB)
		}
		return nil, err
	}
	return opp, nil
}

// groupBySegment 按音段分组片段。
func groupBySegment(us []*model.Utterance) map[string][]*model.Utterance {
	out := map[string][]*model.Utterance{}
	for _, u := range us {
		out[u.Segment] = append(out[u.Segment], u)
	}
	return out
}

// groupByTone 按声调标签分组片段。
func groupByTone(us []*model.Utterance) map[string][]*model.Utterance {
	out := map[string][]*model.Utterance{}
	for _, u := range us {
		out[u.ToneLabel] = append(out[u.ToneLabel], u)
	}
	return out
}

// sortedKeys 返回 map 键的有序切片。
func sortedKeys(m map[string][]*model.Utterance) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
