package analysis

// E-V06-2 真实数据校准报告（设计 §1 V-06「校准取数落点」，2026-12-01 补记）。
//
// 口径边界（逐条来自设计 V-06 段与 TASKS `ANALYTICS-V2-W4-CALIBRATION`）：
//   - 估计器只消费 `tellurion-kit:statistics/process` 的 `FitGBM` / `FitOU` 与
//     `Diagnose`，本文件不写第二份估计器；
//   - 数据只来自 data 的数据集面（resolve → snapshot，跨重启走 export），
//     **不**用 `BenchmarkReader` 冒充收益序列（它是单 code + basis 的 benchmark 语义）；
//   - 身份缺失（identity 404 或 `data_version_registered=false`）时不得复用、
//     不得声称重放一致：本文件收到这样的数据集直接拒绝，不产校准数字；
//   - 缺 symbol 不补零：票池里的 symbol 在窗口内没有行，就记「窗口内无行」，
//     绝不拿 0 或前值填补；
//   - Hawkes / HMM 未交付（kit 无估计器、V-07 挂起），报告里显式标「未覆盖」。

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-kit/statistics/process"
)

// CalibrationBar 是一行通过 PIT 校验的日线收盘价。
type CalibrationBar struct {
	Date      time.Time
	Close     float64
	VisibleAt time.Time
}

// CalibrationSampling 是 data 侧身份面给出的内容采样口径。
type CalibrationSampling struct {
	Rows    int64
	Symbols int
	Digest  string
}

// CalibrationDataset 是从 data 数据集面取回、并通过逐行 PIT 校验的快照。
//
// 字段与 `/datasets/{hash}/identity` 一一对应；`Source` 记录本次走的是进程内
// 快照（`snapshot`）还是内容寻址导出（`export`）——重启后前者必然取不到，
// 这是「先查身份、走不通走 export」留下的证据。
type CalibrationDataset struct {
	SnapshotHash          string
	DataVersion           string
	DataVersionRegistered bool
	AsOf                  time.Time
	ResolvedAt            time.Time
	PITEligible           bool
	Universe              []string
	Frequency             string
	AdjustmentBasis       string
	Sampling              CalibrationSampling
	Source                string
	ExportID              string
	ExportSHA256          string
	Bars                  map[string][]CalibrationBar
}

// CalibrationDatasetReader 按 `dataset_snapshot_hash` 读取校准用快照。
//
// 实现方必须先查身份面：未登记（404）或 `data_version_registered=false` 时
// **不得**回退成「按 hash 猜版本」，也不得把空数据当成功返回。
type CalibrationDatasetReader interface {
	Fetch(ctx context.Context, hash string) (CalibrationDataset, error)
}

// 校准读取面的领域哨兵。它们都是「不可复用」的显式状态，不是可重试错误。
var (
	// ErrDatasetIdentityNotRegistered 表示身份面没有这条登记（404
	// `dataset_identity_not_registered`）。不得据快照响应反推版本。
	ErrDatasetIdentityNotRegistered = errors.New("dataset identity is not registered")
	// ErrDatasetIdentityUnregistered 表示身份存在但 `data_version_registered=false`：
	// 该版本不得用于复用与重放一致性判定。
	ErrDatasetIdentityUnregistered = errors.New("dataset data_version is not registered")
	// ErrDatasetNotPITEligible 表示票池不能按 as_of 原样还原（指数成分历史缺失）。
	ErrDatasetNotPITEligible = errors.New("dataset is not point-in-time eligible")
	// ErrCalibrationPITViolation 表示取段里出现 `visible_at > as_of` 或缺 visible_at 的行。
	ErrCalibrationPITViolation = errors.New("dataset row is not visible at as_of")
)

// const 校准口径：日频年化步长与最小样本（kit 自己还会再判一次，这里只防 0/负）。
const (
	calibrationDt                 = 1.0 / 252.0
	calibrationMinObservations    = 2
	calibrationDiagnosticsUnavail = "不可用（kit 诊断未通过）"
)

// ProcessGBMFit 是一次 GBM 拟合 + 诊断（参数原样来自 kit）。
type ProcessGBMFit struct {
	Fit         process.GBMFit
	Diagnostics process.Diagnostics
}

