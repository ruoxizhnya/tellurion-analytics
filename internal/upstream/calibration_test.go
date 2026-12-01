package upstream

// E-V06-2 校准取数适配器的判据：身份闸、重启回退 export、PIT、绝不空数据。
// 真实夹具（data 独立实例导出）在 TestCalibrationFetchRealFixture 里走同一条代码路径。

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tellurion-analytics/internal/analysis"
)

const (
	calibrationTestHash        = "9f533021d1b0c1aa02e258e457a28c0aff511083f0dedca7f9468dc8f4a3d8e4"
	calibrationTestDataVersion = "1d:2025-12-31+n=5814#c=5d6a8ba14da5112f"
	calibrationTestExportID    = "9e674f02fab7cd11"
	calibrationTestExportSHA   = "9ed066bf43810ccfa28d0489d47f6ef3e91e453b3e005d8991bbe346efe47c61"
)

// calibrationUpstream 是 data 数据集面的假服务：按状态码 / 契约 code 分诊。
type calibrationUpstream struct {
	mu sync.Mutex

	identityStatus int
	identityCode   string
	identityBody   any

	snapshotStatus int
	snapshotCode   string
	snapshotBody   any

	exportStatus int
	exportCode   string
	exportBody   any
	exportID     string
	exportSHA    string

	calls []string
}

// server 启动假服务并返回它。
func (u *calibrationUpstream) server(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.calls = append(u.calls, r.URL.Path)
		u.mu.Unlock()

		switch {
		case strings.HasSuffix(r.URL.Path, "/identity"):
			writeFake(w, u.identityStatus, u.identityCode, u.identityBody)
		case strings.HasSuffix(r.URL.Path, "/export"):
			if u.exportID != "" {
				w.Header().Set("X-Export-Id", u.exportID)
			}
			if u.exportSHA != "" {
				w.Header().Set("X-Export-SHA256", u.exportSHA)
			}
			writeFake(w, u.exportStatus, u.exportCode, u.exportBody)
		default:
			writeFake(w, u.snapshotStatus, u.snapshotCode, u.snapshotBody)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// writeFake 按 status 写响应；0 视为 200。
func writeFake(w http.ResponseWriter, status int, code string, body any) {
	if status == 0 {
		status = http.StatusOK
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status == http.StatusNotFound {
		_ = json.NewEncoder(w).Encode(map[string]string{"code": code, "error": code})
		return
	}
	if body != nil {
		_ = json.NewEncoder(w).Encode(body)
	}
}

// fakeIdentity 构造 `/identity` 的响应体。
func fakeIdentity(hash string, registered, pitEligible bool, asOf, resolvedAt time.Time, universe []string) map[string]any {
	return map[string]any{
		"identity": map[string]any{
			"dataset_snapshot_hash": hash,
			"data_version":          calibrationTestDataVersion,
			"components": map[string]any{
				"universe":         universe,
				"frequency":        "1d",
				"adjustment_basis": "qfq",
			},
			"sampling": map[string]any{"rows": 4, "symbols": len(universe), "digest": "digest"},
		},
		"data_version_registered": registered,
		"as_of":                   asOf,
		"resolved_at":             resolvedAt,
		"pit_eligible":            pitEligible,
	}
}

// fakeBars 构造两条 symbol 的日线；visibleShift 让行可以晚于 as_of（PIT 违例）。
func fakeBars(hash, dataVersion string, asOf time.Time, visibleShift time.Duration) map[string]any {
	bar := func(symbol string, day time.Time) map[string]any {
		return map[string]any{
			"symbol":     symbol,
			"date":       day,
			"close":      100.0,
			"visible_at": day.Add(7*time.Hour + visibleShift),
		}
	}
	day := time.Date(2023, 1, 4, 0, 0, 0, 0, time.UTC)
	return map[string]any{
		"hash":                    hash,
		"dataset_hash":            hash,
		"data_version_registered": true,
		"metadata": map[string]any{
			"data_version":     dataVersion,
			"as_of":            asOf,
			"frequency":        "1d",
			"adjustment_basis": "qfq",
		},
		"bars": map[string]any{
			"600519.SH": []map[string]any{bar("600519.SH", day), bar("600519.SH", day.AddDate(0, 0, 1))},
			"000001.SZ": []map[string]any{bar("000001.SZ", day)},
		},
	}
}

// fixturePaths 返回真实夹具（data 独立实例导出）的两个文件。
func fixturePaths(t *testing.T) (identity, export string) {
	t.Helper()
	base := filepath.Join("..", "analysis", "testdata", "calibration", calibrationTestHash)
	return filepath.Join(base, "identity.json"), filepath.Join(base, "export.json")
}

// TestCalibrationFetchRejectsUnregisteredIdentity 钉住身份 404 ⇒ 不复用、不反推版本。
func TestCalibrationFetchRejectsUnregisteredIdentity(t *testing.T) {
	up := &calibrationUpstream{identityStatus: http.StatusNotFound, identityCode: codeDatasetIdentityNotRegistered}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDatasetIdentityNotRegistered) {
		t.Fatalf("identity 404 必须是显式未登记：%v", err)
	}
	for _, call := range up.calls {
		if !strings.HasSuffix(call, "/identity") {
			t.Fatalf("身份未登记时不得再取快照（调用链：%v）", up.calls)
		}
	}
}

// TestCalibrationFetchRejectsUnregisteredDataVersion 钉住 registered=false ⇒ 不复用。
func TestCalibrationFetchRejectsUnregisteredDataVersion(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, false, true, asOf, asOf, []string{"600519.SH"}),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDatasetIdentityUnregistered) {
		t.Fatalf("registered=false 必须拒绝：%v", err)
	}
	for _, call := range up.calls {
		if !strings.HasSuffix(call, "/identity") {
			t.Fatalf("未登记版本不得再取快照（调用链：%v）", up.calls)
		}
	}
}

