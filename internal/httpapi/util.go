package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"

	"task232-tonereview/internal/service"
)

// fmtSscan 解析字符串为整数（ID 解析用）。
func fmtSscan(s string, v *int64) (int, error) {
	return fmt.Sscanf(s, "%d", v)
}

// fail 输出领域错误映射后的 HTTP 响应。
func fail(w http.ResponseWriter, err error) {
	status, msg := service.ModelErrToHTTP(err)
	writeJSON(w, status, map[string]string{"error": msg})
}

// batchID 取路径批次 id。
func batchID(r *http.Request) (int64, error) {
	return pathID(r, "id")
}

// ---------- 健康 ----------

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	check, err := s.svc.SelfCheck()
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, check)
}

// ensure json import used
var _ = json.Valid
