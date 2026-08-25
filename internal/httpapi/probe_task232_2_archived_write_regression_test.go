package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
)

func TestBug02_ExcludedUtteranceCannotAcceptNewF0(t *testing.T) {
	ts, cleanup := testServer(t)
	defer cleanup()
	post := func(path, body string) *http.Response {
		t.Helper()
		resp, err := http.Post(ts.URL+path, "application/json", bytes.NewBufferString(body))
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	var batch map[string]any
	resp := post("/api/batches", `{"code":"B2","title":"write","language":"lang","researcher":"r"}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("batch status=%d", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&batch); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	batchID := int(batch["id"].(float64))
	resp = post("/api/batches/"+itoa(batchID)+"/speakers", `{"name":"speaker","sex":""}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("speaker status=%d", resp.StatusCode)
	}
	var speaker map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&speaker); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	speakerID := int(speaker["id"].(float64))
	resp = post("/api/batches/"+itoa(batchID)+"/utterances", `{"speaker_id":`+itoa(speakerID)+`,"segment":"ma","tone_label":"T1","samples":[{"time_ms":0,"f0_hz":200},{"time_ms":10,"f0_hz":205},{"time_ms":20,"f0_hz":210}]}`)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("utterance status=%d", resp.StatusCode)
	}
	var utterance map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&utterance); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	utteranceID := int(utterance["id"].(float64))
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+"/api/utterances/"+itoa(utteranceID)+"/status", bytes.NewBufferString(`{"state":"excluded"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("exclude status=%d", resp.StatusCode)
	}
	resp = post("/api/utterances/"+itoa(utteranceID)+"/f0", `{"samples":[{"time_ms":0,"f0_hz":220},{"time_ms":10,"f0_hz":225},{"time_ms":20,"f0_hz":230}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("excluded write status=%d, want 400", resp.StatusCode)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
