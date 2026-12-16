package git

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type PullRequestStatus struct {
	Supported bool
	Number    int
	URL       string
	Pipeline  string
}

type githubRepository struct{ owner, name string }

func (r githubRepository) slug() string { return r.owner + "/" + r.name }

var githubRepoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

func githubSlug(slug string) (githubRepository, bool) {
	owner, name, ok := strings.Cut(strings.TrimSuffix(slug, "/"), "/")
	name = strings.TrimSuffix(name, ".git")
	valid := func(part string) bool { return part != "." && part != ".." && githubRepoPart.MatchString(part) }
	return githubRepository{owner, name}, ok && valid(owner) && valid(name)
}

func githubRemoteRepository(raw string) (githubRepository, bool) {
	raw = strings.TrimSpace(raw)
	if suffix, ok := strings.CutPrefix(raw, "git@github.com:"); ok {
		return githubSlug(suffix)
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") ||
		(u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh") {
		return githubRepository{}, false
	}
	return githubSlug(strings.TrimPrefix(u.Path, "/"))
}

func githubBranchTarget(ctx context.Context, root, branch string) (githubRepository, string, bool) {
	trackingRemote, _ := run(ctx, root, "config", "--get", "branch."+branch+".remote")
	trackingRemote = strings.TrimSpace(trackingRemote)
	candidates := []string{trackingRemote, "origin"}
	remotes, _ := run(ctx, root, "remote")
	candidates = append(candidates, strings.Fields(remotes)...)
	seen := make(map[string]bool)
	for _, remote := range candidates {
		if remote == "" || remote == "." || seen[remote] {
			continue
		}
		seen[remote] = true
		raw, err := run(ctx, root, "remote", "get-url", "--", remote)
		if err != nil {
			continue
		}
		repo, ok := githubRemoteRepository(raw)
		if !ok {
			continue
		}
		head := branch
		if remote == trackingRemote {
			merge, _ := run(ctx, root, "config", "--get", "branch."+branch+".merge")
			if target, ok := strings.CutPrefix(strings.TrimSpace(merge), "refs/heads/"); ok && target != "" {
				head = target
			}
		}
		return repo, head, true
	}
	return githubRepository{}, "", false
}

var githubHTTP = &http.Client{
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 4 || req.URL.Scheme != "https" || req.URL.Host != "api.github.com" {
			return http.ErrUseLastResponse
		}
		return nil
	},
}

// GitHubPullRequest only reads GitHub data. Public repository lookups work
// anonymously when the Git credential helper has no GitHub credential.
func GitHubPullRequest(ctx context.Context, root, branch string) (PullRequestStatus, error) {
	repo, head, ok := githubBranchTarget(ctx, root, branch)
	if !ok {
		return PullRequestStatus{}, ctx.Err()
	}
	api := githubClient(ctx, root, repo)
	status, err := api.pullRequest(ctx, repo, head)
	if api.token != "" && errors.Is(err, githubStatusError(http.StatusUnauthorized)) {
		api.token = ""
		return api.pullRequest(ctx, repo, head)
	}
	return status, err
}

func githubClient(ctx context.Context, root string, repo githubRepository) githubAPI {
	credentialURL := "https://github.com/" + repo.slug() + ".git"
	output, _ := runInput(ctx, root, "url="+credentialURL+"\n\n",
		"-c", "credential.interactive=false", "-c", "core.askPass=", "credential", "fill")
	var token string
	for line := range strings.SplitSeq(output, "\n") {
		if value, ok := strings.CutPrefix(line, "password="); ok {
			token = strings.TrimSpace(value)
			break
		}
	}
	return githubAPI{client: githubHTTP, base: "https://api.github.com", token: token}
}

type githubAPI struct {
	client      *http.Client
	base, token string
}

type githubStatusError int

func (e githubStatusError) Error() string { return fmt.Sprintf("GitHub returned HTTP %d.", e) }

func (a githubAPI) get(ctx context.Context, path string, query url.Values, data any) error {
	return a.readContent(ctx, path, query, "application/vnd.github+json", func(body io.Reader) error {
		return json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(data)
	})
}

