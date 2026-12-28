package review

import (
	"encoding/json/jsontext"
	"fmt"
	"strings"
	"unicode"
)

// MaxSteps caps a seed's review steps (REQ-CMT-014).
const MaxSteps = 500

// MaxStepTextBytes caps a review step's title and its note (REQ-CMT-014).
const MaxStepTextBytes int64 = 500

// Step is one review step of the session (REQ-NAV-011): the agent's title and note, and the changed
// files the step shows, as file indexes of the session's snapshot in the agent's order. A file is in
// at most one step, and every step has a file.
type Step struct {
	Title string
	Note  string
	Files []int
}

// seedStep is a step as the seed names it, before the snapshot resolves its paths.
type seedStep struct {
	title string
	note  string
	paths []string
}

func parseSeedStep(raw jsontext.Value) (seedStep, error) {
	var w struct {
		Title *string  `json:"title"`
		Note  *string  `json:"note"`
		Files []string `json:"files"`
	}
	if err := decodeStrict(raw, &w); err != nil {
		return seedStep{}, err
	}
	if w.Title == nil {
		return seedStep{}, invalid("missing title")
	}
	if err := checkStepText("title", *w.Title); err != nil {
		return seedStep{}, err
	}
	if strings.TrimSpace(*w.Title) == "" {
		return seedStep{}, invalid("blank title")
	}
	note, err := optionalNote(w.Note)
	if err != nil {
		return seedStep{}, err
	}
	if len(w.Files) == 0 {
		return seedStep{}, invalid("no files")
	}
	return seedStep{title: *w.Title, note: note, paths: w.Files}, nil
}

// checkStepText checks a title or note: one line of at most MaxStepTextBytes. json/v2 has already
// rejected invalid UTF-8.
func checkStepText(what, s string) error {
	if int64(len(s)) > MaxStepTextBytes {
		return invalid("%s is %d bytes; the limit is %d", what, len(s), MaxStepTextBytes)
	}
	if strings.ContainsFunc(s, unicode.IsControl) {
		return invalid("%s holds a control character", what)
	}
	return nil
}

// optionalNote is the note of a step, diagram, node or interface change, empty when it has none.
func optionalNote(note *string) (string, error) {
	if note == nil {
		return "", nil
	}
	return *note, checkStepText("note", *note)
}

// stepProblems reports what is wrong with the seed's steps whatever the snapshot: malformed steps,
// too many, and a path named twice.
func stepProblems(steps []entry[seedStep]) []string {
	var problems []string
	named := map[string]int{}
	for k, e := range steps {
		if e.problems != nil {
			problems = append(problems, e.numbered("step", k)...)
			continue
		}
		for _, p := range e.value.paths {
			if first, dup := named[p]; dup {
				problems = append(problems, fmt.Sprintf("step %d: %q is already named by step %d", k+1, p, first))
				continue
			}
			named[p] = k + 1
		}
	}
	if len(steps) > MaxSteps {
		problems = append(problems, fmt.Sprintf("seed has %d steps; the limit is %d", len(steps), MaxSteps))
	}
	return problems
}

// resolveSteps names each well-formed step's files in v by display path, as a file comment's target
// names its file (REQ-CMT-014). It reports every path that names no file a file comment can take.
func resolveSteps(steps []entry[seedStep], v *view) ([]Step, []string) {
	var problems []string
	b := stepBuilder{taken: map[int]int{}}
	seen := map[string]bool{}
	for k, e := range steps {
		if e.problems != nil {
			continue
		}
		var files []int
		for _, p := range e.value.paths {
			if seen[p] {
				// stepProblems already refuses the repeat; resolving it again would report it twice.
				continue
			}
			seen[p] = true
			i, err := v.stepFile(p)
			if err == nil {
				if first, dup := b.taken[i]; dup {
					err = invalid("%q names the file step %d names", p, first)
				}
			}
			if err != nil {
				problems = append(problems, fmt.Sprintf("step %d: %v", k+1, err))
				continue
			}
			b.taken[i] = k + 1
			files = append(files, i)
		}
		b.steps = append(b.steps, Step{Title: e.value.title, Note: e.value.note, Files: files})
	}
	return b.steps, problems
}

// stepFile returns the file whose display path is p and that can take a file comment.
func (v *view) stepFile(p string) (int, error) {
	if i, ok := v.paths.display[p]; ok {
		if !v.paths.commentable[i] {
			return 0, invalid("%q cannot take a file comment", p)
		}
		return i, nil
	}
	if i, ok := v.paths.old[p]; ok {
		return 0, invalid("%q is a renamed file's old path; name it %q", p, v.snap.File(i).Path())
	}
	return 0, invalid("%q is not a changed file", p)
}

// placeSeedSteps places each well-formed step's paths in v as a refresh places a step's files
// (REQ-SES-016), for a session that restored a draft written for an earlier snapshot. It returns
// the steps and the paths that placed nowhere.
func placeSeedSteps(steps []entry[seedStep], v *view) ([]Step, []string) {
	var dropped []string
	b := stepBuilder{taken: map[int]int{}}
	for k, e := range steps {
		if e.problems != nil {
			continue
		}
		var files []int
		for _, p := range e.value.paths {
			i, ok := v.paths.place(p, p, p)
			if !ok {
				dropped = append(dropped, p)
				continue
			}
			files = b.take(files, i, k)
		}
		b.add(Step{Title: e.value.title, Note: e.value.note, Files: files})
	}
	return b.steps, dropped
}

// carrySteps places from's steps in to (REQ-SES-016): each file as a file comment is carried
// (REQ-DRF-006), kept in the first step that names it; steps left with no file are dropped.
func carrySteps(from, to *view) []Step {
	b := stepBuilder{taken: map[int]int{}}
	for k, s := range from.steps {
		var files []int
		for _, i := range s.Files {
			f := from.snap.File(i)
			if j, ok := to.paths.place(f.Path(), f.NewPath, f.OldPath); ok {
				files = b.take(files, j, k)
			}
		}
		b.add(Step{Title: s.Title, Note: s.Note, Files: files})
	}
	return b.steps
}

// stepBuilder keeps each file in the first step that names it and drops empty steps.
type stepBuilder struct {
	taken map[int]int
	steps []Step
}

func (b *stepBuilder) take(files []int, i, step int) []int {
	if _, dup := b.taken[i]; dup {
		return files
	}
	b.taken[i] = step
	return append(files, i)
}

func (b *stepBuilder) add(s Step) {
	if len(s.Files) > 0 {
		b.steps = append(b.steps, s)
	}
}
