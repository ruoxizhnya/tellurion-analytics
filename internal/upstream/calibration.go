package upstream

// E-V06-2 的校准取数适配器（设计 §1 V-06「校准取数落点」，2026-12-01 补记）。
//
// 它消费 data 现有的三面，**不要求 data 新增接口**：
//
//	1. `GET /datasets/{hash}/identity`：登记即事实。404
//	   `dataset_identity_not_registered` ⇒ 明确错误，不复用、不反推版本；
//	   `data_version_registered=false` ⇒ 明确错误；
//	   `pit_eligible=false` ⇒ 拒绝（指数成分历史不可还原）。
//	2. `GET /datasets/{hash}`：进程内缓存。重启后这里必然 404
//	   `snapshot_not_found` —— 这不是「没有数据」，必须改走第 3 步。
//	3. `GET /datasets/{hash}/export`：内容寻址 + 逐行 PIT。取到的行仍要
//	   逐行 `visible_at <= as_of` 校验（fail-visible）。
//
// 口径纪律：本适配器与 `BenchmarkReader` 是两条不同的读面 —— 后者是
// 「单 code + basis」的 benchmark 语义，不得拿它冒充校准收益序列。

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"tellurion-analytics/internal/analysis"
)

// data 身份面的 404 契约 code（`tellurion-data:internal/serving` 的错误码表）。
const codeDatasetIdentityNotRegistered = "dataset_identity_not_registered"

// codeSnapshotNotFound 是 `/datasets/{hash}` 的 404 契约 code。
const codeSnapshotNotFound = "snapshot_not_found"

// CalibrationReader 实现 analysis.CalibrationDatasetReader。
type CalibrationReader struct {
	base   string
	client *http.Client
	token  string
}

var _ analysis.CalibrationDatasetReader = (*CalibrationReader)(nil)

// NewCalibrationReader 构造不带凭证的校准读取适配器（回环 + 无 secret 的开发态）。
func NewCalibrationReader(base string, client *http.Client) *CalibrationReader {
	return NewCalibrationReaderWithToken(base, client, "")
}

// NewCalibrationReaderWithToken 构造带服务间凭证的校准读取适配器。
//
// data 的 `/datasets/*` 要 viewer 角色，service-to-service 必须带 Bearer。
func NewCalibrationReaderWithToken(base string, client *http.Client, token string) *CalibrationReader {
	return &CalibrationReader{
		base:   strings.TrimRight(base, "/"),
		client: clientOr(client),
		token:  strings.TrimSpace(token),
	}
}

// calibrationIdentityBody 是 `/datasets/{hash}/identity` 的响应投影。
type calibrationIdentityBody struct {
	Identity struct {
		Hash        string `json:"dataset_snapshot_hash"`
		DataVersion string `json:"data_version"`
		Components  struct {
			Universe        []string `json:"universe"`
			Frequency       string   `json:"frequency"`
			AdjustmentBasis string   `json:"adjustment_basis"`
		} `json:"components"`
		Sampling struct {
			Rows    int64  `json:"rows"`
			Symbols int    `json:"symbols"`
			Digest  string `json:"digest"`
		} `json:"sampling"`
	} `json:"identity"`
	DataVersionRegistered bool      `json:"data_version_registered"`
	AsOf                  time.Time `json:"as_of"`
	ResolvedAt            time.Time `json:"resolved_at"`
	PITEligible           bool      `json:"pit_eligible"`
}

// calibrationDatasetBody 同时覆盖 `/datasets/{hash}`（hash）与
// `/datasets/{hash}/export`（dataset_hash）两种响应；两边的 metadata 同源。
type calibrationDatasetBody struct {
	Hash                  string    `json:"hash"`
	DatasetHash           string    `json:"dataset_hash"`
	Format                string    `json:"format"`
	AsOf                  time.Time `json:"as_of"`
	DataVersionRegistered bool      `json:"data_version_registered"`
	Metadata              struct {
		DataVersion     string    `json:"data_version"`
		AsOf            time.Time `json:"as_of"`
		Frequency       string    `json:"frequency"`
		AdjustmentBasis string    `json:"adjustment_basis"`
	} `json:"metadata"`
	Bars map[string][]calibrationBar `json:"bars"`
}

// calibrationBar 是 data bar 的投影（只取校准需要的三列）。
type calibrationBar struct {
	Symbol    string    `json:"symbol"`
	Date      time.Time `json:"date"`
	Close     float64   `json:"close"`
	VisibleAt time.Time `json:"visible_at"`
}

