package git

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func TestActionsRequests(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/storage" {
			if r.Header.Get("Authorization") != "" {
				t.Error("credential reached download host")
			}
			fmt.Fprint(w, "file contents")
			return
		}
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("missing credential")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /repos/a/b/actions/runs":
			fmt.Fprint(w, `{"total_count":1,"workflow_runs":[{"id":42,"run_number":10,"head_branch":"main"}]}`)
		case "GET /repos/a/b/actions/workflows":
			fmt.Fprint(w, `{"workflows":[{"id":42,"name":"CI","state":"active"}]}`)
		case "GET /repos/a/b/actions/runs/42/jobs":
			fmt.Fprint(w, `{"jobs":[{"id":42,"name":"Test"}]}`)
		case "GET /repos/a/b/actions/runs/42/artifacts":
			fmt.Fprint(w, `{"artifacts":[{"id":42,"name":"build"}]}`)
		case "GET /repos/a/b/actions/jobs/42/logs", "GET /repos/a/b/actions/artifacts/42/zip":
			http.Redirect(w, r, "https://"+r.Host+"/storage", 302)
		case "POST /repos/a/b/actions/workflows/42/dispatches":
			data, _ := io.ReadAll(r.Body)
			if string(data) != `{"inputs":{"env":"dev"},"ref":"topic"}` {
				t.Error(string(data))
			}
			w.WriteHeader(200)
		case "POST /repos/a/b/actions/runs/42/cancel", "POST /repos/a/b/actions/runs/42/rerun", "POST /repos/a/b/actions/runs/42/rerun-failed-jobs":
			w.WriteHeader(202)
		case "PUT /repos/a/b/actions/workflows/42/enable", "PUT /repos/a/b/actions/workflows/42/disable":
			w.WriteHeader(204)
		default:
			t.Error(r.Method, r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = githubHTTP.CheckRedirect
	api := githubAPI{client: client, base: server.URL, token: "test"}
	for _, kind := range []string{"runs", "workflows", "details", "logs", "download", "dispatch", "enable", "disable", "cancel", "rerun", "rerun-failed-jobs"} {
		r, err := api.actions(ctx, "a/b", ActionsRequest{Kind: kind, ID: 42, Ref: "topic", Inputs: `{"env":"dev"}`, Folder: t.TempDir()})
		if err != nil {
			t.Fatal(kind, err)
		}
		switch kind {
		case "runs":
			if len(r.Runs) != 1 || r.Runs[0].Number != 10 {
				t.Fatal(r)
			}
		case "workflows":
			if len(r.Workflows) != 1 {
				t.Fatal(r)
			}
		case "details":
			if len(r.Jobs) != 1 || len(r.Artifacts) != 1 {
				t.Fatal(r)
			}
		case "logs":
			if r.Log != "file contents" {
				t.Fatal(r)
			}
		case "download":
			if content, err := os.ReadFile(r.File); err != nil || string(content) != "file contents" {
				t.Fatal(err)
			}
		}
	}
	if _, err := api.actions(ctx, "a/b", ActionsRequest{Kind: "dispatch", ID: 42, Ref: "main", Inputs: "bad"}); err == nil {
		t.Fatal("invalid inputs accepted")
	}
}
