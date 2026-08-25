package httpapi

import (
	"net/http"
)

// ---------- 对立处理器 ----------

func (s *Server) handleGenerateOppositions(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	opps, err := s.svc.Analyze.GenerateOppositions(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": opps, "count": len(opps)})
}

func (s *Server) handleListOppositions(w http.ResponseWriter, r *http.Request) {
	id, err := batchID(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	state := r.URL.Query().Get("state")
	opps, err := s.svc.Store().ListOppositions(id, state)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": opps})
}

func (s *Server) handleGetOpposition(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	o, err := s.svc.Store().GetOpposition(id)
	if err != nil {
		fail(w, err)
		return
	}
	evidence, err := s.svc.Store().ListEvidence(id)
	if err != nil {
		fail(w, err)
		return
	}
	rulings, err := s.svc.Store().ListRulings(id)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"opposition": o,
		"evidence":   evidence,
		"rulings":    rulings,
	})
}

type ruleReq struct {
	Action  string `json:"action"`
	Note    string `json:"note"`
	RuledBy string `json:"ruled_by"`
}

func (s *Server) handleRuleOpposition(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var req ruleReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad request"})
		return
	}
	o, err := s.svc.Ruling.RuleOpposition(id, req.Action, req.Note, req.RuledBy)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}


