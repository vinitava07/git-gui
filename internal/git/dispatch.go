package git

import (
	"context"
	"fmt"
	"io"
	"net/url"
	"strings"

	"go.yaml.in/yaml/v3"
)

type DispatchInput struct {
	Name                       string `yaml:"-"`
	Description, Type, Default string
	Required                   bool
	Options                    []string
}
type DispatchForm struct {
	Manual bool
	Fields []DispatchInput
}

func yamlField(n *yaml.Node, key string) *yaml.Node {
	if n != nil && n.Kind == yaml.MappingNode {
		for i := 0; i < len(n.Content); i += 2 {
			if n.Content[i].Value == key {
				return n.Content[i+1]
			}
		}
	}
	return nil
}

func parseDispatch(raw []byte) (DispatchForm, error) {
	var doc yaml.Node
	var form DispatchForm
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return form, err
	}
	if len(doc.Content) == 0 {
		return form, fmt.Errorf("Empty workflow file.")
	}
	on := yamlField(doc.Content[0], "on")
	if on == nil {
		return form, nil
	}
	trigger := yamlField(on, "workflow_dispatch")
	form.Manual = trigger != nil || on.Value == "workflow_dispatch"
	if on.Kind == yaml.SequenceNode {
		for _, event := range on.Content {
			if event.Value == "workflow_dispatch" {
				form.Manual = true
			}
		}
	}
	inputs := yamlField(trigger, "inputs")
	if inputs == nil || inputs.Tag == "!!null" {
		return form, nil
	}
	if inputs.Kind != yaml.MappingNode {
		return form, fmt.Errorf("Unsupported workflow inputs.")
	}
	for i := 0; i < len(inputs.Content); i += 2 {
		field := DispatchInput{Name: inputs.Content[i].Value}
		if err := inputs.Content[i+1].Decode(&field); err != nil {
			return form, err
		}
		form.Fields = append(form.Fields, field)
	}
	return form, nil
}

func (a githubAPI) dispatchForm(ctx context.Context, repo, path, ref string) (DispatchForm, error) {
	name, ok := strings.CutPrefix(path, ".github/workflows/")
	if !ok || strings.Contains(name, "/") || name == ".." || name == "." || name == "" {
		return DispatchForm{}, fmt.Errorf("Workflow file unavailable.")
	}
	var form DispatchForm
	endpoint := repo + "/contents/.github/workflows/" + url.PathEscape(name)
	err := a.readContent(ctx, endpoint, url.Values{"ref": {ref}}, "application/vnd.github.raw+json", func(body io.Reader) error {
		const maxSize = 1 << 20
		raw, err := io.ReadAll(io.LimitReader(body, maxSize+1))
		if err != nil {
			return err
		}
		if len(raw) > maxSize {
			return fmt.Errorf("Workflow file exceeds 1 MiB.")
		}
		form, err = parseDispatch(raw)
		return err
	})
	if err != nil {
		return DispatchForm{}, err
	}
	var environments []string
	for i, f := range form.Fields {
		if f.Type != "environment" {
			continue
		}
		if environments == nil {
			environments = []string{}
			rows, err := actionPages[struct{ Name string }](ctx, a, repo+"/environments", "environments")
			if err == nil {
				for _, row := range rows {
					environments = append(environments, row.Name)
				}
			}
		}
		form.Fields[i].Options = environments
	}
	return form, nil
}
