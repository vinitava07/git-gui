package git

import (
	"context"
	"strings"
	"testing"
)

func TestCommitGraphIncludesMergesAndOtherRefs(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	must := func(args ...string) {
		t.Helper()
		if _, err := run(ctx, root, args...); err != nil {
			t.Fatal(err)
		}
	}
	must("init", "-b", "main")
	must("config", "user.name", "Ramo Test")
	must("config", "user.email", "test@example.invalid")
	must("config", "commit.gpgsign", "false")
	must("commit", "--allow-empty", "-m", "Base")
	must("switch", "-c", "topic")
	must("commit", "--allow-empty", "-m", "Topic work")
	must("tag", "preview")
	must("switch", "main")
	must("commit", "--allow-empty", "-m", "Main work")
	must("merge", "--no-ff", "-m", "Merge topic", "topic")
	must("switch", "-c", "unmerged")
	must("commit", "--allow-empty", "-m", "Unmerged work")
	must("switch", "main")

	entries, rows, err := CommitGraph(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 || len(rows) != len(entries) {
		t.Fatalf("expected one graph row for each of five commits, got %d rows for %d commits", len(rows), len(entries))
	}
	var tagged, unmerged, head bool
	bySubject := make(map[string]GraphRow)
	for i, row := range rows {
		entry := entries[i]
		bySubject[entry.Subject] = row
		tagged = tagged || entry.Subject == "Topic work" && strings.Contains(row.Refs, "tag: preview")
		unmerged = unmerged || entry.Subject == "Unmerged work" && strings.Contains(row.Refs, "unmerged")
		head = head || entry.Subject == "Merge topic" && strings.Contains(row.Refs, "HEAD -> main")
	}
	if !tagged || !unmerged || !head {
		t.Fatalf("missing branch or tag decorations: %+v", rows)
	}
	merge := bySubject["Merge topic"]
	parents := make(map[int]bool)
	for _, link := range merge.Links {
		if link.FromCommit {
			if link.From != merge.Lane {
				t.Fatalf("merge link starts away from its commit: %+v", link)
			}
			parents[link.To] = true
		}
	}
	if len(parents) != 2 || !parents[bySubject["Main work"].Lane] || !parents[bySubject["Topic work"].Lane] {
		t.Fatalf("merge paths do not connect both parents: %+v", merge.Links)
	}
	if !merge.Incoming || !bySubject["Base"].Incoming || len(bySubject["Base"].Links) != 0 {
		t.Fatalf("arrows should reach the merge and end at the root: %+v", rows)
	}
}