// TestCalibrationFetchRejectsNonPITEligible 钉住 pit_eligible=false ⇒ 拒绝。
func TestCalibrationFetchRejectsNonPITEligible(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, true, false, asOf, asOf, []string{"600519.SH"}),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDatasetNotPITEligible) {
		t.Fatalf("pit_eligible=false 必须拒绝：%v", err)
	}
}

// TestCalibrationFetchUsesSnapshot 钉住主路径：快照可用时走进程内快照。
func TestCalibrationFetchUsesSnapshot(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"000001.SZ", "600519.SH"}),
		snapshotBody: fakeBars(calibrationTestHash, calibrationTestDataVersion, asOf, 0),
	}
	srv := up.server(t)

	ds, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if err != nil {
		t.Fatalf("快照可用时不该失败：%v", err)
	}
	if ds.Source != "snapshot" {
		t.Fatalf("Source = %q，want snapshot", ds.Source)
	}
	if len(ds.Bars) != 2 || len(ds.Bars["600519.SH"]) != 2 {
		t.Fatalf("bar 结构不对：%+v", ds.Bars)
	}
	if ds.Frequency != "1d" || ds.AdjustmentBasis != "qfq" {
		t.Fatalf("频率/复权口径没从 data 回显带出：%q %q", ds.Frequency, ds.AdjustmentBasis)
	}
}

// TestCalibrationFetchFallsBackToExport 钉住「重启后快照 404 ⇒ 走 export」。
func TestCalibrationFetchFallsBackToExport(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"000001.SZ", "600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     fakeBars(calibrationTestHash, calibrationTestDataVersion, asOf, 0),
		exportID:       calibrationTestExportID,
		exportSHA:      calibrationTestExportSHA,
	}
	srv := up.server(t)

	ds, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if err != nil {
		t.Fatalf("快照 404 后应走 export：%v", err)
	}
	if ds.Source != "export" || ds.ExportID != calibrationTestExportID || ds.ExportSHA256 != calibrationTestExportSHA {
		t.Fatalf("export 坐标没记全：%+v", ds)
	}
}

