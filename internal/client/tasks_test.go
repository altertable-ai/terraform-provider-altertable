package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

const taskJSON = `{"task":{"id":"tsk_1","slug":"TSK-1","type":"sandboxed_script","active":true,"label_ids":[],"triggers":[],"run_as":{"mode":"creator"},"secret_names":["SECRET_A"],"sandboxed_script":{"script":"./sync.sh"}}}`

func TestTaskCRUDPaths(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.Method {
		case http.MethodPost:
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, taskJSON)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			_, _ = io.WriteString(w, taskJSON)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	ctx := context.Background()
	_, err := c.CreateTask(ctx, "env_1", CreateTaskRequest{RunAs: &TaskRunAs{Mode: "creator"}, AskAI: &AskAITaskConfig{Instructions: "x"}})
	if err != nil {
		t.Fatalf("create: %s", err)
	}
	if _, err := c.GetTask(ctx, "env_1", "TSK-1"); err != nil {
		t.Fatalf("get: %s", err)
	}
	if _, err := c.UpdateTask(ctx, "env_1", "tsk_1", UpdateTaskRequest{Title: "y"}); err != nil {
		t.Fatalf("update: %s", err)
	}
	if _, err := c.ReplaceTaskSecrets(ctx, "env_1", "tsk_1", nil); err != nil {
		t.Fatalf("replace secrets: %s", err)
	}
	if err := c.DeleteTask(ctx, "env_1", "tsk_1"); err != nil {
		t.Fatalf("delete: %s", err)
	}
	want := []string{
		"POST /environments/env_1/tasks",
		"GET /environments/env_1/tasks/TSK-1",
		"PATCH /environments/env_1/tasks/tsk_1",
		"PUT /environments/env_1/tasks/tsk_1/secrets",
		"DELETE /environments/env_1/tasks/tsk_1",
	}
	for i := range want {
		if paths[i] != want[i] {
			t.Errorf("paths[%d] = %q, want %q", i, paths[i], want[i])
		}
	}
}

func TestReplaceTaskSecretsBody(t *testing.T) {
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		_, _ = io.WriteString(w, taskJSON)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	if _, err := c.ReplaceTaskSecrets(context.Background(), "env_1", "tsk_1", []TaskSecret{{Name: "SECRET_A", Value: "v"}}); err != nil {
		t.Fatalf("replace: %s", err)
	}
	if _, err := c.ReplaceTaskSecrets(context.Background(), "env_1", "tsk_1", nil); err != nil {
		t.Fatalf("replace with none: %s", err)
	}
	want := []string{`{"secrets":[{"name":"SECRET_A","value":"v"}]}`, `{"secrets":[]}`}
	for i := range want {
		if bodies[i] != want[i] {
			t.Errorf("body[%d] = %s, want %s", i, bodies[i], want[i])
		}
	}
}

func TestUpdateTaskRequestClearsWithEmptyCollections(t *testing.T) {
	b, err := json.Marshal(UpdateTaskRequest{LabelIDs: &[]string{}, Triggers: &[]TaskTrigger{}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"label_ids":[],"triggers":[]}`
	if string(b) != want {
		t.Errorf("body = %s, want %s", b, want)
	}
}
