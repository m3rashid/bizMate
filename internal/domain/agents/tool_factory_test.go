package agents

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"bizMate/internal/data/repository"
	"bizMate/internal/services/permissions"
	"bizMate/internal/services/taskcore"

	"github.com/google/uuid"
)

type echoInput struct {
	Name string `json:"name"`
}

type echoOutput struct {
	Greeting string `json:"greeting"`
}

func TestNewToolBindsOperation(t *testing.T) {
	called := false
	actorSeen := uuid.Nil

	tool := NewTool("test.echo", func(_ context.Context, _ *repository.Queries, actor permissions.Actor, in echoInput) (echoOutput, error) {
		called = true
		actorSeen = actor.UserID
		return echoOutput{Greeting: "hi " + in.Name}, nil
	}, ToolOptions[echoInput, echoOutput]{
		Schema:  json.RawMessage(`{"type":"object"}`),
		Summary: func(out echoOutput) string { return out.Greeting },
		Link:    func(in echoInput, _ echoOutput) string { return "/echo/" + in.Name },
		Prepare: func(in *echoInput, env ToolEnv) {
			if env.RunID != uuid.Nil {
				in.Name += "-prepared"
			}
		},
	})

	userId := uuid.New()
	workspaceId := uuid.New()
	result, err := tool.Handler(context.Background(), ToolEnv{
		Actor: permissions.Actor{UserID: userId, WorkspaceID: workspaceId},
		RunID: uuid.New(),
	}, json.RawMessage(`{"name":"x"}`))
	if err != nil {
		t.Fatalf("handler error = %v", err)
	}
	if !called || actorSeen != userId {
		t.Fatalf("operation not called with the actor: called=%v actor=%s", called, actorSeen)
	}
	if result.Content != "hi x-prepared" {
		t.Fatalf("summary = %q", result.Content)
	}
	if out, ok := result.Data.(echoOutput); !ok || out.Greeting != "hi x-prepared" {
		t.Fatalf("data = %+v", result.Data)
	}
	wantLink := "/app/" + workspaceId.String() + "/echo/x-prepared"
	if result.Link != wantLink {
		t.Fatalf("link = %q, want %q", result.Link, wantLink)
	}
	if !strings.Contains(result.ModelContent(), "Link: "+wantLink) {
		t.Fatalf("model content %q is missing the link", result.ModelContent())
	}

	if _, err := tool.Handler(context.Background(), ToolEnv{}, json.RawMessage(`{`)); err != ErrInvalidInput {
		t.Fatalf("bad input error = %v, want ErrInvalidInput", err)
	}
}

// TestCreateTaskSchemaMatchesServiceInput is the drift guard: the model-visible schema must expose every service field.
func TestCreateTaskSchemaMatchesServiceInput(t *testing.T) {
	tool, ok := NewRegistry(CreateTools()...).Get("tasks.create")
	if !ok {
		t.Fatal("tasks.create is not registered")
	}

	var schema struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(tool.InputSchema, &schema); err != nil {
		t.Fatalf("schema is not valid json: %v", err)
	}

	// provenance is set by the transport, not offered to the model
	internalFields := map[string]bool{"source_type": true, "source_id": true}

	inputType := reflect.TypeOf(taskcore.CreateInput{})
	for i := 0; i < inputType.NumField(); i++ {
		tag := strings.Split(inputType.Field(i).Tag.Get("json"), ",")[0]
		if tag == "" || tag == "-" || internalFields[tag] {
			continue
		}
		if _, exists := schema.Properties[tag]; !exists {
			t.Fatalf("service field %q is missing from the tool schema", tag)
		}
	}
}
