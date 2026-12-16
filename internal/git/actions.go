package git

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Workflow struct {
	ID                int64
	Name, Path, State string
}

type ActionRun struct {
	ID                              int64
	Name, Status, Conclusion, Event string
	Title                           string    `json:"display_title"`
	Number                          int       `json:"run_number"`
	Branch                          string    `json:"head_branch"`
	Started                         time.Time `json:"run_started_at"`
	Updated                         time.Time `json:"updated_at"`
}
type ActionJob struct {
	ID                       int64
	Name, Status, Conclusion string
}
type Artifact struct {
	Digest  string
	ID      int64
	Name    string
	Expired bool
	Size    int64 `json:"size_in_bytes"`
}
type ActionsRequest struct {
	Digest                          string
	Size                            int64
	Path                            string
	Kind, Repo, Ref, Inputs, Folder string
	ID                              int64
	Page                            int
}
type ActionsResult struct {
	Form                 DispatchForm `json:"-"`
	Repo, Ref, Log, File string
	Runs                 []ActionRun `json:"workflow_runs"`
	Workflows            []Workflow
	Jobs                 []ActionJob
	Artifacts            []Artifact
	Total                int `json:"total_count"`
}

func GitHubActions(ctx context.Context, root, branch string, q ActionsRequest) (ActionsResult, error) {
	repo, ref, ok := githubBranchTarget(ctx, root, branch)
	if !ok {
		return ActionsResult{}, fmt.Errorf("No GitHub.com remote found for this repository.")
	}
	if q.Repo != "" && q.Repo != repo.slug() {
		return ActionsResult{}, fmt.Errorf("GitHub remote changed. Refresh Actions first.")
	}
	api := githubClient(ctx, root, repo)
	result, err := api.actions(ctx, repo.slug(), q)
	result.Repo, result.Ref = repo.slug(), ref
	switch err {
	case githubStatusError(401), githubStatusError(403):
		err = fmt.Errorf("GitHub denied access. Check Actions permissions and API rate limits.")
	case githubStatusError(404):
		err = fmt.Errorf("GitHub could not find this resource. Check repository access and refresh.")
	case githubStatusError(422):
		err = fmt.Errorf("GitHub rejected the request. Check workflow_dispatch, the ref, inputs and run state.")
	}
	return result, err
}

func (a githubAPI) actions(ctx context.Context, repo string, q ActionsRequest) (ActionsResult, error) {
	var result ActionsResult
	base := repo + "/actions/"
	id := strconv.FormatInt(q.ID, 10)
	path := base + "runs/" + id
	page := url.Values{"per_page": {"50"}, "page": {strconv.Itoa(max(1, q.Page))}}
	if q.Kind == "runs" || q.Kind == "workflows" {
		err := a.get(ctx, base+q.Kind, page, &result)
		return result, err
	}
	if q.Kind == "inputs" {
		form, err := a.dispatchForm(ctx, repo, q.Path, q.Ref)
		return ActionsResult{Form: form}, err
	}
	if q.ID <= 0 {
		return result, fmt.Errorf("Select a workflow or run first.")
	}
	method := http.MethodPost
	var body io.Reader
	switch q.Kind {
	case "details":
		jobs, err := actionPages[ActionJob](ctx, a, path+"/jobs", "jobs")
		if err != nil {
			return result, err
		}
		result.Jobs = jobs
		result.Artifacts, err = actionPages[Artifact](ctx, a, path+"/artifacts", "artifacts")
		return result, err
	case "logs", "download":
		if q.Kind == "logs" {
			path = base + "jobs/" + id + "/logs"
		} else {
			path = base + "artifacts/" + id + "/zip"
		}
		return a.actionDownload(ctx, path, q)
	case "cancel", "rerun", "rerun-failed-jobs":
		path += "/" + q.Kind
	case "enable", "disable":
		path = base + "workflows/" + id + "/" + q.Kind
		method = http.MethodPut
	case "dispatch":
		path = base + "workflows/" + id + "/dispatches"
		if strings.TrimSpace(q.Ref) == "" {
			return result, fmt.Errorf("Enter a branch or tag.")
		}
		inputs := map[string]any{}
		if strings.TrimSpace(q.Inputs) != "" {
			if json.Unmarshal([]byte(q.Inputs), &inputs) != nil || inputs == nil {
				return result, fmt.Errorf("Inputs must be a JSON object.")
			}
		}
		payload, err := json.Marshal(map[string]any{"ref": strings.TrimSpace(q.Ref), "inputs": inputs})
		if err != nil {
			return result, err
		}
		body = strings.NewReader(string(payload))
	default:
		return result, fmt.Errorf("Unknown workflow operation.")
	}
	if a.token == "" {
		return result, fmt.Errorf("Sign in through the GitHub Git credential helper with Actions write access.")
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+"/repos/"+path, body)
	if err != nil {
		return result, err
	}
	a.authorize(req)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return result, fmt.Errorf("Could not confirm the operation. Refresh runs before retrying.")
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return result, githubStatusError(resp.StatusCode)
	}
	return result, nil
}

