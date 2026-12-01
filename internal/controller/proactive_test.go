package controller

import (
	"net/http"
	"strings"
	"testing"
)

func TestHostBusinessErrorsPassThroughWithoutRevisionChecks(t *testing.T) {
	manager := newTestManager(t, "docker", &fakeDriver{}, func(w http.ResponseWriter, r *http.Request) {
		if controlReply(w, r) {
			return
		}
		httpError(w, 409, "model_unavailable")
	})
	if err := manager.CreateAccount(t.Context(), "alice"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Ensure(t.Context(), "alice"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/v1/settings/proactive", "/v1/sessions/00000000-0000-4000-8000-000000000001/messages"} {
		out := controllerCall(manager, "POST", path, "alice", `{}`)
		if out.Code != 409 || !strings.Contains(out.Body.String(), "model_unavailable") {
			t.Fatalf("Host error changed: %d", out.Code)
		}
	}
}
