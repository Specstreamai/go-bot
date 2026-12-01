package controller

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"net/http"
	"strings"
	"testing"
)

func TestMainStartUsesHostIdentityAndWelcomeLocale(t *testing.T) {
	main := uuid.NewString()
	locale := ""
	m := newTestManager(t, "docker", &fakeDriver{}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/internal/host/sessions/main" {
			var input map[string]string
			if json.NewDecoder(r.Body).Decode(&input) != nil {
				t.Error("invalid main request")
			}
			if input["sessionId"] != "" {
				t.Error("Controller supplied main identity")
			}
			locale = input["locale"]
			writeJSON(w, 200, map[string]string{"mainSessionId": main})
			return
		}
		if !controlReply(w, r) {
			w.WriteHeader(202)
		}
	})
	if err := m.CreateAccount(t.Context(), "first"); err != nil {
		t.Fatal(err)
	}
	record, _ := m.Store.Get(t.Context(), "first")
	b, _ := json.Marshal(record)
	if strings.Contains(string(b), "mainSessionId") {
		t.Fatal("Controller stored main identity")
	}
	for _, language := range []string{"en", "zh-CN", "zh-TW", "es", "ja", "pt-BR", "fr", "de", "ko"} {
		out := controllerCall(m, "POST", "/v1/host/start", "first", fmt.Sprintf(`{"welcomeLocale":%q}`, language))
		if out.Code != 200 || locale != language || !strings.Contains(out.Body.String(), main) {
			t.Fatalf("locale %s: %d", language, out.Code)
		}
	}
	if out := controllerCall(m, "POST", "/v1/host/start", "first", `{"welcomeLocale":"invalid"}`); out.Code != 400 {
		t.Fatal("unsupported welcome locale accepted")
	}
	// The Host is responsible for model errors. The proxy must pass them through.
	if out := controllerCall(m, "POST", "/v1/sessions/"+main+"/messages", "first", `{"content":"hello"}`); out.Code != 202 {
		t.Fatal("Controller still required its own model catalog")
	}
}