func (a githubAPI) readContent(ctx context.Context, path string, query url.Values, accept string, read func(io.Reader) error) error {
	address := a.base + "/repos/" + path
	if query != nil {
		address += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	a.authorize(req)
	req.Header.Set("Accept", accept)
	response, err := a.client.Do(req)
	if err != nil {
		return fmt.Errorf("Could not reach GitHub.")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return githubStatusError(response.StatusCode)
	}
	return read(response.Body)
}

func (a githubAPI) authorize(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2026-03-10")
	req.Header.Set("User-Agent", "Ramo")
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
}

type githubPull struct {
	Number int
	Head   struct {
		SHA  string
		Repo struct {
			FullName string `json:"full_name"`
		}
	}
}

func (a githubAPI) findPull(ctx context.Context, base, headRepo githubRepository, branch string) (githubPull, error) {
	var pulls []githubPull
	query := url.Values{"state": {"open"}, "head": {headRepo.owner + ":" + branch}, "per_page": {"100"}}
	err := a.get(ctx, base.slug()+"/pulls", query, &pulls)
	for _, pr := range pulls {
		if pr.Number > 0 && pr.Head.SHA != "" && strings.EqualFold(pr.Head.Repo.FullName, headRepo.slug()) {
			return pr, err
		}
	}
	return githubPull{}, err
}

func (a githubAPI) pullRequest(ctx context.Context, repo githubRepository, branch string) (PullRequestStatus, error) {
	result := PullRequestStatus{Supported: true}
	base := repo
	pull, err := a.findPull(ctx, base, repo, branch)
	if err != nil {
		return result, err
	}
	if pull.Number == 0 {
		// A fork branch may have opened its PR against the parent repository.
		var info struct {
			Parent struct {
				FullName string `json:"full_name"`
			}
		}
		if err := a.get(ctx, repo.slug(), nil, &info); err != nil {
			return result, err
		}
		if parent, ok := githubSlug(info.Parent.FullName); ok {
			base = parent
			pull, err = a.findPull(ctx, base, repo, branch)
			if err != nil {
				return result, err
			}
		}
	}
	if pull.Number == 0 {
		return result, nil
	}
	result.Number = pull.Number
	result.URL = fmt.Sprintf("https://github.com/%s/pull/%d", base.slug(), pull.Number)
	var runs struct {
		Runs []githubWorkflowRun `json:"workflow_runs"`
	}
	query := url.Values{"event": {"pull_request"}, "head_sha": {pull.Head.SHA}, "per_page": {"100"}}
	if err := a.get(ctx, base.slug()+"/actions/runs", query, &runs); err != nil {
		return result, err
	}
	matching := runs.Runs[:0]
	for _, run := range runs.Runs {
		if len(run.PullRequests) == 0 {
			matching = append(matching, run)
			continue
		}
		for _, candidate := range run.PullRequests {
			if candidate.Number == pull.Number {
				matching = append(matching, run)
				break
			}
		}
	}
	result.Pipeline = githubPipeline(matching)
	return result, nil
}

type githubWorkflowRun struct {
	WorkflowID   int64 `json:"workflow_id"`
	RunNumber    int   `json:"run_number"`
	Status       string
	Conclusion   string
	PullRequests []struct{ Number int } `json:"pull_requests"`
}

func githubPipeline(runs []githubWorkflowRun) string {
	latest := make(map[int64]githubWorkflowRun)
	for _, run := range runs {
		if previous, ok := latest[run.WorkflowID]; !ok || run.RunNumber > previous.RunNumber {
			latest[run.WorkflowID] = run
		}
	}
	var running, pending, failed, canceled, passed bool
	for _, run := range latest {
		switch {
		case run.Status == "in_progress":
			running = true
		case run.Status != "completed":
			pending = true
		case run.Conclusion == "success":
			passed = true
		case run.Conclusion == "cancelled":
			canceled = true
		case run.Conclusion != "skipped" && run.Conclusion != "neutral":
			failed = true
		}
	}
	switch {
	case running:
		return "Running"
	case pending:
		return "Queued"
	case failed:
		return "Failed"
	case canceled:
		return "Canceled"
	case passed:
		return "Passed"
	case len(latest) > 0:
		return "Skipped"
	default:
		return "No PR workflow runs"
	}
}
