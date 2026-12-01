package spaces

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentPreviewUsesCompiledBuildAndReadOnlyLiveData(t *testing.T) {
	s, _ := testStore(t)
	v, err := s.Create(t.Context(), "Preview", "agent", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Prepare(t.Context(), v.ID, source, "")
	if err != nil || b.Status != "ready" {
		t.Fatalf("%+v %v", b, err)
	}
	server := httptest.NewServer(s.AgentPreviewHandler())
	defer server.Close()
	get := func(path string, status int) string {
		t.Helper()
		r, err := server.Client().Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(r.Body)
		if r.StatusCode != status {
			t.Fatalf("GET %s: %d %s", path, r.StatusCode, body)
		}
		return string(body)
	}
	path := "/preview/" + v.ID
	get(path, 404) // A ready candidate does not silently become published.
	html := get(path+"?buildId="+b.ID, 200)
	encoded, _ := json.Marshal(MediaDocument(b.HTML, server.URL+"/v1/spaces/"+v.ID+"/assets/", "", true))
	if !strings.Contains(html, string(encoded)) || !strings.Contains(html, `sandbox="allow-scripts allow-forms"`) {
		t.Fatal("preview did not embed the actual sandboxed compiled document")
	}
	if _, err = s.PublishBuild(t.Context(), v.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	get(path, 200)
	read := func(method string) map[string]json.RawMessage {
		t.Helper()
		r, err := server.Client().Post(server.URL+path+"/read", "application/json", strings.NewReader(`{"channel":"go-bot-space","id":"request","method":"`+method+`","args":{"value":{"note":"bad"}}}`))
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var reply map[string]json.RawMessage
		if err = json.NewDecoder(r.Body).Decode(&reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	if _, err = s.WriteData(t.Context(), v.ID, Data{Value: json.RawMessage(`{"note":"current"}`)}); err != nil {
		t.Fatal(err)
	}
	if reply := read("data.read"); !strings.Contains(string(reply["value"]), "current") {
		t.Fatalf("not live: %s", reply)
	}
	for _, method := range []string{"data.write", "records.patch", "actions.invoke", "actionRuns.approve", ""} {
		if reply := read(method); string(reply["code"]) != `"read_only"` {
			t.Fatalf("mutation accepted: %s %s", method, reply)
		}
	}
	data, _ := s.ReadData(t.Context(), v.ID)
	if string(data.Value) != `{"note":"current"}` {
		t.Fatal("preview mutated data")
	}
	for _, test := range []struct{ host, origin, remote string }{
		{"evil.example:80", "", "127.0.0.1:1234"},
		{"127.0.0.1:1234", "https://evil.example", "127.0.0.1:1234"},
		{"127.0.0.1:1234", "", "192.0.2.1:1234"},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://"+test.host+path, nil)
		r.RemoteAddr = test.remote
		r.Header.Set("Origin", test.origin)
		w := httptest.NewRecorder()
		s.AgentPreviewHandler().ServeHTTP(w, r)
		if w.Code != 404 {
			t.Fatalf("untrusted request accepted: %+v", test)
		}
	}
}
