package httpapi

import (
	"net/http"
	"task232-tonereview/internal/model"
)

// ---------- 片段处理器 ----------

type f0Point struct {
	TimeMS int64   `json:"time_ms"`
	F0Hz   float64 `json:"f0_hz"`
}

type createUtteranceReq struct {
	SpeakerID int64     `json:"speaker_id"`
	Segment   string    `json:"segment"`
	Gloss     string    `json:"gloss"`
	ToneLabel string    `json:"tone_label"`
	Samples   []f0Point `json:"samples"`
}

func (s *Server) handleCreateUtterance(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req createUtteranceReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request: " + err.Error()})
		return
	}
	samples := make([]model.F0Sample, 0, len(req.Samples))
	for _, p := range req.Samples {
		samples = append(samples, model.F0Sample{TimeMS: p.TimeMS, F0Hz: p.F0Hz})
	}
	u, err := s.svc.Field.CreateUtterance(id, req.SpeakerID, req.Segment, req.Gloss, req.ToneLabel, samples)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, s.svc.DigestResult(u))
}

func (s *Server) handleListUtterances(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	speakerID, _ := parseID(r.URL.Query().Get("speaker_id"))
	us, err := s.svc.Store().ListUtterances(id, speakerID)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": us})
}

func (s *Server) handleGetUtterance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	u, err := s.svc.Store().GetUtterance(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type transitionUtteranceReq struct {
	State string `json:"state"`
}

func (s *Server) handleTransitionUtterance(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req transitionUtteranceReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	u, err := s.svc.Field.TransitionUtterance(id, req.State)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

type saveF0Req struct {
	Samples []f0Point `json:"samples"`
}

func (s *Server) handleSaveF0(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req saveF0Req
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	samples := make([]model.F0Sample, 0, len(req.Samples))
	for _, p := range req.Samples {
		samples = append(samples, model.F0Sample{TimeMS: p.TimeMS, F0Hz: p.F0Hz})
	}
	if err := s.svc.Store().SaveF0Samples(id, samples); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "utterance_id": id, "count": len(samples)})
}


