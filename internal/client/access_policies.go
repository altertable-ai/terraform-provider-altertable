package client

import (
	"context"
	"net/http"
)

func accessPoliciesPath(envID string) string { return "/environments/" + envID + "/access_policies" }

func accessPolicyBindingPath(envID, accessPolicyID string) string {
	return accessPoliciesPath(envID) + "/" + accessPolicyID + "/binding"
}

// GET /environments/{envID}/access_policies/{idOrSlug}
func (c *Client) GetAccessPolicy(ctx context.Context, envID, idOrSlug string) (*AccessPolicy, error) {
	resp, err := request[AccessPolicyResponse](ctx, c, http.MethodGet, accessPoliciesPath(envID)+"/"+idOrSlug, nil)
	if err != nil {
		return nil, err
	}
	return &resp.AccessPolicy, nil
}

// POST /environments/{envID}/access_policies — the new policy applies to nobody until its binding
// is replaced.
func (c *Client) CreateAccessPolicy(ctx context.Context, envID string, params CreateAccessPolicyRequest) (*AccessPolicy, error) {
	resp, err := request[AccessPolicyResponse](ctx, c, http.MethodPost, accessPoliciesPath(envID), params)
	if err != nil {
		return nil, err
	}
	return &resp.AccessPolicy, nil
}

// PATCH /environments/{envID}/access_policies/{id} — keeps the policy's binding.
func (c *Client) UpdateAccessPolicy(ctx context.Context, envID, id string, params UpdateAccessPolicyRequest) (*AccessPolicy, error) {
	resp, err := request[AccessPolicyResponse](ctx, c, http.MethodPatch, accessPoliciesPath(envID)+"/"+id, params)
	if err != nil {
		return nil, err
	}
	return &resp.AccessPolicy, nil
}

// DELETE /environments/{envID}/access_policies/{id}
func (c *Client) DeleteAccessPolicy(ctx context.Context, envID, id string) error {
	return c.doRequest(ctx, http.MethodDelete, accessPoliciesPath(envID)+"/"+id, nil, nil)
}

// GET /environments/{envID}/access_policies/{accessPolicyID}/binding
func (c *Client) GetAccessPolicyBinding(ctx context.Context, envID, accessPolicyID string) (*AccessPolicyBinding, error) {
	resp, err := request[AccessPolicyBindingResponse](ctx, c, http.MethodGet, accessPolicyBindingPath(envID, accessPolicyID), nil)
	if err != nil {
		return nil, err
	}
	return &resp.AccessPolicyBinding, nil
}

// PUT /environments/{envID}/access_policies/{accessPolicyID}/binding — replaces who the policy
// applies to, subjects included.
func (c *Client) ReplaceAccessPolicyBinding(ctx context.Context, envID, accessPolicyID string, params ReplaceAccessPolicyBindingRequest) (*AccessPolicyBinding, error) {
	resp, err := request[AccessPolicyBindingResponse](ctx, c, http.MethodPut, accessPolicyBindingPath(envID, accessPolicyID), params)
	if err != nil {
		return nil, err
	}
	return &resp.AccessPolicyBinding, nil
}

// DELETE /environments/{envID}/access_policies/{accessPolicyID}/binding — a policy always has a
// binding, so this makes it apply to nobody.
func (c *Client) ResetAccessPolicyBinding(ctx context.Context, envID, accessPolicyID string) error {
	return c.doRequest(ctx, http.MethodDelete, accessPolicyBindingPath(envID, accessPolicyID), nil, nil)
}
