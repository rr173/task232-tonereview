package httpapi

import (
	"net/http"
)

// ---------- 说话人处理器 ----------

type createSpeakerReq struct {
	Name string `json:"name"`
	Sex  string `json:"sex"`
}

func (s *Server) handleCreateSpeaker(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req createSpeakerReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	sp, err := s.svc.Field.CreateSpeaker(id, req.Name, req.Sex)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, sp)
}

func (s *Server) handleListSpeakers(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	sps, err := s.svc.Store().ListSpeakers(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": sps})
}

func (s *Server) handleRecomputeBaseline(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	bl, err := s.svc.Normal.RecomputeBaseline(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bl)
}