// ProcessOUFit 是一次 OU 拟合 + 诊断（参数原样来自 kit）。
type ProcessOUFit struct {
	Fit         process.OUFit
	Diagnostics process.Diagnostics
}

// SymbolCalibration 是一只标的的校准结果。
//
// `SkipReason` 非空表示这只标的不产参数：窗口内无行（不补零）、样本不足、
// 或 kit 判「不可识别」。跳过不是失败，但报告必须点名原因。
type SymbolCalibration struct {
	Symbol       string
	Observations int
	InvalidRows  int
	FirstDate    time.Time
	LastDate     time.Time
	SkipReason   string
	GBM          *ProcessGBMFit
	OU           *ProcessOUFit
}

// ProcessCalibration 是一次校准的完整结果。
type ProcessCalibration struct {
	Dataset CalibrationDataset
	Symbols []SymbolCalibration
}

// CalibrateProcesses 用 kit 的闭式估计器在真实快照上校准 GBM 与 OU。
//
// 只做「取数 → 调 kit → 汇总」：任何参数都不在本文件重算。结构性问题
// （身份未登记、PIT 未通过、没有可用行）返回 `IncompleteError`，不产半份报告。
func CalibrateProcesses(ds CalibrationDataset) (ProcessCalibration, error) {
	if err := validateCalibrationDataset(ds); err != nil {
		return ProcessCalibration{}, err
	}
	universe := append([]string(nil), ds.Universe...)
	if len(universe) == 0 {
		for symbol := range ds.Bars {
			universe = append(universe, symbol)
		}
		sort.Strings(universe)
	}

	out := ProcessCalibration{Dataset: ds, Symbols: make([]SymbolCalibration, 0, len(universe))}
	usable := 0
	for _, symbol := range universe {
		entry := calibrateSymbol(symbol, ds.Bars[symbol])
		if entry.GBM != nil || entry.OU != nil {
			usable++
		}
		out.Symbols = append(out.Symbols, entry)
	}
	if usable == 0 {
		return ProcessCalibration{}, &IncompleteError{
			Missing: "calibratable_series",
			Detail:  "票池内没有任何一只标的能产出参数（窗口内无行 / 样本不足 / 不可识别），不给空校准",
		}
	}
	return out, nil
}

// validateCalibrationDataset 是身份与 PIT 的入口闸：身份不成立就不开工。
func validateCalibrationDataset(ds CalibrationDataset) error {
	switch {
	case strings.TrimSpace(ds.SnapshotHash) == "":
		return &IncompleteError{Missing: "dataset_snapshot_hash", Detail: "无身份不得声称校准过"}
	case strings.TrimSpace(ds.DataVersion) == "":
		return &IncompleteError{Missing: "data_version", Detail: "无身份不得声称校准过"}
	case !ds.DataVersionRegistered:
		return fmt.Errorf("%w: %s 的 data_version %q 不是登记形状", ErrDatasetIdentityUnregistered, ds.SnapshotHash, ds.DataVersion)
	case ds.AsOf.IsZero():
		return &IncompleteError{Missing: "as_of", Detail: "没有可见上界就无法证明 PIT"}
	case !ds.PITEligible:
		return fmt.Errorf("%w: %s", ErrDatasetNotPITEligible, ds.SnapshotHash)
	}
	return nil
}

// calibrateSymbol 对一只标的跑 kit 的 GBM / OU 估计与诊断。
func calibrateSymbol(symbol string, bars []CalibrationBar) SymbolCalibration {
	entry := SymbolCalibration{Symbol: symbol}
	if len(bars) == 0 {
		entry.SkipReason = "窗口内无行（缺 symbol 不补零）"
		return entry
	}
	prices := make([]float64, 0, len(bars))
	for _, bar := range bars {
		if bar.Close <= 0 || math.IsNaN(bar.Close) || math.IsInf(bar.Close, 0) {
			entry.InvalidRows++
			continue
		}
		prices = append(prices, bar.Close)
		if len(prices) == 1 {
			entry.FirstDate = bar.Date
		}
		entry.LastDate = bar.Date
	}
	entry.Observations = len(prices)
	if len(prices) < calibrationMinObservations {
		entry.SkipReason = fmt.Sprintf("有效行不足（%d 行，至少 %d 行）", len(prices), calibrationMinObservations)
		return entry
	}

	if fit, err := process.FitGBM(prices, calibrationDt); err == nil {
		entry.GBM = &ProcessGBMFit{Fit: fit, Diagnostics: fit.Diagnose()}
	} else {
		entry.SkipReason = appendReason(entry.SkipReason, "GBM", err)
	}
	if fit, err := process.FitOU(prices, calibrationDt); err == nil {
		entry.OU = &ProcessOUFit{Fit: fit, Diagnostics: fit.Diagnose()}
	} else {
		entry.SkipReason = appendReason(entry.SkipReason, "OU", err)
	}
	return entry
}

