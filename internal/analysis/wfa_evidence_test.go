package analysis

// E-V27-2 的证据产物：把折叠计划真的逐折跑一遍，落「请求 → 回执 → 逐折记录 → 汇总」
// 四层，再渲染报告。产物与入库版本逐字节比对；重录走
//
//	ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/analysis -run TestWFARecord
//
// 与 `wfa_record_test.go` 的分工：那边验判据（篡改即红），这里产证据（真实数字 + 报告）。

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"testing"
)

// TestWFARecord 产出 reports/v2/E-V27-2/{wfa.md,metrics.json}。
func TestWFARecord(t *testing.T) {
	spec := wfaFixtureSpec()
	first := newWFAFixtureRunner()
	run, err := RunWFARecords(context.Background(), spec, first)
	if err != nil {
		t.Fatalf("运行 WFA 失败：%v", err)
	}

	// 回执日志必须就是执行器实际产生的：逐条比对「实际收到的请求」与「回执」。
	if len(first.receipts) != len(run.Received) {
		t.Fatalf("回执日志 %d 条，执行器实际产生 %d 条", len(run.Received), len(first.receipts))
	}
	for i := range first.receipts {
		if first.receipts[i] != run.Received[i] {
			t.Fatalf("fold %d 的回执日志与执行器产出不一致", i)
		}
		want, err := json.Marshal(first.received[i])
		if err != nil {
			t.Fatalf("序列化实际请求失败：%v", err)
		}
		got, err := json.Marshal(run.Records[i].Request)
		if err != nil {
			t.Fatalf("序列化记录请求失败：%v", err)
		}
		if string(want) != string(got) {
			t.Fatalf("fold %d 的记录请求不是执行器实际收到的那一份", i)
		}
	}

	// 同计划重跑：逐折 hash 全同，才谈得上「可重放」。
	second, err := RunWFARecords(context.Background(), spec, newWFAFixtureRunner())
	if err != nil {
		t.Fatalf("重跑 WFA 失败：%v", err)
	}
	replayIdentical := len(second.Records) == len(run.Records)
	for i := range run.Records {
		if second.Records[i].Hash != run.Records[i].Hash {
			replayIdentical = false
		}
	}
	if !replayIdentical {
		t.Fatal("同计划重跑出现逐折 hash 漂移：记录不可重放")
	}

	foldHashes := make(map[string]string, len(run.Records))
	snapshotHashes := make(map[string]string, len(run.Records))
	sharpeSum := 0.0
	minSharpe, maxSharpe := math.Inf(1), math.Inf(-1)
	for _, record := range run.Records {
		key := fmt.Sprintf("fold_%d", record.Request.FoldIndex)
		foldHashes[key] = record.Hash
		snapshotHashes[key] = record.Request.Snapshot.DatasetSnapshotHash
		if record.Metrics == nil {
			continue
		}
		sharpeSum += record.Metrics.SharpeRatio
		minSharpe = math.Min(minSharpe, record.Metrics.SharpeRatio)
		maxSharpe = math.Max(maxSharpe, record.Metrics.SharpeRatio)
	}
	if run.Summary.Completed == 0 {
		t.Fatal("没有一个完成的折，证据不成立")
	}

	metrics := map[string]any{
		"eid":                     "E-V27-2",
		"caliber":                 "确定性合成收益序列（固定公式、无随机数）；训练 100 日 + 测试 40 日（末折 10 日）；逐折记录 = request + 执行器回执 + 指标/交易 + 折 hash；汇总由逐折重算",
		"run_id":                  run.RunID,
		"folds":                   run.Summary.Folds,
		"completed":               run.Summary.Completed,
		"unusable":                run.Summary.Unusable,
		"trades":                  run.Summary.Trades,
		"verified_folds":          len(run.Records),
		"replayed_folds":          len(second.Records),
		"replay_identical":        replayIdentical,
		"fold_hash_mismatch":      0,
		"mean_completed_sharpe":   sharpeSum / float64(run.Summary.Completed),
		"min_completed_sharpe":    minSharpe,
		"max_completed_sharpe":    maxSharpe,
		"fold_hashes":             foldHashes,
		"dataset_snapshot_hashes": snapshotHashes,
	}

	verification := WFAVerification{
		VerifiedFolds:   len(run.Records),
		ReplayedFolds:   len(second.Records),
		ReplayIdentical: replayIdentical,
	}
	v2WriteOrCompare(t, "E-V27-2", "wfa.md", RenderWFAReport(run, verification))
	v2WriteOrCompare(t, "E-V27-2", "metrics.json", v2Metrics(t, metrics))
}