// getJSON 发一次 GET 并解码；404 时返回契约 code（不当作通用错误）。
func (r *CalibrationReader) getJSON(ctx context.Context, endpoint string, dst any) (http.Header, string, error) {
	ctx, cancel := boundedContext(ctx)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", fmt.Errorf("%w: build calibration request: %v", analysis.ErrDependencyUnavailable, err)
	}
	applyAuth(req, r.token)
	resp, err := r.client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("%w: calibration request %s: %v", analysis.ErrDependencyUnavailable, endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusNotFound {
		var body struct {
			Code  string `json:"code"`
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 512)).Decode(&body)
		return resp.Header, body.Code, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("%w: calibration upstream %s: %s",
			analysis.ErrDependencyUnavailable, resp.Status, readErrorBody(resp.Body))
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(dst); err != nil {
		return nil, "", fmt.Errorf("%w: decode calibration response: %v", analysis.ErrDependencyUnavailable, err)
	}
	return resp.Header, "", nil
}

// Fetch 按 dataset_snapshot_hash 取回校准快照。
//
// 顺序不可交换：先身份、再快照、最后 export。身份不成立就停 —— 拿快照响应
// 去反推「应该是哪一版」正是设计 V-06 段禁止的动作。
func (r *CalibrationReader) Fetch(ctx context.Context, hash string) (analysis.CalibrationDataset, error) {
	trimmed := strings.TrimSpace(hash)
	if trimmed == "" {
		return analysis.CalibrationDataset{}, fmt.Errorf("%w: dataset hash is empty", analysis.ErrDatasetIdentityNotRegistered)
	}

	var identity calibrationIdentityBody
	_, code, err := r.getJSON(ctx, joinURL(r.base, "/datasets/"+url.PathEscape(trimmed)+"/identity"), &identity)
	if err != nil {
		return analysis.CalibrationDataset{}, err
	}
	if code != "" {
		if code == codeDatasetIdentityNotRegistered {
			return analysis.CalibrationDataset{}, fmt.Errorf("%w: %s", analysis.ErrDatasetIdentityNotRegistered, trimmed)
		}
		return analysis.CalibrationDataset{}, fmt.Errorf("%w: identity for %s returned 404 %q",
			analysis.ErrDependencyUnavailable, trimmed, code)
	}
	if identity.Identity.Hash != trimmed {
		return analysis.CalibrationDataset{}, fmt.Errorf("%w: identity face returned %q for %q",
			analysis.ErrDependencyUnavailable, identity.Identity.Hash, trimmed)
	}
	if err := checkIdentity(identity); err != nil {
		return analysis.CalibrationDataset{}, err
	}

	body, source, exportID, exportSHA, err := r.fetchBars(ctx, trimmed)
	if err != nil {
		return analysis.CalibrationDataset{}, err
	}
	if err := checkBodyMatchesIdentity(body, identity, source); err != nil {
		return analysis.CalibrationDataset{}, err
	}
	bars, rows, err := buildCalibrationBars(body.Bars, identity.AsOf)
	if err != nil {
		return analysis.CalibrationDataset{}, err
	}
	if rows == 0 {
		return analysis.CalibrationDataset{}, &analysis.IncompleteError{
			Missing: "dataset_rows",
			Detail:  fmt.Sprintf("快照 %s 在窗口内没有任何可见行（不把「没有行」当空数据继续算）", trimmed),
		}
	}

	return analysis.CalibrationDataset{
		SnapshotHash:          trimmed,
		DataVersion:           identity.Identity.DataVersion,
		DataVersionRegistered: identity.DataVersionRegistered,
		AsOf:                  identity.AsOf.UTC(),
		ResolvedAt:            identity.ResolvedAt.UTC(),
		PITEligible:           identity.PITEligible,
		Universe:              append([]string(nil), identity.Identity.Components.Universe...),
		Frequency:             body.Metadata.Frequency,
		AdjustmentBasis:       body.Metadata.AdjustmentBasis,
		Sampling: analysis.CalibrationSampling{
			Rows:    identity.Identity.Sampling.Rows,
			Symbols: identity.Identity.Sampling.Symbols,
			Digest:  identity.Identity.Sampling.Digest,
		},
		Source:       source,
		ExportID:     exportID,
		ExportSHA256: exportSHA,
		Bars:         bars,
	}, nil
}

// checkIdentity 落实「身份不成立就不开工」。
func checkIdentity(identity calibrationIdentityBody) error {
	switch {
	case strings.TrimSpace(identity.Identity.DataVersion) == "":
		return fmt.Errorf("%w: identity carries an empty data_version", analysis.ErrDatasetIdentityUnregistered)
	case !identity.DataVersionRegistered:
		return fmt.Errorf("%w: %s", analysis.ErrDatasetIdentityUnregistered, identity.Identity.Hash)
	case identity.AsOf.IsZero():
		return &analysis.IncompleteError{Missing: "as_of", Detail: "身份面没有可见上界，无法证明 PIT"}
	case !identity.PITEligible:
		return fmt.Errorf("%w: %s", analysis.ErrDatasetNotPITEligible, identity.Identity.Hash)
	}
	return nil
}