// appendReason 把 kit 的三类失败翻成可复述的原因（原错误文本保留）。
func appendReason(dst, model string, err error) string {
	var reason string
	switch {
	case errors.Is(err, process.ErrInsufficientData):
		reason = "样本不足"
	case errors.Is(err, process.ErrNotIdentified):
		reason = "不可识别"
	case errors.Is(err, process.ErrInvalidInput):
		reason = "入参无效"
	default:
		reason = "拟合失败"
	}
	part := fmt.Sprintf("%s %s（kit: %v）", model, reason, err)
	if dst == "" {
		return part
	}
	return dst + "；" + part
}

// CalibrationProvenance 是取数现场的如实记录（由证据用例填入，不进任何计算）。
type CalibrationProvenance struct {
	Stack      string
	Database   string
	Tables     string
	Extraction string
	Excluded   string
}

// RenderCalibrationReport 渲染 `reports/v2/E-V06-2/calibration.md`。
//
// 三问是报告的第一段；缺哪条事实就写「不可回答」并点名缺什么，不拿快照
// 响应去反推版本（设计 V-06 段硬口径）。
func RenderCalibrationReport(result ProcessCalibration, provenance CalibrationProvenance) string {
	ds := result.Dataset
	var b strings.Builder
	b.WriteString("# E-V06-2 · 真实数据校准报告（GBM / OU）\n\n")
	b.WriteString("> 实测产物：由 `go test ./internal/upstream -run TestProcessCalibrationEvidence -count=1` 生成；\n")
	b.WriteString("> 生成方式：读 data 身份面与 export 夹具（`internal/analysis/testdata/calibration/`），调 kit 估计器实算后渲染；\n")
	b.WriteString("> 数字来自本次真实计算（kit `statistics/process.FitGBM` / `FitOU` + `Diagnose`），不是预期值。\n\n")

	b.WriteString("## 口径\n\n")
	b.WriteString("- E-ID：`E-V06-2`（设计 §1 V-06「真实数据校准报告」）\n")
	b.WriteString(fmt.Sprintf("- 频率 / 复权：`%s` / `%s`；年化步长 `dt = 1/252`\n", fallback(ds.Frequency, "未给出"), fallback(ds.AdjustmentBasis, "未给出")))
	b.WriteString("- 估计器：`tellurion-kit:statistics/process`（GBM、OU 闭式估计 + 诊断），本仓不写第二份估计器\n")
	b.WriteString("- 数据面：data 的 `/datasets/resolve` → `/datasets/{hash}/identity` → `/datasets/{hash}`（取不到走 `/export`）\n")
	b.WriteString("- 不得冒充：`internal/upstream.BenchmarkReader` 是 benchmark 语义（单 code + basis），本报告**不**把它当收益序列\n\n")

	b.WriteString("## 三问\n\n")
	b.WriteString("| 问题 | 回答 | 证据 |\n|---|---|---|\n")
	b.WriteString(renderVersionAnswer(ds))
	b.WriteString(renderVisibilityAnswer(ds))
	b.WriteString(renderReplayAnswer(ds))

	b.WriteString("\n## 取数现场（实测）\n\n")
	if provenance.Stack != "" {
		b.WriteString("- 栈：" + provenance.Stack + "\n")
	}
	if provenance.Database != "" {
		b.WriteString("- 库：" + provenance.Database + "\n")
	}
	if provenance.Tables != "" {
		b.WriteString("- 表与窗口：" + provenance.Tables + "\n")
	}
	if provenance.Extraction != "" {
		b.WriteString("- 取数命令：" + provenance.Extraction + "\n")
	}
	if provenance.Excluded != "" {
		b.WriteString("- 刻意排除：" + provenance.Excluded + "\n")
	}
	b.WriteString(fmt.Sprintf("- 本次取数来源：`%s`（`source=export` 表示走跨重启内容寻址导出）\n", ds.Source))
	if ds.ExportID != "" {
		b.WriteString(fmt.Sprintf("- export_id：`%s`；export SHA256：`%s`\n", ds.ExportID, ds.ExportSHA256))
	}
	if ds.Sampling.Rows > 0 || ds.Sampling.Symbols > 0 {
		b.WriteString(fmt.Sprintf("- 身份采样：rows=%d symbols=%d digest=`%s`\n", ds.Sampling.Rows, ds.Sampling.Symbols, ds.Sampling.Digest))
	}

	b.WriteString("\n## 逐票校准（实测）\n\n")
	b.WriteString(fmt.Sprintf("GBM 参数 %d 组、诊断可用 %d 组；OU 参数 %d 组、诊断可用 %d 组（诊断不可用的参数照列但标「不可用」，不删数）。\n\n",
		countFits(result, "gbm", false), countFits(result, "gbm", true),
		countFits(result, "ou", false), countFits(result, "ou", true)))
	b.WriteString("| symbol | 有效行 | GBM drift | GBM vol | GBM 诊断 | OU θ | OU μ | OU σ | OU 诊断 |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|---|\n")
	for _, entry := range result.Symbols {
		b.WriteString(renderSymbolRow(entry))
	}

	b.WriteString("\n## 不可用与跳过（如实记录）\n\n")
	skipped := 0
	for _, entry := range result.Symbols {
		if entry.SkipReason == "" {
			continue
		}
		skipped++
		b.WriteString(fmt.Sprintf("- `%s`：%s\n", entry.Symbol, entry.SkipReason))
	}
	if skipped == 0 {
		b.WriteString("- 无：票池内每只标的都产出了 GBM 与 OU 参数。\n")
	}

	b.WriteString("\n## 未覆盖\n\n")
	b.WriteString("- Hawkes：kit 无估计器，V-07 整体挂起 ⇒ 未覆盖，不用别的模型顶替。\n")
	b.WriteString("- HMM：kit 无估计器（`I-V08.P2` 未交付）⇒ 未覆盖。\n")

	b.WriteString("\n## 失败语义（不产报告的情形）\n\n")
	b.WriteString("- 身份面 404 `dataset_identity_not_registered` ⇒ 停止，不复用、不声称重放一致；**不**用 `/datasets/{hash}` 反推版本。\n")
	b.WriteString("- `data_version_registered=false` ⇒ 停止；该版本不用于复用与重放判定。\n")
	b.WriteString("- `/datasets/{hash}` 取不到（重启后进程内缓存为空）⇒ 改走 `/export`；两者都取不到 ⇒ `IncompleteError`，绝不把「取不到」当空数据继续算。\n")
	b.WriteString("- 任一行 `visible_at > as_of` 或缺 `visible_at` ⇒ 拒绝整份快照（fail-visible）。\n")
	return b.String()
}

