package httpapi

import (
	"net/http"
)

// ---------- 归一化处理器 ----------

func (s *Server) handleNormalizeBatch(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	n, err := s.svc.Normal.NormalizeBatch(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"normalized": n})
}

func (s *Server) handleNormalized(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	pts, err := s.svc.Normal.NormalizeUtterance(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"utterance_id": id, "points": pts})
}


