package dockerfile

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	dfcommand "github.com/moby/buildkit/frontend/dockerfile/command"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"github.com/moby/buildkit/frontend/dockerfile/shell"
)

// ExternalImages returns sorted, unique literal image references from all stages.
// FROM references that depend on build arguments are skipped.
// It uses the bundled BuildKit grammar (stable by default), regardless of the Dockerfile syntax directive.
func ExternalImages(r io.Reader) ([]string, error) {
	result, err := parser.Parse(r)
	if err != nil {
		return nil, fmt.Errorf("failed to parse dockerfile: %w", err)
	}
	stages, _, err := instructions.Parse(result.AST, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to parse dockerfile instructions: %w", err)
	}
	if len(stages) == 0 {
		return nil, fmt.Errorf("dockerfile contains no build stages")
	}

	images := make(map[string]struct{})
	addImage := func(ref string) {
		if ref != "" && ref != "scratch" {
			images[ref] = struct{}{}
		}
	}

	lex := shell.NewLex(result.EscapeToken)
	// Required build arguments must stay unresolved when there are no build inputs.
	lex.SkipUnsetEnv = true
	emptyEnv := shell.EnvsFromSlice(nil)
	stageNames := make(map[string]int, len(stages))
	inherited := make([]bool, len(stages))
	for i, stage := range stages {
		// FROM can only refer to an earlier stage.
		base, variables, err := lex.ProcessWord(stage.BaseName, emptyEnv)
		if err != nil {
			return nil, fmt.Errorf("FROM %q: %w", stage.BaseName, err)
		}
		if len(variables) == 0 {
			if base == "" {
				return nil, fmt.Errorf("FROM %q has an empty base image", stage.BaseName)
			}
			if parent, isStage := stageNames[base]; !isStage {
				addImage(base)
			} else if !slices.Contains(stage.Reset, dfcommand.Onbuild) {
				inherited[parent] = true
			}
		}
		if stage.Name != "" {
			stageNames[stage.Name] = i
		}
	}
	lex.SkipUnsetEnv = false

	for i, stage := range stages {
		for _, command := range stage.Commands {
			if trigger, ok := command.(*instructions.OnbuildCommand); ok {
				if !inherited[i] {
					continue
				}
				result, err := parser.Parse(strings.NewReader(trigger.Expression))
				if err != nil {
					return nil, fmt.Errorf("ONBUILD %q: %w", trigger.Expression, err)
				}
				if len(result.AST.Children) != 1 {
					return nil, fmt.Errorf("ONBUILD %q must contain one instruction", trigger.Expression)
				}
				command, err = instructions.ParseCommand(result.AST.Children[0])
				if err != nil {
					return nil, fmt.Errorf("ONBUILD %q: %w", trigger.Expression, err)
				}
			}
			switch command := command.(type) {
			case *instructions.CopyCommand:
				ref := command.From
				if ref == "" {
					continue
				}
				resolved, _, err := lex.ProcessWord(ref, emptyEnv)
				if err != nil {
					return nil, fmt.Errorf("COPY --from=%q: %w", ref, err)
				}
				if resolved != ref {
					return nil, fmt.Errorf("COPY --from=%q does not support variable expansion", ref)
				}
				if index, err := strconv.Atoi(ref); err == nil {
					if index < 0 {
						return nil, fmt.Errorf("COPY --from=%q: invalid stage index", ref)
					}
					// BuildKit can allocate indexes for earlier external sources.
					continue
				}
				if _, isStage := stageNames[strings.ToLower(ref)]; !isStage {
					addImage(ref)
				}
			case *instructions.RunCommand:
				for _, mount := range instructions.GetMounts(command) {
					if _, isStage := stageNames[strings.ToLower(mount.From)]; !isStage {
						addImage(mount.From)
					}
				}
			}
		}
	}

	refs := make([]string, 0, len(images))
	for ref := range images {
		refs = append(refs, ref)
	}
	slices.Sort(refs)
	return refs, nil
}