// renderVersionAnswer 回答「这段校准数据是哪一版」。
func renderVersionAnswer(ds CalibrationDataset) string {
	if strings.TrimSpace(ds.SnapshotHash) == "" || strings.TrimSpace(ds.DataVersion) == "" {
		return "| 哪一版 | 不可回答（缺 dataset_snapshot_hash 或 data_version） | 身份面未给出登记值 |\n"
	}
	return fmt.Sprintf("| 哪一版 | `dataset_snapshot_hash=%s`，`data_version=%s` | 身份面 `/datasets/{hash}/identity`（登记即事实） |\n",
		ds.SnapshotHash, ds.DataVersion)
}

// renderVisibilityAnswer 回答「什么时候可见」。
func renderVisibilityAnswer(ds CalibrationDataset) string {
	if ds.AsOf.IsZero() {
		return "| 何时可见 | 不可回答（缺 as_of） | 没有可见上界 |\n"
	}
	if ds.ResolvedAt.IsZero() {
		return fmt.Sprintf("| 何时可见 | 不可回答（缺 data 侧 resolved_at，已知 as_of=%s） | 身份面只回答了求值坐标，没回答首次登记时刻 |\n",
			ds.AsOf.UTC().Format(time.RFC3339))
	}
	return fmt.Sprintf("| 何时可见 | `as_of=%s`（逐行 `visible_at <= as_of` 已校验）；首次登记 `resolved_at=%s` | 身份面 + 取段逐行 PIT 校验 |\n",
		ds.AsOf.UTC().Format(time.RFC3339), ds.ResolvedAt.UTC().Format(time.RFC3339))
}

