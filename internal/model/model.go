// Package model 定义濒危语言声调证据复核台的领域实体与状态常量。
package model

import "time"

// FieldBatch 田野批次：一批野外录音词条及其证据分析的容器。
type FieldBatch struct {
	ID         int64     `json:"id"`
	Code       string    `json:"code"`   // 批次编号，如 FIELD-2026-03
	Title      string    `json:"title"`  // 批次标题
	Language   string    `json:"language"` // 目标语言/方言
	Researcher string    `json:"researcher"` // 负责人
	State      string    `json:"state"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
	ArchivedAt *time.Time `json:"archived_at,omitempty"`
}

// 田野批次状态机：整理中 -> 待复核 -> 已发布 -> 封存（终态）。
const (
	BatchCollecting    = "collecting"      // 整理中
	BatchPendingReview = "pending_review"  // 待复核
	BatchPublished     = "published"       // 已发布
	BatchArchived      = "archived"        // 封存（终态）
)

// ValidBatchTransitions 记录允许的批次状态迁移。
var ValidBatchTransitions = map[string][]string{
	BatchCollecting:    {BatchPendingReview},
	BatchPendingReview: {BatchCollecting, BatchPublished},
	BatchPublished:     {BatchPendingReview, BatchArchived},
	BatchArchived:      {},
}

// Speaker 说话人：拥有稳定的基频基线（半音空间均值与标准差），用于归一化。
type Speaker struct {
	ID          int64     `json:"id"`
	BatchID     int64     `json:"batch_id"`
	Name        string    `json:"name"`         // 说话人标识，如 SPK-A
	Sex         string    `json:"sex"`          // 性别/年龄组等条件
	BaseMeanST  float64   `json:"base_mean_st"` // 基频基线均值（半音）
	BaseStdST   float64   `json:"base_std_st"`  // 基频基线标准差（半音）
	SampleCount int       `json:"sample_count"` // 参与基线估计的采样数
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Utterance 发音片段：同一词条音段的一次录音，含说话人条件与基频轨迹。
type Utterance struct {
	ID           int64     `json:"id"`
	BatchID      int64     `json:"batch_id"`
	SpeakerID    int64     `json:"speaker_id"`
	Segment      string    `json:"segment"`     // 音段（词条），如 "ma"
	Gloss        string    `json:"gloss"`       // 词义标注
	ToneLabel    string    `json:"tone_label"`  // 标注声调，如 "T1"
	State        string    `json:"state"`
	SampleDigest string    `json:"sample_digest"` // 采样摘要（幂等键）
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// 发音片段状态机：待校验 -> 可用 / 噪声 -> 排除。
const (
	UtterancePending  = "pending"   // 待校验
	UtteranceUsable   = "usable"    // 可用（进入证据分析）
	UtteranceNoisy    = "noisy"     // 噪声（可能造成误合并）
	UtteranceExcluded = "excluded"  // 排除（终态）
)

// ValidUtteranceTransitions 记录允许的片段状态迁移。
var ValidUtteranceTransitions = map[string][]string{
	UtterancePending:  {UtteranceUsable, UtteranceNoisy, UtteranceExcluded},
	UtteranceUsable:   {UtteranceNoisy, UtteranceExcluded},
	UtteranceNoisy:    {UtteranceUsable, UtteranceExcluded},
	UtteranceExcluded: {},
}

// F0Sample 基频采样点：片段内某一时刻的基频值（Hz）。
type F0Sample struct {
	UtteranceID int64   `json:"utterance_id"`
	TimeMS      int64   `json:"time_ms"` // 相对片段起点，毫秒
	F0Hz        float64 `json:"f0_hz"`
}

// NormalizedPoint 归一化后的基频点（半音、相对说话人基线 z-score）。
type NormalizedPoint struct {
	TimeMS int64   `json:"time_ms"`
	Semitone float64 `json:"semitone"`   // 相对参考频率的半音值
	ZScore  float64 `json:"z_score"`     // 相对说话人基线的标准化值
}

// ToneOpposition 声调对立：同一音段下两个候选声调的证据簇与裁决。
type ToneOpposition struct {
	ID         int64     `json:"id"`
	BatchID    int64     `json:"batch_id"`
	Segment    string    `json:"segment"`     // 音段
	ToneA      string    `json:"tone_a"`      // 候选声调 A
	ToneB      string    `json:"tone_b"`      // 候选声调 B
	State      string    `json:"state"`
	MeanDist   float64   `json:"mean_dist"`   // 簇间平均距离
	Note       string    `json:"note,omitempty"`
	RuledBy    string    `json:"ruled_by,omitempty"`
	RuledAt    *time.Time `json:"ruled_at,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// 声调对立状态机：候选 -> 证据不足 / 确认 / 否决。
const (
	OppositionCandidate     = "candidate"     // 候选
	OppositionInsufficient  = "insufficient"  // 证据不足
	OppositionConfirmed     = "confirmed"     // 确认（对立成立）
	OppositionRejected      = "rejected"      // 否决（对立不成立）
)

// ValidOppositionTransitions 记录允许的对立状态迁移。
var ValidOppositionTransitions = map[string][]string{
	OppositionCandidate:    {OppositionInsufficient, OppositionConfirmed, OppositionRejected},
	OppositionInsufficient: {OppositionCandidate},
	OppositionConfirmed:    {OppositionCandidate},
	OppositionRejected:     {OppositionCandidate},
}

// OppositionEvidence 对立证据簇成员：某条片段归入哪一侧及到中心距离。
type OppositionEvidence struct {
	ID            int64   `json:"id"`
	OppositionID  int64   `json:"opposition_id"`
	UtteranceID   int64   `json:"utterance_id"`
	Side          int     `json:"side"`           // 1=A 侧，2=B 侧
	Distance      float64 `json:"distance"`       // 到簇中心距离
	IsNoise       bool    `json:"is_noise"`       // 是否为噪声成员
	CreatedAt     time.Time `json:"created_at"`
}

// Ruling 裁决记录：对立裁决的历史留痕。
type Ruling struct {
	ID           int64     `json:"id"`
	OppositionID int64     `json:"opposition_id"`
	Action       string    `json:"action"` // confirm / reject / insufficient
	Note         string    `json:"note,omitempty"`
	RuledBy      string    `json:"ruled_by"`
	CreatedAt    time.Time `json:"created_at"`
}

// AnalysisVersion 分析版本：批次的声调结论发布物，可冻结与替代。
type AnalysisVersion struct {
	ID          int64      `json:"id"`
	BatchID     int64      `json:"batch_id"`
	Label       string     `json:"label"`   // 版本号，如 v1
	Summary     string     `json:"summary"` // 版本说明
	State       string     `json:"state"`
	CreatedAt   time.Time  `json:"created_at"`
	FrozenAt    *time.Time `json:"frozen_at,omitempty"`
	SupersededAt *time.Time `json:"superseded_at,omitempty"`
}

// 分析版本状态机：草稿 -> 共享 -> 冻结 -> 替代。
const (
	VersionDraft      = "draft"      // 草稿
	VersionShared     = "shared"     // 共享
	VersionFrozen     = "frozen"     // 冻结（不可修改）
	VersionSuperseded = "superseded" // 替代（终态）
)

// ValidVersionTransitions 记录允许的版本状态迁移。
var ValidVersionTransitions = map[string][]string{
	VersionDraft:      {VersionShared},
	VersionShared:     {VersionFrozen},
	VersionFrozen:     {VersionSuperseded},
	VersionSuperseded: {},
}

// VersionItem 版本条目：版本冻结时刻的对立结论快照。
type VersionItem struct {
	ID           int64  `json:"id"`
	VersionID    int64  `json:"version_id"`
	OppositionID int64  `json:"opposition_id"`
	Segment      string `json:"segment"`
	ToneA        string `json:"tone_a"`
	ToneB        string `json:"tone_b"`
	Verdict      string `json:"verdict"` // confirmed / rejected / insufficient
	MeanDist     float64 `json:"mean_dist"`
}

// BatchStats 批次统计，供 /api/batches/{id}/stats 使用。
type BatchStats struct {
	BatchID         int64 `json:"batch_id"`
	SpeakerCount    int   `json:"speaker_count"`
	UtteranceCount  int   `json:"utterance_count"`
	UsableCount     int   `json:"usable_count"`
	NoisyCount      int   `json:"noisy_count"`
	ExcludedCount   int   `json:"excluded_count"`
	OppositionCount int   `json:"opposition_count"`
	ConfirmedCount  int   `json:"confirmed_count"`
	RejectedCount   int   `json:"rejected_count"`
	InsufficientCnt int   `json:"insufficient_count"`
	VersionCount    int   `json:"version_count"`
	FrozenCount     int   `json:"frozen_count"`
}
