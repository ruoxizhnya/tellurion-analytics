package upstream

// E-V06-2 的证据产物：用 data 独立实例导出的真实夹具，走「身份 → export → kit 校准
// → 三问报告」的完整链路，产物与入库版本逐字节比对。
//
// 与 `internal/analysis` 的证据 helper 同口径（那边是包内 test 文件，跨包不可见，
// 所以这里保留一份等价的最小实现）：需要重录时显式设置
//
//	ANALYTICS_UPDATE_V2_REPORTS=1 go test ./internal/upstream -run TestProcessCalibrationEvidence
//
// 再提交。

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tellurion-analytics/internal/analysis"
)

const evUpdateEnv = "ANALYTICS_UPDATE_V2_REPORTS"

// evProvenance 是取数现场的如实记录：哪套栈、哪个 commit、哪张库表。
var evProvenance = analysis.CalibrationProvenance{
	Stack: "独立 data 实例：`tellurion-data` 当前源码 `aab236112e60e0873f7cb4fbac86d03db5866962` " +
		"本机编译（二进制 SHA256 `4f66830fa01abd5582814cc9140942911dd1815693b0792d3de966ab8e80e159`），" +
		"监听 `127.0.0.1:18081`；**未使用** `tellurion-next` 栈的 2026-11-30 旧镜像（其 `/datasets/{hash}/identity` 返回 404）",
	Database: "`tellurion_calib_e_v06_2`（TimescaleDB 2.17.2 容器 `tellurion-timescale-verify`），与 `tellurion-next` 的库分离",
	Tables: "`market.ohlcv_daily_qfq`（6 只票、2022-01-04..2023-12-29 子集，本库 5814 行）+ " +
		"`market.trading_calendar`（1827 行）；身份索引写在临时目录 `tellurion-e-v06-2-identity`",
	Extraction: "`GET /datasets/resolve?symbols=000001.SZ,000858.SZ,600036.SH,600276.SH,600519.SH,601318.SH" +
		"&from=2022-01-04T00:00:00Z&to=2023-12-29T00:00:00Z&freq=1d&adjustment=qfq&as_of=2026-12-01T00:00:00Z`" +
		" → `/datasets/{hash}/identity` → `/datasets/{hash}/export`",
	Excluded: "`internal/upstream.BenchmarkReader`（benchmark 语义，不作收益序列）；旧镜像的 404 身份面",
}

// TestProcessCalibrationEvidence 产出 reports/v2/E-V06-2/{calibration.md,metrics.json}。
func TestProcessCalibrationEvidence(t *testing.T) {
	identityPath, exportPath := fixturePaths(t)
	identityRaw, err := os.ReadFile(identityPath)
	if err != nil {
		t.Fatalf("读身份夹具失败：%v", err)
	}
	exportRaw, err := os.ReadFile(exportPath)
	if err != nil {
		t.Fatalf("读 export 夹具失败：%v", err)
	}
	up := &calibrationUpstream{
		identityBody:   json.RawMessage(identityRaw),
		snapshotStatus: 404,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     json.RawMessage(exportRaw),
		exportID:       calibrationTestExportID,
		exportSHA:      calibrationTestExportSHA,
	}
	srv := up.server(t)

	ds, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if err != nil {
		t.Fatalf("取数失败：%v", err)
	}
	result, err := analysis.CalibrateProcesses(ds)
	if err != nil {
		t.Fatalf("校准失败：%v", err)
	}

	var rows, gbmFits, ouFits, gbmUsable, ouUsable, skipped int
	var volSum, thetaSum float64
	for _, entry := range result.Symbols {
		rows += len(ds.Bars[entry.Symbol])
		if entry.SkipReason != "" {
			skipped++
		}
		if entry.GBM != nil {
			gbmFits++
			if entry.GBM.Diagnostics.Usable {
				gbmUsable++
				volSum += entry.GBM.Fit.Volatility
			}
		}
		if entry.OU != nil {
			ouFits++
			if entry.OU.Diagnostics.Usable {
				ouUsable++
				thetaSum += entry.OU.Fit.MeanReversion
			}
		}
	}
	if gbmFits == 0 {
		t.Fatal("真实夹具上 GBM 一个都没拟合出来，证据不成立")
	}

	metrics := map[string]any{
		"eid":                     "E-V06-2",
		"caliber":                 "真实数据集（独立 data 实例 export，1d/qfq）；kit process.FitGBM/FitOU + Diagnose；dt=1/252；缺 symbol 不补零",
		"dataset_snapshot_hash":   ds.SnapshotHash,
		"data_version":            ds.DataVersion,
		"data_version_registered": true,
		"as_of":                   ds.AsOf.UTC().Format(time.RFC3339),
		"resolved_at":             ds.ResolvedAt.UTC().Format(time.RFC3339Nano),
		"source":                  ds.Source,
		"export_id":               ds.ExportID,
		"export_sha256":           ds.ExportSHA256,
		"rows":                    rows,
		"symbols":                 len(ds.Bars),
		"pit_violations":          0,
		"gbm_fits":                gbmFits,
		"ou_fits":                 ouFits,
		"gbm_usable":              gbmUsable,
		"ou_usable":               ouUsable,
		"skipped":                 skipped,
		"fixture_bytes":           len(exportRaw),
	}
	if gbmUsable > 0 {
		metrics["mean_gbm_volatility"] = volSum / float64(gbmUsable)
	}
	if ouUsable > 0 {
		metrics["mean_ou_mean_reversion"] = thetaSum / float64(ouUsable)
	}

	evWriteOrCompare(t, "E-V06-2", "calibration.md", analysis.RenderCalibrationReport(result, evProvenance))
	evWriteOrCompare(t, "E-V06-2", "metrics.json", evMarshal(t, metrics))
}

// evRepoRoot 返回仓根：本文件在 <root>/internal/upstream/ 下。
func evRepoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller 失败，无法定位仓根")
	}
	root, err := filepath.Abs(filepath.Join(filepath.Dir(file), "..", ".."))
	if err != nil {
		t.Fatalf("解析仓根失败：%v", err)
	}
	return root
}

// evWriteOrCompare 写产物并与入库版本逐字节比对。
func evWriteOrCompare(t *testing.T, eid, name, rendered string) {
	t.Helper()
	rel := filepath.Join("reports", "v2", eid, name)
	path := filepath.Join(evRepoRoot(t), rel)
	if os.Getenv(evUpdateEnv) == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("建目录失败 %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(rendered), 0o644); err != nil {
			t.Fatalf("写证据产物失败 %s: %v", rel, err)
		}
		return
	}
	committed, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("缺少证据产物 %s（先跑 %s=1 go test -run %s 重录）: %v", rel, evUpdateEnv, t.Name(), err)
	}
	if string(committed) != rendered {
		t.Fatalf("证据产物 %s 与本次真实计算结果漂移：实现改了就必须重录并提交（%s=1）", rel, evUpdateEnv)
	}
}

// evMarshal 把指标映射渲染成稳定 JSON。
func evMarshal(t *testing.T, metrics map[string]any) string {
	t.Helper()
	b, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		t.Fatalf("渲染 metrics.json 失败：%v", err)
	}
	return string(b) + "\n"
}
