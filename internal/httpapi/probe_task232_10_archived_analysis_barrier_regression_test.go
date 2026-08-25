package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/service"
	"task232-tonereview/internal/store"
)

func TestBug10_ArchivedBatchRejectsAnalysisAfterDatabaseReopen(t *testing.T) {
	db := filepath.Join(t.TempDir(), "archive-analysis.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(service.New(st), "", db)
	ts := httptest.NewServer(srv.withMiddleware(srv.mux))
	defer ts.Close()
	postJSON := func(path, body string) *http.Response {
		resp, postErr := http.Post(ts.URL+path, "application/json", bytes.NewBufferString(body))
		if postErr != nil {
			t.Fatal(postErr)
		}
		return resp
	}
	patchJSON := func(path, body string) *http.Response {
		req, reqErr := http.NewRequest(http.MethodPatch, ts.URL+path, bytes.NewBufferString(body))
		if reqErr != nil {
			t.Fatal(reqErr)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, patchErr := http.DefaultClient.Do(req)
		if patchErr != nil {
			t.Fatal(patchErr)
		}
		return resp
	}
	resp := postJSON("/api/batches", `{"code":"B-ARCHIVE-ANALYSIS","title":"archive","language":"lang","researcher":"r"}`)
	var batch model.FieldBatch
	if err := json.NewDecoder(resp.Body).Decode(&batch); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	resp = postJSON("/api/batches/"+itoa(batch.ID)+"/speakers", `{"name":"speaker","sex":""}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("speaker status=%d", resp.StatusCode)
	}
	for _, state := range []string{model.BatchPendingReview, model.BatchPublished} {
		resp = patchJSON("/api/batches/"+itoa(batch.ID)+"/status", `{"state":"`+state+`"}`)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("transition %s status=%d", state, resp.StatusCode)
		}
	}
	resp = postJSON("/api/batches/"+itoa(batch.ID)+"/archive", `{}`)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("archive status=%d", resp.StatusCode)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	srv = New(service.New(st), "", db)
	ts2 := httptest.NewServer(srv.withMiddleware(srv.mux))
	defer ts2.Close()
	resp, err = http.Post(ts2.URL+"/api/batches/"+itoa(batch.ID)+"/oppositions/generate", "application/json", bytes.NewBufferString(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusConflict && resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("archived analysis status=%d, want lifecycle rejection", resp.StatusCode)
	}
	opps, err := st.ListOppositions(batch.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(opps) != 0 {
		t.Fatalf("archived analysis created %d oppositions", len(opps))
	}
}

func itoa(id int64) string {
	return fmt.Sprintf("%d", id)
}
