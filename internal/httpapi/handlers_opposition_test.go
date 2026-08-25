package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"testing"
)

func postOK(t *testing.T, ts *httptest.Server, path, body string) map[string]any {
	t.Helper()
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		t.Fatalf("POST %s status=%d body=%s", path, resp.StatusCode, raw)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

func patchOK(t *testing.T, ts *httptest.Server, path, body string) map[string]any {
	t.Helper()
	req, err := http.NewRequest(http.MethodPatch, ts.URL+path, bytes.NewBufferString(body))
	if err != nil {
		t.Fatalf("PATCH %s: %v", path, err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PATCH %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		t.Fatalf("PATCH %s status=%d body=%s", path, resp.StatusCode, raw)
	}
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return out
}

// seedBatchForOpposition 经 HTTP 种入一个带两声调可用片段与基线的批次，返回批次 id。
func seedBatchForOpposition(t *testing.T, ts *httptest.Server) int64 {
	t.Helper()
	batch := postOK(t, ts, "/api/batches", `{"code":"CONC","title":"concurrent","language":"L","researcher":"R"}`)
	bid := int64(batch["id"].(float64))
	sp := postOK(t, ts, fmt.Sprintf("/api/batches/%d/speakers", bid), `{"name":"SPK","sex":"M"}`)
	sid := int64(sp["id"].(float64))
	// T1 组：两条平直片段
	for i := 0; i < 2; i++ {
		body := fmt.Sprintf(`{"speaker_id":%d,"segment":"ma","gloss":"a","tone_label":"T1","samples":[
			{"time_ms":0,"f0_hz":200},{"time_ms":%d,"f0_hz":202},{"time_ms":%d,"f0_hz":204},{"time_ms":%d,"f0_hz":206}]}`,
			sid, 50+i, 100+i, 150+i)
		u := postOK(t, ts, fmt.Sprintf("/api/batches/%d/utterances", bid), body)
		uid := int64(u["id"].(float64))
		patchOK(t, ts, fmt.Sprintf("/api/utterances/%d/status", uid), `{"state":"usable"}`)
	}
	// T2 组：两条上升片段
	for i := 0; i < 2; i++ {
		body := fmt.Sprintf(`{"speaker_id":%d,"segment":"ma","gloss":"b","tone_label":"T2","samples":[
			{"time_ms":0,"f0_hz":240},{"time_ms":%d,"f0_hz":250},{"time_ms":%d,"f0_hz":260},{"time_ms":%d,"f0_hz":270}]}`,
			sid, 50+i+100, 100+i+100, 150+i+100)
		u := postOK(t, ts, fmt.Sprintf("/api/batches/%d/utterances", bid), body)
		uid := int64(u["id"].(float64))
		patchOK(t, ts, fmt.Sprintf("/api/utterances/%d/status", uid), `{"state":"usable"}`)
	}
	// 重算基线 + 归一化
	postOK(t, ts, fmt.Sprintf("/api/speakers/%d/baseline/recompute", sid), "")
	postOK(t, ts, fmt.Sprintf("/api/batches/%d/normalize", bid), "")
	return bid
}

// TestConcurrentGenerateEndpointReusesSingleRecord 验证多请求并发 POST
// /api/batches/{id}/oppositions/generate 时：每个请求都 200、最终只存在一条规范对立记录。
func TestConcurrentGenerateEndpointReusesSingleRecord(t *testing.T) {
	ts, cleanup := testServer(t)
	defer cleanup()
	bid := seedBatchForOpposition(t, ts)

	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	genPath := "/api/batches/" + strconv.FormatInt(bid, 10) + "/oppositions/generate"
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			resp, err := http.Post(ts.URL+genPath, "application/json", bytes.NewBufferString(`{}`))
			if err != nil {
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				errs <- fmt.Errorf("generate status=%d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent generate endpoint failed: %v", e)
	}

	list, err := http.Get(ts.URL + "/api/batches/" + strconv.FormatInt(bid, 10) + "/oppositions")
	if err != nil {
		t.Fatal(err)
	}
	defer list.Body.Close()
	var got struct {
		Items []struct {
			ID int64 `json:"id"`
		} `json:"items"`
	}
	if err := json.NewDecoder(list.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 {
		t.Fatalf("expected 1 opposition record across concurrent requests, got %d", len(got.Items))
	}
}
