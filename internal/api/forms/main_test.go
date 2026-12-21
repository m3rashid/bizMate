package forms

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"bizMate/infra/test/harness"
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"

	"github.com/google/uuid"
)

var testMux *http.ServeMux

func TestMain(m *testing.M) {
	os.Exit(harness.Main(m, func(env *harness.Env) {
		testMux = http.NewServeMux()
		SetupHTTP("/api/{workspaceId}/forms", testMux)
	}))
}

// testEnv is the harness fixture served through the package's net/http mux.
type testEnv struct {
	*harness.Env
}

func requireEnv(t *testing.T) *testEnv {
	t.Helper()
	return &testEnv{Env: harness.Require(t)}
}

func (e *testEnv) do(t *testing.T, token, method, path string, body any) harness.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	testMux.ServeHTTP(rec, req)
	res := rec.Result()
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return harness.Response{Status: res.StatusCode, Headers: res.Header, Body: parsed, Raw: raw}
}

func (e *testEnv) DoAs(t *testing.T, member harness.Member, method, path string, body any) harness.Response {
	t.Helper()
	return e.do(t, member.Token, method, path, body)
}

func (e *testEnv) Do(t *testing.T, method, path string, body any) harness.Response {
	t.Helper()
	return e.do(t, e.Token, method, path, body)
}

func (e *testEnv) Get(t *testing.T, path string) harness.Response {
	return e.Do(t, http.MethodGet, path, nil)
}

func (e *testEnv) Post(t *testing.T, path string, body any) harness.Response {
	return e.Do(t, http.MethodPost, path, body)
}

// createFormForTest seeds a form owned by the fixture workspace.
func createFormForTest(t *testing.T, env *testEnv) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	active, anonymous, multiple := true, true, true
	if err := env.Queries.CreateForm(context.Background(), repository.CreateFormParams{
		ID: id, WorkspaceID: env.Workspace.ID, CreatedByID: env.User.ID,
		Title: "Harness form", Description: "handler test",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: model.FormBody{
			{ID: "answer", Name: model.Input, Props: map[string]interface{}{"name": "answer", "label": "Answer", "required": false, "labelClassName": "", "descriptionText": ""}},
		},
	}); err != nil {
		t.Fatalf("seed form: %v", err)
	}
	return id
}

// Every workspace route must reject a request without credentials. Public by design and therefore
// excluded: POST /{formId}/{action}, and the CheckAuthButAllowUnauthorized routes (form view,
// anonymous submit, drafts, the responder's own response).
func TestSetupHTTPWorkspaceRoutesBehindAuth(t *testing.T) {
	mux := http.NewServeMux()
	SetupHTTP("/api/{workspaceId}/forms", mux)

	workspaceId := "00000000-0000-0000-0000-000000000001"
	formId := "00000000-0000-0000-0000-000000000002"
	responseId := "00000000-0000-0000-0000-000000000003"
	assetId := "00000000-0000-0000-0000-000000000004"
	noteId := "00000000-0000-0000-0000-000000000005"
	harness.AssertRoutesUnauthorized(t, mux, "/api/"+workspaceId+"/forms", []harness.Route{
		{Method: http.MethodPost, Path: "/create"},
		{Method: http.MethodPost, Path: "/update"},
		{Method: http.MethodGet, Path: "/all"},
		{Method: http.MethodGet, Path: "/analysis/" + formId},
		{Method: http.MethodPost, Path: "/delete/" + formId},
		{Method: http.MethodGet, Path: "/file/" + assetId},
		{Method: http.MethodGet, Path: "/file/" + assetId + "/thumbnail"},
		{Method: http.MethodGet, Path: "/response/" + formId + "/count"},
		{Method: http.MethodGet, Path: "/response/" + formId + "/all"},
		{Method: http.MethodGet, Path: "/response/" + formId + "/" + responseId},
		{Method: http.MethodPost, Path: "/response/" + formId + "/" + responseId + "/delete"},
		{Method: http.MethodPost, Path: "/response/" + formId + "/" + responseId + "/notes"},
		{Method: http.MethodPost, Path: "/response/" + formId + "/" + responseId + "/notes/" + noteId + "/delete"},
		{Method: http.MethodPost, Path: "/response/" + formId + "/" + responseId + "/update"},
	})
}