// fetchBars 先取进程内快照；取不到（重启后缓存为空）改走内容寻址导出。
func (r *CalibrationReader) fetchBars(ctx context.Context, hash string) (calibrationDatasetBody, string, string, string, error) {
	var snapshot calibrationDatasetBody
	_, code, err := r.getJSON(ctx, joinURL(r.base, "/datasets/"+url.PathEscape(hash)), &snapshot)
	if err == nil && code == "" {
		return snapshot, "snapshot", "", "", nil
	}
	if err != nil {
		return calibrationDatasetBody{}, "", "", "", err
	}
	if code != codeSnapshotNotFound {
		return calibrationDatasetBody{}, "", "", "", fmt.Errorf("%w: snapshot %s returned 404 %q",
			analysis.ErrDependencyUnavailable, hash, code)
	}

	var exported calibrationDatasetBody
	header, exportCode, exportErr := r.getJSON(ctx, joinURL(r.base, "/datasets/"+url.PathEscape(hash)+"/export"), &exported)
	if exportErr != nil {
		return calibrationDatasetBody{}, "", "", "", &analysis.IncompleteError{
			Missing: "dataset_snapshot",
			Detail:  fmt.Sprintf("快照 404 后 export 也失败：%v", exportErr),
		}
	}
	if exportCode != "" {
		return calibrationDatasetBody{}, "", "", "", &analysis.IncompleteError{
			Missing: "dataset_snapshot",
			Detail:  fmt.Sprintf("快照与 export 都取不到（export 404 %q）；不把「取不到」当空数据", exportCode),
		}
	}
	return exported, "export", header.Get("X-Export-Id"), header.Get("X-Export-SHA256"), nil
}

// checkBodyMatchesIdentity 逐项对账身份面与取回的正文。
func checkBodyMatchesIdentity(body calibrationDatasetBody, identity calibrationIdentityBody, source string) error {
	hash := body.Hash
	if source == "export" {
		if body.DatasetHash != identity.Identity.Hash {
			return fmt.Errorf("%w: export dataset_hash %q ≠ identity %q",
				analysis.ErrDependencyUnavailable, body.DatasetHash, identity.Identity.Hash)
		}
		hash = body.DatasetHash
	}
	if hash != identity.Identity.Hash {
		return fmt.Errorf("%w: %s response hash %q ≠ identity %q",
			analysis.ErrDependencyUnavailable, source, hash, identity.Identity.Hash)
	}
	if body.Metadata.DataVersion != identity.Identity.DataVersion {
		return fmt.Errorf("%w: %s data_version %q ≠ identity %q",
			analysis.ErrDependencyUnavailable, source, body.Metadata.DataVersion, identity.Identity.DataVersion)
	}
	if !body.Metadata.AsOf.Equal(identity.AsOf) {
		return fmt.Errorf("%w: %s as_of %s ≠ identity %s",
			analysis.ErrDependencyUnavailable, source, body.Metadata.AsOf.Format(time.RFC3339), identity.AsOf.Format(time.RFC3339))
	}
	if source == "export" && !body.DataVersionRegistered {
		return fmt.Errorf("%w: export reports data_version_registered=false", analysis.ErrDatasetIdentityUnregistered)
	}
	return nil
}

// buildCalibrationBars 逐行验 PIT 并按日期排序。
//
// 缺 symbol 不补零：正文里没有的 symbol 就不出现在结果里；票池全集由身份面
// 的 `universe` 记录，调用方据此点名「窗口内无行」。
func buildCalibrationBars(bars map[string][]calibrationBar, asOf time.Time) (map[string][]analysis.CalibrationBar, int64, error) {
	out := make(map[string][]analysis.CalibrationBar, len(bars))
	var rows int64
	symbols := make([]string, 0, len(bars))
	for symbol := range bars {
		symbols = append(symbols, symbol)
	}
	sort.Strings(symbols)
	for _, symbol := range symbols {
		series := bars[symbol]
		converted := make([]analysis.CalibrationBar, 0, len(series))
		for _, bar := range series {
			if bar.VisibleAt.IsZero() {
				return nil, 0, fmt.Errorf("%w: %s at %s has no visible_at",
					analysis.ErrCalibrationPITViolation, symbol, bar.Date.Format(time.RFC3339))
			}
			if bar.VisibleAt.After(asOf) {
				return nil, 0, fmt.Errorf("%w: %s visible_at %s is after as_of %s",
					analysis.ErrCalibrationPITViolation, symbol,
					bar.VisibleAt.Format(time.RFC3339), asOf.Format(time.RFC3339))
			}
			converted = append(converted, analysis.CalibrationBar{
				Date:      bar.Date.UTC(),
				Close:     bar.Close,
				VisibleAt: bar.VisibleAt.UTC(),
			})
		}
		sort.SliceStable(converted, func(i, j int) bool { return converted[i].Date.Before(converted[j].Date) })
		out[symbol] = converted
		rows += int64(len(converted))
	}
	return out, rows, nil
}