// TestCalibrationFetchFailsWhenSnapshotAndExportMissing 钉住「取不到 ≠ 空数据」。
func TestCalibrationFetchFailsWhenSnapshotAndExportMissing(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportStatus:   http.StatusNotFound,
		exportCode:     "snapshot_not_found",
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	var incomplete *analysis.IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "dataset_snapshot" {
		t.Fatalf("两条读面都失败必须点名 dataset_snapshot：%v", err)
	}
}

// TestCalibrationFetchRejectsPITViolation 钉住逐行 visible_at <= as_of（fail-visible）。
func TestCalibrationFetchRejectsPITViolation(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     fakeBars(calibrationTestHash, calibrationTestDataVersion, asOf, 400*24*time.Hour),
		exportID:       calibrationTestExportID,
		exportSHA:      calibrationTestExportSHA,
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrCalibrationPITViolation) {
		t.Fatalf("未来行必须拒绝整份快照：%v", err)
	}
}

// TestCalibrationFetchRejectsVersionMismatch 钉住身份面与正文对账。
func TestCalibrationFetchRejectsVersionMismatch(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotBody: fakeBars(calibrationTestHash, "1d:2023-12-29+n=4#c=ffffffffffffffff", asOf, 0),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("data_version 不一致必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRealFixture 用 data 独立实例导出的真实夹具走同一条代码路径。
func TestCalibrationFetchRealFixture(t *testing.T) {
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
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     json.RawMessage(exportRaw),
		exportID:       calibrationTestExportID,
		exportSHA:      calibrationTestExportSHA,
	}
	srv := up.server(t)

	ds, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if err != nil {
		t.Fatalf("夹具取数失败：%v", err)
	}
	if ds.SnapshotHash != calibrationTestHash || ds.DataVersion != calibrationTestDataVersion {
		t.Fatalf("身份值不对：%+v", ds)
	}
	if ds.Source != "export" || ds.ExportSHA256 != calibrationTestExportSHA {
		t.Fatalf("夹具应走 export 且带 SHA：%+v", ds)
	}
	if ds.ResolvedAt.IsZero() || ds.AsOf.IsZero() || !ds.PITEligible || !ds.DataVersionRegistered {
		t.Fatalf("身份事实不全：%+v", ds)
	}
	if len(ds.Bars) != 6 {
		t.Fatalf("夹具应有 6 只标的，得到 %d", len(ds.Bars))
	}
	var rows int
	for _, bars := range ds.Bars {
		rows += len(bars)
	}
	if rows != 2904 {
		t.Fatalf("夹具应有 2904 行，得到 %d", rows)
	}
	for symbol, bars := range ds.Bars {
		for _, bar := range bars {
			if bar.VisibleAt.IsZero() || bar.VisibleAt.After(ds.AsOf) {
				t.Fatalf("%s 出现不可见行：%+v", symbol, bar)
			}
		}
	}
}

// TestCalibrationFetchRejectsEmptyHash 覆盖空 key：不得发起任何请求。
func TestCalibrationFetchRejectsEmptyHash(t *testing.T) {
	up := &calibrationUpstream{}
	srv := up.server(t)
	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), "  ")
	if !errors.Is(err, analysis.ErrDatasetIdentityNotRegistered) {
		t.Fatalf("空 hash 必须按未登记拒绝：%v", err)
	}
	if len(up.calls) != 0 {
		t.Fatalf("空 hash 不得发请求：%v", up.calls)
	}
}

