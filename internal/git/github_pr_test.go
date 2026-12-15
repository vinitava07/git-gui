package git

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestGitHubRemoteRepository(t *testing.T) {
	for _, input := range []string{"https://github.com/Ramo/project.git", "git@github.com:Ramo/project.git", "ssh://git@github.com/Ramo/project"} {
		repo, ok := githubRemoteRepository(input)
		if !ok || repo.slug() != "Ramo/project" {
			t.Fatalf("unexpected repository for %q: %v, %t", input, repo, ok)
		}
	}
	for _, input := range []string{"https://github.com.example/Ramo/project", "https://github.com/Ramo/project/extra", "https://example.org/github.com/Ramo/project"} {
		if _, ok := githubRemoteRepository(input); ok {
			t.Fatalf("unexpected GitHub remote: %q", input)
		}
	}
}

func TestGitHubPullRequestUsesForkParentAndPRHead(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected request method %s", r.Method)
		}
		switch r.URL.Path {
		case "/repos/alice/project/pulls":
			fmt.Fprint(w, "[]")
		case "/repos/alice/project":
			fmt.Fprint(w, `{"parent":{"full_name":"team/project"}}`)
		case "/repos/team/project/pulls":
			if r.URL.Query().Get("head") != "alice:feature/test" || r.URL.Query().Get("state") != "open" {
				t.Errorf("unexpected PR query: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `[{"number":12,"head":{"sha":"pr-head","repo":{"full_name":"alice/project"}}}]`)
		case "/repos/team/project/actions/runs":
			if r.URL.Query().Get("head_sha") != "pr-head" || r.URL.Query().Get("event") != "pull_request" {
				t.Errorf("unexpected workflow query: %s", r.URL.RawQuery)
			}
			fmt.Fprint(w, `{"workflow_runs":[{"workflow_id":1,"run_number":3,"status":"in_progress","pull_requests":[{"number":12}]}]}`)
		default:
			t.Errorf("unexpected endpoint: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	api := githubAPI{client: server.Client(), base: server.URL}
	got, err := api.pullRequest(context.Background(), githubRepository{"alice", "project"}, "feature/test")
	if err != nil || !got.Supported || got.Number != 12 || got.Pipeline != "Running" || got.URL != "https://github.com/team/project/pull/12" {
		t.Fatalf("unexpected PR status: %+v, %v", got, err)
	}
}

func TestGitHubPipelineUsesLatestRunPerWorkflow(t *testing.T) {
	runs := []githubWorkflowRun{
		{WorkflowID: 1, RunNumber: 8, Status: "completed", Conclusion: "failure"},
		{WorkflowID: 1, RunNumber: 9, Status: "completed", Conclusion: "success"},
	}
	if got := githubPipeline(runs); got != "Passed" {
		t.Fatalf("old failure should not replace the latest success: %s", got)
	}
	runs = append(runs, githubWorkflowRun{WorkflowID: 2, RunNumber: 1, Status: "queued"})
	if got := githubPipeline(runs); got != "Queued" {
		t.Fatalf("pending workflow should prevent a passing verdict: %s", got)
	}
}