// renderReplayAnswer 回答「能不能重放」。
func renderReplayAnswer(ds CalibrationDataset) string {
	if strings.TrimSpace(ds.SnapshotHash) == "" {
		return "| 能否重放 | 不可回答（缺 dataset_snapshot_hash） | 没有可复用的 key |\n"
	}
	if !ds.DataVersionRegistered {
		return "| 能否重放 | 不可重放（`data_version_registered=false`） | 该版本不用于重放一致性判定 |\n"
	}
	if ds.Source == "export" {
		return fmt.Sprintf("| 能否重放 | 可重放：内容寻址导出 + 逐行 PIT；复用 key = `dataset_snapshot_hash=%s` | `export_id=%s`、export SHA256=`%s` |\n",
			ds.SnapshotHash, ds.ExportID, ds.ExportSHA256)
	}
	return fmt.Sprintf("| 能否重放 | 可重放：同一 `dataset_snapshot_hash=%s` + 同一 `data_version` + 进程内快照内容指纹；跨重启复用走 `/export` | 身份面登记 + 快照 digest |\n",
		ds.SnapshotHash)
}

// renderSymbolRow 渲染逐票结果；诊断不过时给「不可用」而不是删掉数字。
func renderSymbolRow(entry SymbolCalibration) string {
	gbmDrift, gbmVol, gbmDiag := "—", "—", "—"
	if entry.GBM != nil {
		gbmDrift = fmt.Sprintf("%.6f", entry.GBM.Fit.Drift)
		gbmVol = fmt.Sprintf("%.6f", entry.GBM.Fit.Volatility)
		gbmDiag = diagnoseLabel(entry.GBM.Diagnostics, calibrationDiagnosticsUnavail)
	}
	ouTheta, ouMean, ouVol, ouDiag := "—", "—", "—", "—"
	if entry.OU != nil {
		ouTheta = fmt.Sprintf("%.6f", entry.OU.Fit.MeanReversion)
		ouMean = fmt.Sprintf("%.6f", entry.OU.Fit.LongRunMean)
		ouVol = fmt.Sprintf("%.6f", entry.OU.Fit.Volatility)
		ouDiag = diagnoseLabel(entry.OU.Diagnostics, calibrationDiagnosticsUnavail)
	}
	return fmt.Sprintf("| `%s` | %d | %s | %s | %s | %s | %s | %s | %s |\n",
		entry.Symbol, entry.Observations, gbmDrift, gbmVol, gbmDiag, ouTheta, ouMean, ouVol, ouDiag)
}

// countFits 统计某模型的参数组数（usableOnly 时只数诊断可用）。
func countFits(result ProcessCalibration, model string, usableOnly bool) int {
	count := 0
	for _, entry := range result.Symbols {
		switch model {
		case "gbm":
			if entry.GBM != nil && (!usableOnly || entry.GBM.Diagnostics.Usable) {
				count++
			}
		case "ou":
			if entry.OU != nil && (!usableOnly || entry.OU.Diagnostics.Usable) {
				count++
			}
		}
	}
	return count
}

// fallback 返回非空值，否则返回占位文本（报告里不出现空字段）。
func fallback(value, missing string) string {
	if strings.TrimSpace(value) == "" {
		return missing
	}
	return value
}

// diagnoseLabel 把 kit 的可用性判定压成两三个词，原因接在后面（不丢信息）。
func diagnoseLabel(diag process.Diagnostics, unavailable string) string {
	if diag.Usable {
		return "可用"
	}
	if len(diag.Reasons) == 0 {
		return unavailable
	}
	return "不可用：" + strings.Join(diag.Reasons, "；")
}
