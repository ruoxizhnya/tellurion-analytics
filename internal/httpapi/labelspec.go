package httpapi

// V3.0 M0-01 · LabelSpec owner 纵切的内部 HTTP 面（设计 §7.3）。
//
// 三条端点（不是对外分析面，是 orchestration / agent 的服务间写入与读回）：
//   POST /internal/research/labels
//   GET  /internal/research/labels/{id}/{version}
//   GET  /internal/research/labels/{id}/{version}/caliber
//
// 写面只接受**已算好的 content_hash**；服务端重算不一致即 400 `hash_mismatch`。
// 读面从不解析「最新版本」：路径里 version 是必填的身份。

import (
	"errors"
	"net/http"
	"strings"

	"tellurion-analytics/internal/analysis"
)

func (s *Server) registerLabelSpec(w http.ResponseWriter, r *http.Request) {
	var spec analysis.LabelSpec
	if err := decodeBody(w, r, &spec); err != nil {
		writeLabelSpecDecodeError(w, err)
		return
	}
	view, err := s.svc.RegisterLabelSpec(r.Context(), spec)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) getLabelSpec(w http.ResponseWriter, r *http.Request) {
	view, err := s.svc.GetLabelSpec(r.Context(), r.PathValue("id"), r.PathValue("version"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) getLabelSpecCaliber(w http.ResponseWriter, r *http.Request) {
	caliber, err := s.svc.GetLabelSpecCaliber(r.Context(), r.PathValue("id"), r.PathValue("version"))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, caliber)
}

// writeLabelSpecDecodeError 把严格解码的失败折成 wire 码：
// 未知字段是 `unknown_field`（设计 §3.3），其余按 `invalid_params`。
func writeLabelSpecDecodeError(w http.ResponseWriter, err error) {
	if err != nil && strings.Contains(err.Error(), "unknown field ") {
		writeJSON(w, http.StatusBadRequest, errorBody{
			Error: errors.Join(analysis.ErrLabelSpecUnknownField, err).Error(),
			Code:  "unknown_field",
		})
		return
	}
	writeInvalidParams(w, err)
}
