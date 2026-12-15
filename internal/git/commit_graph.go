package git

import (
	"context"
	"fmt"
	"strings"
)

const CommitGraphLimit = 100

type GraphRow struct {
	Lane, Color int
	Incoming    bool
	Refs        string
	Links       []GraphLink
}

type GraphLink struct {
	From, To, Color int
	FromCommit      bool
}

type graphLane struct {
	target string
	color  int
}

func CommitGraph(ctx context.Context, root string) ([]Revision, []GraphRow, error) {
	out, err := run(ctx, root, "log", "--topo-order",
		fmt.Sprintf("--max-count=%d", CommitGraphLimit), "--no-show-signature", "--no-notes",
		"--decorate=short", "--format=%H%x00%h%x00%s%x00%D%x00%P",
		"--branches", "--remotes", "--tags", "HEAD", "--")
	if err != nil {
		return nil, nil, err
	}
	if strings.HasSuffix(out, "[Preview limited to 512 KiB]") {
		return nil, nil, fmt.Errorf("Commit graph exceeds 512 KiB.")
	}
	var entries []Revision
	var rows []GraphRow
	var lanes []graphLane
	nextColor := 0
	findLane := func(target string) int {
		for i, lane := range lanes {
			if lane.target == target {
				return i
			}
		}
		return -1
	}
	addLane := func(target string, color int) int {
		if i := findLane(""); i >= 0 {
			lanes[i] = graphLane{target, color}
			return i
		}
		lanes = append(lanes, graphLane{target, color})
		return len(lanes) - 1
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		fields := strings.SplitN(line, "\x00", 5)
		if len(fields) != 5 {
			continue
		}
		id := fields[0]
		column := findLane(id)
		incoming := column >= 0
		if !incoming {
			column = addLane(id, nextColor)
			nextColor++
		}
		row := GraphRow{Lane: column, Color: lanes[column].color, Incoming: incoming, Refs: fields[3]}
		for i, lane := range lanes {
			if i != column && lane.target != "" {
				row.Links = append(row.Links, GraphLink{From: i, To: i, Color: lane.color})
			}
		}
		lanes[column] = graphLane{}
		for i, parent := range strings.Fields(fields[4]) {
			parentLane := findLane(parent)
			if parentLane < 0 {
				if i == 0 {
					lanes[column] = graphLane{parent, row.Color}
					parentLane = column
				} else {
					parentLane = addLane(parent, nextColor)
					nextColor++
				}
			}
			row.Links = append(row.Links, GraphLink{From: column, To: parentLane, Color: lanes[parentLane].color, FromCommit: true})
		}
		entries = append(entries, Revision{ID: id, Ref: fields[1], Subject: fields[2]})
		rows = append(rows, row)
	}
	return entries, rows, nil
}
