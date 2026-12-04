package client

import (
	"context"
	"net/http"
)

func tasksPath(envID string) string { return "/environments/" + envID + "/tasks" }

// GET /environments/{envID}/tasks/{idOrSlug}
func (c *Client) GetTask(ctx context.Context, envID, idOrSlug string) (*Task, error) {
	resp, err := request[TaskResponse](ctx, c, http.MethodGet, tasksPath(envID)+"/"+idOrSlug, nil)
	if err != nil {
		return nil, err
	}
	return &resp.Task, nil
}

// POST /environments/{envID}/tasks
func (c *Client) CreateTask(ctx context.Context, envID string, params CreateTaskRequest) (*Task, error) {
	resp, err := request[TaskResponse](ctx, c, http.MethodPost, tasksPath(envID), params)
	if err != nil {
		return nil, err
	}
	return &resp.Task, nil
}

// PATCH /environments/{envID}/tasks/{id}
func (c *Client) UpdateTask(ctx context.Context, envID, id string, params UpdateTaskRequest) (*Task, error) {
	resp, err := request[TaskResponse](ctx, c, http.MethodPatch, tasksPath(envID)+"/"+id, params)
	if err != nil {
		return nil, err
	}
	return &resp.Task, nil
}

// DELETE /environments/{envID}/tasks/{id}
func (c *Client) DeleteTask(ctx context.Context, envID, id string) error {
	return c.doRequest(ctx, http.MethodDelete, tasksPath(envID)+"/"+id, nil, nil)
}

// PUT /environments/{envID}/tasks/{id}/secrets — replaces every secret of the task: secrets not
// listed are deleted. The response carries the secret names only, never their values.
func (c *Client) ReplaceTaskSecrets(ctx context.Context, envID, id string, secrets []TaskSecret) (*Task, error) {
	if secrets == nil {
		secrets = []TaskSecret{}
	}
	resp, err := request[TaskResponse](ctx, c, http.MethodPut, tasksPath(envID)+"/"+id+"/secrets", replaceTaskSecretsRequest{Secrets: secrets})
	if err != nil {
		return nil, err
	}
	return &resp.Task, nil
}