func actionPages[T any](ctx context.Context, a githubAPI, path, key string) ([]T, error) {
	var rows []T
	for page := 1; ; page++ {
		var data map[string]json.RawMessage
		err := a.get(ctx, path, url.Values{"per_page": {"100"}, "page": {strconv.Itoa(page)}}, &data)
		if err != nil {
			return nil, err
		}
		var items []T
		if err = json.Unmarshal(data[key], &items); err != nil {
			return nil, err
		}
		rows = append(rows, items...)
		if len(items) < 100 {
			return rows, nil
		}
	}
}

func (a githubAPI) actionDownload(ctx context.Context, path string, q ActionsRequest) (ActionsResult, error) {
	var result ActionsResult
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/repos/"+path, nil)
	if err != nil {
		return result, err
	}
	a.authorize(req)
	resp, err := a.client.Do(req)
	if err != nil {
		return result, fmt.Errorf("Could not request the GitHub download.")
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusFound {
		dest, err := resp.Location()
		if err != nil || dest.Scheme != "https" || dest.User != nil {
			return result, fmt.Errorf("Invalid GitHub download link.")
		}
		// The storage service uses a signed URL and must never receive the API token.
		download, err := http.NewRequestWithContext(ctx, http.MethodGet, dest.String(), nil)
		if err != nil {
			return result, fmt.Errorf("Invalid download URL.")
		}
		resp, err = a.client.Do(download)
		if err != nil {
			return result, fmt.Errorf("GitHub download failed.")
		}
		defer resp.Body.Close()
	}
	if resp.StatusCode != 200 {
		return result, githubStatusError(resp.StatusCode)
	}
	if q.Kind == "logs" {
		const maxLog = 2 << 20
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxLog+1))
		if err != nil {
			return result, fmt.Errorf("Could not read the job log.")
		}
		if len(data) > maxLog {
			data = append(data[:maxLog], []byte("\n[Log preview limited to 2 MiB]")...)
		}
		result.Log = strings.ToValidUTF8(string(data), "?")
		return result, nil
	}
	if q.Folder == "" {
		return result, fmt.Errorf("Choose a download folder.")
	}
	file, err := os.CreateTemp(q.Folder, fmt.Sprintf("artifact-%d-*.zip", q.ID))
	if err != nil {
		return result, err
	}
	hash := sha256.New()
	var body io.Reader = resp.Body
	if q.Size > 0 && q.Size < 1<<62 {
		body = io.LimitReader(body, q.Size+1)
	}
	n, copyErr := io.Copy(io.MultiWriter(file, hash), body)
	closeErr := file.Close()
	if (q.Size > 0 && n != q.Size) || (q.Digest != "" && !strings.EqualFold(q.Digest, fmt.Sprintf("sha256:%x", hash.Sum(nil)))) {
		os.Remove(file.Name())
		return result, fmt.Errorf("Artifact size or checksum did not match GitHub. Download discarded.")
	}
	if copyErr != nil || closeErr != nil {
		os.Remove(file.Name())
		return result, fmt.Errorf("Could not finish downloading the artifact.")
	}
	result.File = filepath.Clean(file.Name())
	return result, nil
}
