package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"task232-tonereview/internal/service"
	"task232-tonereview/internal/store"
)

func testServer(t *testing.T) (*httptest.Server, func()) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := New(service.New(st), "", "")
	ts := httptest.NewServer(s.withMiddleware(s.mux))
	return ts, func() {
		ts.Close()
		st.Close()
	}
}

func TestReviewPageAndHealthEndpointAreReachable(t *testing.T) {
	ts, cleanup := testServer(t)
	defer cleanup()
	page, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer page.Body.Close()
	body, _ := io.ReadAll(page.Body)
	if page.StatusCode != http.StatusOK || !strings.Contains(string(body), "声调证据复核台") {
		t.Fatalf("unexpected review page: status=%d body=%s", page.StatusCode, body)
	}
	health, err := http.Get(ts.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer health.Body.Close()
	if health.StatusCode != http.StatusOK {
		t.Fatalf("health status=%d", health.StatusCode)
	}
}

func TestCreateBatchEndpointPersistsUserInput(t *testing.T) {
	ts, cleanup := testServer(t)
	defer cleanup()
	resp, err := http.Post(ts.URL+"/api/batches", "application/json", bytes.NewBufferString(`{"code":" web-1 ","title":"Tone field","language":"Hmong","researcher":"Lin"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create status=%d", resp.StatusCode)
	}
	list, err := http.Get(ts.URL + "/api/batches")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	listBody, _ := io.ReadAll(list.Body)
	if !bytes.Contains(listBody, []byte(`"code":"WEB-1"`)) || !bytes.Contains(listBody, []byte(`"title":"Tone field"`)) {
		t.Fatalf("created batch not listed: %s", listBody)
	}
}