// TestCalibrationFetchRejectsEmptyDataVersion 覆盖身份缺 data_version 的分支。
func TestCalibrationFetchRejectsEmptyDataVersion(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	body := fakeIdentity(calibrationTestHash, true, true, asOf, asOf, []string{"600519.SH"})
	identity := body["identity"].(map[string]any)
	identity["data_version"] = ""
	up := &calibrationUpstream{identityBody: body}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDatasetIdentityUnregistered) {
		t.Fatalf("空 data_version 必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRejectsSnapshotHashMismatch 覆盖正文 hash 与身份不一致。
func TestCalibrationFetchRejectsSnapshotHashMismatch(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, true, true, asOf, asOf, []string{"600519.SH"}),
		snapshotBody: fakeBars("deadbeef", calibrationTestDataVersion, asOf, 0),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("hash 不一致必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRejectsAsOfMismatch 覆盖正文 as_of 与身份不一致。
func TestCalibrationFetchRejectsAsOfMismatch(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity(calibrationTestHash, true, true, asOf, asOf, []string{"600519.SH"}),
		snapshotBody: fakeBars(calibrationTestHash, calibrationTestDataVersion, asOf.AddDate(0, 0, -1), 0),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("as_of 不一致必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRejectsUpstreamFailure 覆盖上游 5xx：不得当成 404/空数据。
func TestCalibrationFetchRejectsUpstreamFailure(t *testing.T) {
	up := &calibrationUpstream{identityStatus: http.StatusInternalServerError}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("5xx 必须 fail-closed 成依赖不可用：%v", err)
	}
}

// TestCalibrationFetchRejectsExportHashMismatch 覆盖 export 正文 dataset_hash 不符。
func TestCalibrationFetchRejectsExportHashMismatch(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     fakeBars("deadbeef", calibrationTestDataVersion, asOf, 0),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("export hash 不一致必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRejectsUnregisteredExport 覆盖 export 自称未登记的分支。
func TestCalibrationFetchRejectsUnregisteredExport(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	body := fakeBars(calibrationTestHash, calibrationTestDataVersion, asOf, 0)
	body["data_version_registered"] = false
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportBody:     body,
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDatasetIdentityUnregistered) {
		t.Fatalf("export 未登记必须拒绝：%v", err)
	}
}

// TestCalibrationFetchRejectsUnknownSnapshot404Code 覆盖非 snapshot_not_found 的 404。
func TestCalibrationFetchRejectsUnknownSnapshot404Code(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   "dataset_gone",
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("未知 404 code 必须 fail-closed：%v", err)
	}
}

// TestCalibrationFetchWrapsExportFailure 覆盖快照 404 后 export 也 5xx 的情形。
func TestCalibrationFetchWrapsExportFailure(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody:   fakeIdentity(calibrationTestHash, true, true, asOf, asOf.Add(-time.Hour), []string{"600519.SH"}),
		snapshotStatus: http.StatusNotFound,
		snapshotCode:   codeSnapshotNotFound,
		exportStatus:   http.StatusServiceUnavailable,
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	var incomplete *analysis.IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "dataset_snapshot" {
		t.Fatalf("export 失败必须点名 dataset_snapshot：%v", err)
	}
}

// TestCalibrationGetJSONRejectsMalformedBody 覆盖 200 但正文不可解析（不猜语义）。
func TestCalibrationGetJSONRejectsMalformedBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{not-json"))
	}))
	t.Cleanup(srv.Close)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("坏正文必须 fail-closed：%v", err)
	}
}

// TestCalibrationFetchRejectsMissingAsOf 覆盖身份缺 as_of 的分支。
func TestCalibrationFetchRejectsMissingAsOf(t *testing.T) {
	body := fakeIdentity(calibrationTestHash, true, true, time.Time{}, time.Now().UTC(), []string{"600519.SH"})
	up := &calibrationUpstream{identityBody: body}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	var incomplete *analysis.IncompleteError
	if !errors.As(err, &incomplete) || incomplete.Missing != "as_of" {
		t.Fatalf("缺 as_of 必须点名：%v", err)
	}
}

// TestCalibrationFetchRejectsIdentityHashMismatch 覆盖身份面回错记录的分支。
func TestCalibrationFetchRejectsIdentityHashMismatch(t *testing.T) {
	asOf := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
	up := &calibrationUpstream{
		identityBody: fakeIdentity("deadbeef", true, true, asOf, asOf, []string{"600519.SH"}),
	}
	srv := up.server(t)

	_, err := NewCalibrationReader(srv.URL, srv.Client()).Fetch(t.Context(), calibrationTestHash)
	if !errors.Is(err, analysis.ErrDependencyUnavailable) {
		t.Fatalf("身份 hash 不符必须 fail-closed：%v", err)
	}
}
