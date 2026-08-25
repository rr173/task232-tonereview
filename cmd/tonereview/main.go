// Command tonereview 是濒危语言声调证据复核台的服务入口。
// 支持 --addr :端口 --db 路径 启动长驻服务，以及 --smoke-test 自检闭环。
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"task232-tonereview/internal/httpapi"
	"task232-tonereview/internal/model"
	"task232-tonereview/internal/service"
	"task232-tonereview/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dbPath := flag.String("db", "./tonereview.db", "SQLite 数据库路径")
	smoke := flag.Bool("smoke-test", false, "运行自检闭环（创建数据→关闭重开 DB 验证持久化→退出 0）")
	flag.Parse()

	if *smoke {
		if err := runSmokeTest(); err != nil {
			log.Fatalf("smoke-test failed: %v", err)
		}
		fmt.Println("smoke-test OK")
		return
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	defer st.Close()

	svc := service.New(st)
	srv := httpapi.New(svc, *addr, *dbPath)
	log.Printf("tonereview listening on %s (db=%s)", *addr, *dbPath)
	if err := srv.Start(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

// runSmokeTest 自检闭环：
// 建批次 -> 两名说话人 -> 同一音段两条不同声调片段（含基频采样）-> 基线归一化 ->
// 生成最小对立证据簇 -> 排除噪声片段 -> 裁决对立 -> 发布并冻结版本 -> 关库重开验证持久化。
func runSmokeTest() error {
	tmp, err := os.MkdirTemp("", "tonereview-smoke-")
	if err != nil {
		return fmt.Errorf("mkdir temp: %w", err)
	}
	defer os.RemoveAll(tmp)
	dbFile := tmp + "/tonereview.db"

	// 第一轮：写入
	st, err := store.Open(dbFile)
	if err != nil {
		return fmt.Errorf("open: %w", err)
	}
	svc := service.New(st)

	batch, err := svc.Field.CreateBatch("FIELD-2026-03", "样例声调复核", "Hmong", "Dr. Lin")
	if err != nil {
		return fmt.Errorf("create batch: %w", err)
	}
	if batch.State != model.BatchCollecting {
		return fmt.Errorf("batch initial state: %s", batch.State)
	}
	spkA, err := svc.Field.CreateSpeaker(batch.ID, "SPK-A", "M30")
	if err != nil {
		return fmt.Errorf("create speaker A: %w", err)
	}
	spkB, err := svc.Field.CreateSpeaker(batch.ID, "SPK-B", "F28")
	if err != nil {
		return fmt.Errorf("create speaker B: %w", err)
	}

	// 说话人 A：音段 "ma" 的 T1（高平）与 T2（高升）片段
	samplesA := [][]model.F0Sample{
		// T1 高平：约 220Hz 平直
		{{TimeMS: 0, F0Hz: 218}, {TimeMS: 50, F0Hz: 220}, {TimeMS: 100, F0Hz: 221}, {TimeMS: 150, F0Hz: 219}},
		// T2 高升：220Hz -> 260Hz
		{{TimeMS: 0, F0Hz: 218}, {TimeMS: 50, F0Hz: 230}, {TimeMS: 100, F0Hz: 245}, {TimeMS: 150, F0Hz: 258}},
		// T1 重复（第三成员）
		{{TimeMS: 0, F0Hz: 216}, {TimeMS: 50, F0Hz: 219}, {TimeMS: 100, F0Hz: 220}, {TimeMS: 150, F0Hz: 218}},
	}
	uT1a, err := svc.Field.CreateUtterance(batch.ID, spkA.ID, "ma", "mother", "T1", samplesA[0])
	if err != nil {
		return fmt.Errorf("create utterance T1-A: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uT1a.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark T1-A usable: %w", err)
	}
	uT2a, err := svc.Field.CreateUtterance(batch.ID, spkA.ID, "ma", "hemp", "T2", samplesA[1])
	if err != nil {
		return fmt.Errorf("create utterance T2-A: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uT2a.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark T2-A usable: %w", err)
	}
	uT1b, err := svc.Field.CreateUtterance(batch.ID, spkA.ID, "ma", "mother(dup)", "T1", samplesA[2])
	if err != nil {
		return fmt.Errorf("create utterance T1-B: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uT1b.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark T1-B usable: %w", err)
	}
	// 幂等校验：相同采样摘要重复导入应失败
	if _, err := svc.Field.CreateUtterance(batch.ID, spkA.ID, "ma", "dup", "T1", samplesA[0]); err != model.ErrDuplicate {
		return fmt.Errorf("idempotent import not enforced: %v", err)
	}

	// 说话人 B：T1 与 T2（不同说话人，验证基线归一化）
	uT1c, err := svc.Field.CreateUtterance(batch.ID, spkB.ID, "ma", "mother(B)", "T1", []model.F0Sample{
		{TimeMS: 0, F0Hz: 186}, {TimeMS: 50, F0Hz: 188}, {TimeMS: 100, F0Hz: 189}, {TimeMS: 150, F0Hz: 187},
	})
	if err != nil {
		return fmt.Errorf("create utterance T1-C: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uT1c.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark T1-C usable: %w", err)
	}
	uT2c, err := svc.Field.CreateUtterance(batch.ID, spkB.ID, "ma", "hemp(B)", "T2", []model.F0Sample{
		{TimeMS: 0, F0Hz: 185}, {TimeMS: 50, F0Hz: 196}, {TimeMS: 100, F0Hz: 208}, {TimeMS: 150, F0Hz: 219},
	})
	if err != nil {
		return fmt.Errorf("create utterance T2-C: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uT2c.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark T2-C usable: %w", err)
	}
	// 噪声片段：T2 但轮廓抖动异常（应被标记噪声）
	uNoise, err := svc.Field.CreateUtterance(batch.ID, spkA.ID, "ma", "noise", "T2", []model.F0Sample{
		{TimeMS: 0, F0Hz: 218}, {TimeMS: 50, F0Hz: 250}, {TimeMS: 100, F0Hz: 205}, {TimeMS: 150, F0Hz: 262},
	})
	if err != nil {
		return fmt.Errorf("create noise utterance: %w", err)
	}
	if _, err := svc.Field.TransitionUtterance(uNoise.ID, model.UtteranceUsable); err != nil {
		return fmt.Errorf("mark noise usable: %w", err)
	}

	// 重算两名说话人基线
	if _, err := svc.Normal.RecomputeBaseline(spkA.ID); err != nil {
		return fmt.Errorf("recompute baseline A: %w", err)
	}
	if _, err := svc.Normal.RecomputeBaseline(spkB.ID); err != nil {
		return fmt.Errorf("recompute baseline B: %w", err)
	}
	if n, err := svc.Normal.NormalizeBatch(batch.ID); err != nil || n != 6 {
		return fmt.Errorf("normalize batch: n=%d err=%v", n, err)
	}

	// 生成最小对立证据簇
	opps, err := svc.Analyze.GenerateOppositions(batch.ID)
	if err != nil {
		return fmt.Errorf("generate oppositions: %w", err)
	}
	if len(opps) != 1 {
		return fmt.Errorf("expected 1 opposition, got %d", len(opps))
	}
	opp := opps[0]
	if opp.ToneA != "T1" || opp.ToneB != "T2" {
		return fmt.Errorf("unexpected opposition tones: %s/%s", opp.ToneA, opp.ToneB)
	}
	// 证据簇应有成员，且噪声片段被标记 is_noise
	evidence, err := st.ListEvidence(opp.ID)
	if err != nil {
		return fmt.Errorf("list evidence: %w", err)
	}
	noiseFound := false
	for _, e := range evidence {
		if e.IsNoise && e.UtteranceID == uNoise.ID {
			noiseFound = true
		}
	}
	if !noiseFound {
		return fmt.Errorf("noise utterance not flagged in evidence")
	}

	// 研究者排除噪声片段后裁决对立
	if _, err := svc.Field.TransitionUtterance(uNoise.ID, model.UtteranceExcluded); err != nil {
		return fmt.Errorf("exclude noise: %w", err)
	}
	ruled, err := svc.Ruling.RuleOpposition(opp.ID, "confirm", "高平 vs 高升对立成立", "Dr. Lin")
	if err != nil {
		return fmt.Errorf("rule opposition: %w", err)
	}
	if ruled.State != model.OppositionConfirmed {
		return fmt.Errorf("opposition state: %s", ruled.State)
	}

	// 发布并冻结分析版本
	ver, err := svc.Ruling.CreateVersion(batch.ID, "v1", "首版声调分析")
	if err != nil {
		return fmt.Errorf("create version: %w", err)
	}
	if _, err := svc.Ruling.TransitionVersion(ver.ID, model.VersionShared); err != nil {
		return fmt.Errorf("share version: %w", err)
	}
	frozen, err := svc.Ruling.FreezeVersion(ver.ID)
	if err != nil {
		return fmt.Errorf("freeze version: %w", err)
	}
	if frozen.State != model.VersionFrozen {
		return fmt.Errorf("version state: %s", frozen.State)
	}
	// 冻结后禁止再裁决
	if _, err := svc.Ruling.RuleOpposition(opp.ID, "reject", "冻结后修改", "Dr. Lin"); !errors.Is(err, model.ErrFrozenVersion) {
		return fmt.Errorf("frozen version should block ruling: %v", err)
	}
	// 批次流转到已发布
	if _, err := svc.Field.TransitionBatch(batch.ID, model.BatchPendingReview); err != nil {
		return fmt.Errorf("transition pending_review: %w", err)
	}
	if _, err := svc.Field.TransitionBatch(batch.ID, model.BatchPublished); err != nil {
		return fmt.Errorf("transition published: %w", err)
	}

	// 关闭 DB
	if err := st.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}

	// 第二轮：重开 DB，验证持久化与重启恢复
	st2, err := store.Open(dbFile)
	if err != nil {
		return fmt.Errorf("reopen: %w", err)
	}
	defer st2.Close()
	svc2 := service.New(st2)

	b2, err := st2.GetBatch(batch.ID)
	if err != nil {
		return fmt.Errorf("reopen get batch: %w", err)
	}
	if b2.State != model.BatchPublished {
		return fmt.Errorf("batch state not persisted: %s", b2.State)
	}
	speakers, err := st2.ListSpeakers(batch.ID)
	if err != nil || len(speakers) != 2 {
		return fmt.Errorf("speakers not persisted: len=%d err=%v", len(speakers), err)
	}
	us, err := st2.ListUtterances(batch.ID, 0)
	if err != nil || len(us) != 6 {
		return fmt.Errorf("utterances not persisted: len=%d err=%v", len(us), err)
	}
	f0s, err := st2.ListF0Samples(uT1a.ID)
	if err != nil || len(f0s) != 4 {
		return fmt.Errorf("f0 samples not persisted: len=%d err=%v", len(f0s), err)
	}
	opps2, err := st2.ListOppositions(batch.ID, "")
	if err != nil || len(opps2) != 1 {
		return fmt.Errorf("oppositions not persisted: len=%d err=%v", len(opps2), err)
	}
	if opps2[0].State != model.OppositionConfirmed {
		return fmt.Errorf("opposition verdict not persisted: %s", opps2[0].State)
	}
	vs, err := st2.ListVersions(batch.ID)
	if err != nil || len(vs) != 1 {
		return fmt.Errorf("versions not persisted: len=%d err=%v", len(vs), err)
	}
	if vs[0].State != model.VersionFrozen || vs[0].FrozenAt == nil {
		return fmt.Errorf("version frozen state not persisted: %s", vs[0].State)
	}
	items, err := st2.ListVersionItems(vs[0].ID)
	if err != nil || len(items) != 1 {
		return fmt.Errorf("version items not persisted: len=%d err=%v", len(items), err)
	}
	if items[0].Verdict != model.OppositionConfirmed {
		return fmt.Errorf("version item verdict: %s", items[0].Verdict)
	}
	stats, err := st2.BatchStats(batch.ID)
	if err != nil {
		return fmt.Errorf("batch stats: %w", err)
	}
	if stats.UtteranceCount != 6 || stats.OppositionCount != 1 || stats.FrozenCount != 1 {
		return fmt.Errorf("stats wrong: %+v", stats)
	}
	check, err := svc2.SelfCheck()
	if err != nil {
		return fmt.Errorf("selfcheck: %w", err)
	}
	if check["batches"] != 1 || check["frozen_versions"] != 1 {
		return fmt.Errorf("selfcheck counts wrong: %+v", check)
	}
	_ = time.Now()
	return nil
}
