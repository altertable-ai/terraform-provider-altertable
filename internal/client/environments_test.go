package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateEnvironmentPostsAndDecodes(t *testing.T) {
	var gotMethod, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"environment":{"id":"env_1","slug":"prod","name":"Production","cloud_provider":"aws","cloud_provider_region":"eu-west-1","ai_provider":"default","ai_provider_aws_bedrock_region":null,"storage_provider":"s3","storage_region":"eu-west-1","storage_r2_jurisdiction":null}}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	env, err := c.CreateEnvironment(context.Background(), CreateEnvironmentRequest{
		Name: "Production", CloudProvider: "aws", CloudProviderAWSRegion: "eu-west-1",
		AIProvider: "default", StorageProvider: "s3", StorageS3Region: "eu-west-1",
	})
	if err != nil {
		t.Fatalf("err: %s", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/environments" {
		t.Errorf("%s %s", gotMethod, gotPath)
	}
	if !contains(gotBody, `"cloud_provider_aws_region":"eu-west-1"`) {
		t.Errorf("body = %s", gotBody)
	}
	for _, want := range []string{`"ai_provider":"default"`, `"storage_provider":"s3"`, `"storage_s3_region":"eu-west-1"`} {
		if !contains(gotBody, want) {
			t.Errorf("body = %s, want %s", gotBody, want)
		}
	}
	if contains(gotBody, "storage_r2") || contains(gotBody, "bedrock") {
		t.Errorf("body = %s, unset optional fields must be omitted", gotBody)
	}
	if env.StorageProvider != "s3" || env.StorageRegion != "eu-west-1" || env.StorageR2Jurisdiction != "" || env.AIProvider != "default" {
		t.Errorf("env = %+v", env)
	}
	if env.ID != "env_1" || env.CloudProvider != "aws" {
		t.Errorf("env = %+v", env)
	}
}

func TestGetEnvironmentUsesPathAndDeleteSends(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		_, _ = io.WriteString(w, `{"environment":{"id":"env_1","slug":"prod","name":"P"}}`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "k", "test")
	if _, err := c.GetEnvironment(context.Background(), "prod"); err != nil {
		t.Fatalf("get: %s", err)
	}
	if err := c.DeleteEnvironment(context.Background(), "env_1"); err != nil {
		t.Fatalf("delete: %s", err)
	}
	if paths[0] != "GET /environments/prod" || paths[1] != "DELETE /environments/env_1" {
		t.Errorf("paths = %v", paths)
	}
}

func contains(s, sub string) bool { return len(s) >= len(sub) && (indexOf(s, sub) >= 0) }
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
