//go:build darwin

package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jacoelho/rvw/internal/source"
)

const usage = `Usage:
  rvw last                                review the last commit
  rvw branch [<base-ref>] [--uncommitted] review the commits since <base-ref>, optionally
                                          with uncommitted changes on top
  rvw uncommitted                         review uncommitted changes, untracked files included
  rvw validate --seed <file|-> <source>   check a seed against a source without starting a
                                          review; <source> is any of the forms above
  rvw attach [<id>]                       review in this terminal what a running rvw of this
                                          worktree waits for

The base ref defaults to the target of origin/HEAD. It goes directly after branch; write a ref
named like an option in full (refs/heads/--json).

Options:
  --json             print the review result as JSON instead of Markdown
  --web              open the review in the browser, also from a terminal
  --seed <file|->    add agent comments from a JSON seed document (- reads stdin;
                     name a file starting with - as ./-x)
  -h, --help         show this help

rvw serves the review on 127.0.0.1. Started by a person in a terminal, it shows the review there.
Started by an agent in Rex or herdr, it shows the review in a new pane. Otherwise, and when the
pane fails, it opens a page in the default browser. It blocks until the human finishes (exit 0, result on stdout), cancels (exit 3), closes the
review everywhere (exit 4, saved draft kept) or rvw is interrupted (exit 130 or 143, draft
kept). Errors exit 1; usage errors exit 2. rvw validate exits 0 when the seed is valid and 1
when it is not, naming each rejected comment, step, diagram element and interface change on stderr.
`

type mode uint8

const (
	modeReview mode = iota
	// modeValidate checks the seed against the source instead of starting a review (REQ-CMT-015).
	modeValidate
	// modeAttach shows the review of a running rvw in this terminal.
	modeAttach
	modeHelp
)

type format uint8

const (
	formatMarkdown format = iota
	formatJSON
)

const (
	wordValidate   = "validate"
	wordAttach     = "attach"
	optUncommitted = "--uncommitted"
	optJSON        = "--json"
	optSeed        = "--seed"
	optWeb         = "--web"
	optSeedJoined  = optSeed + "="
	optHelp        = "--help"
	optHelpShort   = "-h"
	stdinSeed      = "-"
)

type command struct {
	seedPath string
	reviewID string // for modeAttach; empty is any review of the worktree
	request  request
	mode     mode
	format   format
	web      bool // open the browser wherever rvw was started
}

// requestKind says how much of the source the command line settles.
type requestKind uint8

const (
	requestExact requestKind = iota
	// requestOriginHead: rvw branch without a base ref, which is origin/HEAD's target and only
	// the repository can tell.
	requestOriginHead
)

// request is the source the command line asks for: exact for requestExact, otherwise a branch
// source reviewing head against origin/HEAD's target.
type request struct {
	exact source.Source
	kind  requestKind
	head  source.Head
}

// baseArg says whether the command line named branch's base ref.
type baseArg uint8

const (
	baseOmitted baseArg = iota
	baseNamed
)

// isOption reports whether tok is one of rvw's options. It is the one list of options: the
// argument after "branch" is the base ref unless it is one of these.
func isOption(tok string) bool {
	switch tok {
	case optUncommitted, optJSON, optSeed, optWeb, optHelpShort, optHelp:
		return true
	}
	return strings.HasPrefix(tok, optSeedJoined)
}

// parseArgs parses the command line. The token directly after "branch" is the base ref unless it
// is absent or an option, so a ref starting with "-" that is not an option is still a ref
// (Definitions: base ref).
func parseArgs(args []string) (command, error) {
	var cmd command
	if len(args) > 0 && args[0] == wordAttach {
		return parseAttach(args[1:])
	}
	if len(args) > 0 && args[0] == wordValidate {
		cmd.mode = modeValidate
		args = args[1:]
	}
	var (
		help    bool
		seedSet bool
		kind    source.Kind
		baseRef string
		base    = baseOmitted
		head    = source.HeadCommit
	)
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		// Checked first, so an option this switch handles but isOption lacks fails here at once
		// rather than being taken as a base ref after branch.
		case !isOption(a) && strings.HasPrefix(a, "-") && a != stdinSeed:
			return command{}, fmt.Errorf("unknown option %s", a)
		case a == optHelpShort || a == optHelp:
			help = true
		case a == optJSON:
			cmd.format = formatJSON
		case a == optWeb:
			cmd.web = true
		case a == optUncommitted:
			head = source.HeadUncommitted
		case a == optSeed || strings.HasPrefix(a, optSeedJoined):
			if seedSet {
				return command{}, errors.New("--seed given more than once")
			}
			seedSet = true
			path, joined := strings.CutPrefix(a, optSeedJoined)
			if !joined {
				// A separate value that looks like an option is most likely a missing value; a
				// file named like one is given as --seed=-x or --seed ./-x.
				if i+1 >= len(args) || (strings.HasPrefix(args[i+1], "-") && args[i+1] != stdinSeed) {
					return command{}, errors.New("--seed needs a file name or -")
				}
				i++
				path = args[i]
			}
			if path == "" {
				return command{}, errors.New("--seed needs a file name or -")
			}
			cmd.seedPath = path
		case kind == "":
			kind = source.Kind(a)
			if kind == source.KindBranch && i+1 < len(args) && !isOption(args[i+1]) {
				i++
				baseRef, base = args[i], baseNamed
			}
		default:
			return command{}, fmt.Errorf("unexpected argument %q", a)
		}
	}
	if help {
		cmd.mode = modeHelp
		return cmd, nil
	}
	if cmd.mode == modeValidate && cmd.seedPath == "" {
		return command{}, errors.New("rvw validate needs --seed")
	}
	if cmd.mode == modeValidate && cmd.format == formatJSON {
		return command{}, errors.New("--json does not apply to rvw validate")
	}
	if cmd.mode == modeValidate && cmd.web {
		return command{}, errors.New("--web does not apply to rvw validate")
	}
	req, err := parseSource(kind, baseRef, base, head)
	if err != nil {
		return command{}, err
	}
	cmd.request = req
	return cmd, nil
}

func parseAttach(args []string) (command, error) {
	if len(args) == 0 {
		return command{mode: modeAttach}, nil
	}
	if args[0] == optHelp || args[0] == optHelpShort {
		return command{mode: modeHelp}, nil
	}
	if len(args) > 1 || args[0] == "" || strings.HasPrefix(args[0], "-") {
		return command{}, fmt.Errorf("rvw attach takes at most one argument, the ID of a review, got %q", args)
	}
	return command{mode: modeAttach, reviewID: args[0]}, nil
}

// parseSource turns the source words into a request: kind is the first word, baseRef the token
// after branch when base is baseNamed, and head what --uncommitted asked for.
func parseSource(kind source.Kind, baseRef string, base baseArg, head source.Head) (request, error) {
	errUncommitted := errors.New("--uncommitted applies only to rvw branch")
	switch kind {
	case source.KindLast:
		if head != source.HeadCommit {
			return request{}, errUncommitted
		}
		return request{exact: source.Last()}, nil
	case source.KindUncommitted:
		if head != source.HeadCommit {
			return request{}, errUncommitted
		}
		return request{exact: source.Uncommitted()}, nil
	case source.KindBranch:
		if base == baseOmitted {
			return request{kind: requestOriginHead, head: head}, nil
		}
		src, err := source.Branch(baseRef, head)
		if err != nil {
			return request{}, err
		}
		return request{exact: src}, nil
	case "":
		return request{}, errors.New("name a source: last, branch [<base-ref>] or uncommitted")
	default:
		return request{}, fmt.Errorf("unknown source %q", kind)
	}
}
