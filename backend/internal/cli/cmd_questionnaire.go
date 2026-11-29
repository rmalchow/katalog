package cli

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

func init() {
	commands["questionnaire create"] = command{run: runQuestionnaireCreate, usage: "<file|->|--from <answer file>\tcreate a questionnaire from JSON or YAML, or send a kata quiz from its answer file, and show it in your following tab or the browser (--attempt, --no-open, --wait, --journal, --topic)"}
	commands["questionnaire get"] = command{run: runQuestionnaireGet, usage: "<id>\tshow a questionnaire's status and, once submitted, its answers (--write <answer file>, --journal)"}
	commands["questionnaire list"] = command{run: runQuestionnaireList, usage: "\tlist your questionnaires (--status open|submitted, --attempt, --limit)"}
	commands["questionnaire wait"] = command{run: runQuestionnaireWait, usage: "<id>|--from <answer file>\twait for the answers (--timeout, default 100s; 0 waits until it ends; --journal)"}
	commands["questionnaire cancel"] = command{run: runQuestionnaireCancel, usage: "<id>\tcancel an open questionnaire"}
}

const (
	questionnaireRound   = 50 * time.Second // longest wait of one api request
	questionnaireSlack   = 10 * time.Second // what a request is allowed beyond its wait
	questionnaireTimeout = 100 * time.Second
)

// questionnaireView is the part of the api's questionnaire object (and of its result) the CLI reads.
type questionnaireView struct {
	ID          string                     `json:"id"`
	URL         string                     `json:"url"`
	Title       string                     `json:"title"`
	Status      string                     `json:"status"`
	Client      *string                    `json:"client"`
	Questions   []struct{ ID string }      `json:"questions"`
	CreatedAt   time.Time                  `json:"createdAt"`
	ExpiresAt   time.Time                  `json:"expiresAt"`
	EndedAt     *time.Time                 `json:"endedAt"`
	SubmittedAt *time.Time                 `json:"submittedAt"`
	Answers     map[string]json.RawMessage `json:"answers"`
}

// readQuestionnaireInput reads a questionnaire from file ("-" = stdin), JSON or YAML, as a JSON
// object. Anything unreadable or unparsable is a usage error, before any api request.
func readQuestionnaireInput(c *ctx, file string) (map[string]any, error) {
	var data []byte
	var err error
	if file == "-" {
		data, err = io.ReadAll(c.Stdin)
	} else {
		if !filepath.IsAbs(file) {
			file = filepath.Join(c.Dir, file)
		}
		data, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, usageErr("reading the questionnaire: %s", err)
	}
	var obj map[string]any
	if t := bytes.TrimSpace(data); len(t) > 0 && t[0] == '{' {
		dec := json.NewDecoder(bytes.NewReader(t))
		dec.UseNumber()
		if err := dec.Decode(&obj); err != nil || dec.More() {
			if err == nil {
				err = fmt.Errorf("more than one value")
			}
			return nil, usageErr("the questionnaire is not valid JSON: %s", err)
		}
		return obj, nil
	}
	if err := yaml.Unmarshal(data, &obj); err != nil {
		return nil, usageErr("the questionnaire is neither valid JSON nor valid YAML: %s", err)
	}
	if obj == nil {
		return nil, usageErr("the questionnaire is empty: want an object with title and questions")
	}
	// Round-trip so the body is plain JSON types (yaml may yield map[string]any only; be sure).
	b, err := json.Marshal(obj)
	if err != nil {
		return nil, usageErr("the questionnaire cannot be written as JSON: %s", err)
	}
	obj = nil
	if err := json.Unmarshal(b, &obj); err != nil {
		return nil, usageErr("the questionnaire must be an object: %s", err)
	}
	return obj, nil
}

// answerFlags are the flags of create, wait and get that say where the answers go: an answer file
// of a kata quiz (written and committed), or the workspace journal.
type answerFlags struct {
	journal  *bool
	topics   multiFlag
	noCommit *bool
}

func addAnswerFlags(fs *flag.FlagSet) *answerFlags {
	af := &answerFlags{}
	af.journal = fs.Bool("journal", false, "write the submitted answers to journal/ of the workspace you are in and commit them there")
	fs.Var(&af.topics, "topic", "with --journal: tag the entry with this topic `slug` (repeatable, at most 5)")
	af.noCommit = fs.Bool("no-commit", false, "write the answer file without committing it")
	return af
}

func runQuestionnaireCreate(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire create")
	attemptRef := fs.String("attempt", "", "link it to this attempt (`name or id`); wins over a link in the file")
	from := fs.String("from", "", "send the kata quiz of this `answer file` (answers/<quiz>.yaml in an attempt clone)")
	noOpen := fs.Bool("no-open", false, "do not open the questionnaire in the browser")
	wait := fs.Bool("wait", false, "then wait for the answers, as questionnaire wait does")
	timeout := fs.Duration("timeout", questionnaireTimeout, "with --wait: stop waiting after this `duration` (0 = until it ends)")
	af := addAnswerFlags(fs)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case *from != "" && len(pos) != 0:
		return usageErr("questionnaire create takes a file or --from <answer file>, not both")
	case *from == "" && len(pos) != 1:
		return usageErr("questionnaire create takes one file (- for stdin) or --from <answer file>")
	case *from != "" && *af.journal:
		return usageErr("--journal is for ad-hoc questionnaires; the answers to a kata quiz go to its answer file")
	case *from == "" && *af.noCommit:
		return usageErr("--no-commit goes with --from")
	case len(af.topics) > 0 && !*af.journal:
		return usageErr("--topic goes with --journal")
	}
	var journalRoot string
	if *af.journal {
		if journalRoot, err = c.journalTarget(af.topics); err != nil {
			return err
		}
	}
	var body map[string]any
	var fromAbs, fromTop string
	var fromFile *manifest.AnswerFile
	if *from != "" {
		if fromAbs, fromTop, fromFile, err = c.answerFileAt(*from); err != nil {
			return err
		}
		body = map[string]any{"quiz": fromFile.Quiz}
		if fromFile.HasAnswers() {
			c.warn("%s already holds answers; the questionnaire's answers will not be written over them", c.relPath(fromAbs))
		}
	} else if body, err = readQuestionnaireInput(c, pos[0]); err != nil {
		return err
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	switch {
	case *attemptRef != "":
		a, err := c.findAttempt(s, *attemptRef)
		if err != nil {
			return err
		}
		body["attempt"] = a.ID
		delete(body, "kata")
		delete(body, "workspace")
	case *from != "":
		a, err := c.attemptOfClone(s, fromTop)
		if err != nil {
			return err
		}
		body["attempt"] = a.ID
	}
	// page-breadcrumbs design.md Decision 11: a journaled questionnaire lives in that workspace,
	// unless it is linked to an attempt or a kata.
	if journalRoot != "" && body["attempt"] == nil && body["kata"] == nil && body["workspace"] == nil {
		if ws := c.workspaceHere(s); ws != "" {
			body["workspace"] = ws
		}
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/questionnaires", nil, body, &raw); err != nil {
		return err
	}
	var q questionnaireView
	if err := json.Unmarshal(raw, &q); err != nil {
		return unreachableErr("unexpected questionnaire answer: %s", err)
	}
	if fromAbs != "" {
		if err := recordQuestionnaire(fromAbs, q.ID); err != nil {
			c.warn("could not record questionnaire %s in %s: %s", q.ID, c.relPath(fromAbs), err)
		}
	}
	// follow-agent design.md Decision 8: a following tab first; a new browser tab only when none follows.
	shown := false
	if !*noOpen {
		if a, _, err := navigate(c, s, map[string]string{"target": "questionnaire", "id": q.ID}); err == nil && a.Shown {
			shown = true
			if !c.json {
				fmt.Fprintln(c.Stderr, "Shown in your following browser tab.")
			}
		}
	}
	if !*noOpen && !shown && c.Browser != nil {
		if err := c.Browser(q.URL); err != nil {
			fmt.Fprintf(c.Stderr, "note: could not open the browser (%s); open %s yourself\n", err, q.URL)
		}
	}
	if !c.json || !*wait {
		if c.json {
			return c.printJSON(raw)
		}
		fmt.Fprintf(c.Stdout, "Questionnaire %s (%s), open until %s:\n%s\n", q.ID, plural(len(q.Questions), "question"), fmtTime(q.ExpiresAt), q.URL)
	}
	if !*wait {
		return nil
	}
	if !c.json {
		fmt.Fprintln(c.Stdout, "Waiting for your answers… (Ctrl-C stops waiting; the questionnaire stays open)")
	}
	raw, status, err := waitQuestionnaire(c, s, q.ID, *timeout)
	if err != nil {
		return err
	}
	return c.finishQuestionnaire(s, q.ID, raw, status, fromAbs, fromTop, af, journalRoot)
}

// finishQuestionnaire shows the final (or still open) questionnaire raw and, once it ended, writes
// the answers where the flags say: the answer file at fromAbs, or the journal at journalRoot.
func (c *ctx) finishQuestionnaire(s *session, id string, raw json.RawMessage, status, fromAbs, fromTop string, af *answerFlags, journalRoot string) error {
	if status == "open" || (fromAbs == "" && journalRoot == "") {
		return showQuestionnaire(c, raw)
	}
	full, q, err := c.getQuestionnaire(s, id)
	if err != nil {
		return err
	}
	var res *writeResult
	if fromAbs != "" {
		res, err = c.writeBack(fromAbs, fromTop, q, *af.noCommit)
	} else {
		res, err = c.journal(s, journalRoot, q, af.topics)
	}
	if err != nil {
		if !c.json {
			_ = showQuestionnaire(c, full)
		}
		return err
	}
	if c.json {
		var written any // null when nothing was written
		if res != nil {
			written = res
		}
		out, err := withFields(full, map[string]any{"written": written})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	if err := showQuestionnaire(c, full); err != nil {
		return err
	}
	switch {
	case res == nil:
	case res.Commit != "" && q.Status == "submitted" && fromAbs != "":
		fmt.Fprintf(c.Stdout, "Wrote the answers to %s and committed it as %s (not pushed; katalog submit pushes).\n", res.File, res.Commit)
	case res.Commit != "":
		fmt.Fprintf(c.Stdout, "Journaled to %s and committed it as %s in your workspace (not pushed).\n", res.File, res.Commit)
	case q.Status == "submitted" && fromAbs != "":
		fmt.Fprintf(c.Stdout, "Wrote the answers to %s (not committed).\n", res.File)
	case q.Status == "submitted":
		fmt.Fprintf(c.Stdout, "Already journaled in %s.\n", res.File)
	default:
		fmt.Fprintf(c.Stdout, "%s stays unanswered; its questionnaire link was cleared.\n", res.File)
	}
	return nil
}

func runQuestionnaireGet(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire get")
	write := fs.String("write", "", "once submitted, write the answers into this kata quiz `answer file` and commit it")
	af := addAnswerFlags(fs)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(pos) != 1:
		return usageErr("questionnaire get takes one questionnaire id")
	case *write != "" && *af.journal:
		return usageErr("--write and --journal: choose one")
	case *write == "" && *af.noCommit:
		return usageErr("--no-commit goes with --write")
	case len(af.topics) > 0 && !*af.journal:
		return usageErr("--topic goes with --journal")
	}
	var journalRoot, abs, top string
	if *af.journal {
		if journalRoot, err = c.journalTarget(af.topics); err != nil {
			return err
		}
	}
	if *write != "" {
		if abs, top, _, err = c.answerFileAt(*write); err != nil {
			return err
		}
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/questionnaires/"+url.PathEscape(pos[0]), nil, nil, &raw); err != nil {
		return err
	}
	var q questionnaireView
	if err := json.Unmarshal(raw, &q); err != nil {
		return unreachableErr("unexpected questionnaire answer: %s", err)
	}
	return c.finishQuestionnaire(s, q.ID, raw, q.Status, abs, top, af, journalRoot)
}

// showQuestionnaire prints a questionnaire or result object: raw with --json, else the status
// and, when submitted, the answers.
func showQuestionnaire(c *ctx, raw json.RawMessage) error {
	if c.json {
		return c.printJSON(raw)
	}
	var q questionnaireView
	if err := json.Unmarshal(raw, &q); err != nil {
		return unreachableErr("unexpected questionnaire answer: %s", err)
	}
	when := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return " " + fmtTime(*t)
	}
	switch q.Status {
	case "open":
		fmt.Fprintf(c.Stdout, "Not answered yet: open until %s.\n", fmtTime(q.ExpiresAt))
	case "submitted":
		fmt.Fprintf(c.Stdout, "Submitted%s.\n", when(q.SubmittedAt))
		printAnswers(c.Stdout, &q)
	case "declined":
		fmt.Fprintf(c.Stdout, "Declined%s: the learner chose not to answer.\n", when(q.EndedAt))
	case "cancelled":
		fmt.Fprintf(c.Stdout, "Cancelled%s.\n", when(q.EndedAt))
	case "expired":
		fmt.Fprintf(c.Stdout, "Expired%s without an answer.\n", when(q.EndedAt))
	default:
		fmt.Fprintf(c.Stdout, "Status %s.\n", q.Status)
	}
	return nil
}

func printAnswers(w io.Writer, q *questionnaireView) {
	var keys []string
	seen := map[string]bool{}
	for _, x := range q.Questions {
		if _, ok := q.Answers[x.ID]; ok {
			keys, seen[x.ID] = append(keys, x.ID), true
		}
	}
	var rest []string
	for k := range q.Answers {
		if !seen[k] {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	keys = append(keys, rest...)
	width := 0
	for _, k := range keys {
		width = max(width, len(k))
	}
	for _, k := range keys {
		fmt.Fprintf(w, "  %-*s  %s\n", width, k, answerText(q.Answers[k]))
	}
}

// answerText renders an answer value on one line: a string or number as is, a list joined by
// ", ", {"other": "x"} as "other: x".
func answerText(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	switch x := v.(type) {
	case string:
		return strings.ReplaceAll(x, "\n", "\n    ")
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = fmt.Sprint(e)
		}
		return strings.Join(parts, ", ")
	case map[string]any:
		if o, ok := x["other"].(string); ok {
			return "other: " + o
		}
	}
	return string(raw)
}

func runQuestionnaireList(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire list")
	status := fs.String("status", "", "only questionnaires with this `status` (open or submitted)")
	attemptRef := fs.String("attempt", "", "only those linked to this attempt (`name or id`)")
	limit := fs.Int("limit", 0, "at most this many `n` (api default 20, at most 100)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("questionnaire list takes no arguments")
	}
	if *limit < 0 {
		return usageErr("--limit %d: want a positive number", *limit)
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	q := url.Values{}
	if *status != "" {
		q.Set("status", *status)
	}
	if *limit > 0 {
		q.Set("limit", strconv.Itoa(*limit))
	}
	if *attemptRef != "" {
		a, err := c.findAttempt(s, *attemptRef)
		if err != nil {
			return err
		}
		q.Set("attempt", a.ID)
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/questionnaires", q, nil, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var list struct {
		Items []questionnaireView
		Total int
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return unreachableErr("unexpected questionnaires answer: %s", err)
	}
	if len(list.Items) == 0 {
		fmt.Fprintln(c.Stdout, "No questionnaires.")
		return nil
	}
	rows := make([][]string, 0, len(list.Items))
	for _, it := range list.Items {
		client := "-"
		if it.Client != nil {
			client = *it.Client
		}
		rows = append(rows, []string{it.ID, it.Status, it.Title, client, fmtTime(it.CreatedAt)})
	}
	c.table([]string{"ID", "STATUS", "TITLE", "CLIENT", "CREATED"}, rows)
	if list.Total > len(list.Items) {
		fmt.Fprintf(c.Stdout, "%d of %d shown (--limit).\n", len(list.Items), list.Total)
	}
	return nil
}

func runQuestionnaireWait(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire wait")
	timeout := fs.Duration("timeout", questionnaireTimeout, "stop waiting after this `duration` (0 = until it ends)")
	from := fs.String("from", "", "wait for the questionnaire recorded in this kata quiz `answer file` and write the answers into it")
	af := addAnswerFlags(fs)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case *from != "" && len(pos) != 0:
		return usageErr("questionnaire wait takes an id or --from <answer file>, not both")
	case *from == "" && len(pos) != 1:
		return usageErr("questionnaire wait takes one questionnaire id or --from <answer file>")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	case *from != "" && *af.journal:
		return usageErr("--journal is for ad-hoc questionnaires; the answers to a kata quiz go to its answer file")
	case *from == "" && *af.noCommit:
		return usageErr("--no-commit goes with --from")
	case len(af.topics) > 0 && !*af.journal:
		return usageErr("--topic goes with --journal")
	}
	var journalRoot, abs, top string
	if *af.journal {
		if journalRoot, err = c.journalTarget(af.topics); err != nil {
			return err
		}
	}
	id := ""
	if *from != "" {
		var f *manifest.AnswerFile
		if abs, top, f, err = c.answerFileAt(*from); err != nil {
			return err
		}
		if f.Questionnaire == "" {
			return failErr("no_questionnaire", "%s names no questionnaire to wait for", c.relPath(abs)).
				withHint("send it: katalog questionnaire create --from %s --wait", c.relPath(abs))
		}
		id = f.Questionnaire
	} else {
		id = pos[0]
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	raw, status, err := waitQuestionnaire(c, s, id, *timeout)
	if err != nil {
		return err
	}
	return c.finishQuestionnaire(s, id, raw, status, abs, top, af, journalRoot)
}

// waitQuestionnaire long-polls the result in rounds of at most 50 s until it is final or timeout
// has passed (0: no limit) and returns the last result and its status. A questionnaire still open
// is returned as such, not as an error.
func waitQuestionnaire(c *ctx, s *session, id string, timeout time.Duration) (json.RawMessage, string, error) {
	// The waiting request outlives the api client's 30 s: a copy of the client, per round.
	start := time.Now()
	path := "/api/v1/questionnaires/" + url.PathEscape(id) + "/result"
	for {
		round := questionnaireRound
		if timeout > 0 {
			left := timeout - time.Since(start)
			if left < time.Second {
				left = time.Second
			}
			round = min(round, left)
		}
		secs := int((round + time.Second - 1) / time.Second)
		api := *s.api
		hc := http.Client{}
		if s.api.http != nil {
			hc = *s.api.http
		}
		hc.Timeout = time.Duration(secs)*time.Second + questionnaireSlack
		api.http = &hc
		var raw json.RawMessage
		if err := api.do(c.Ctx, http.MethodGet, path, url.Values{"wait": {strconv.Itoa(secs)}}, nil, &raw); err != nil {
			return nil, "", err
		}
		var q questionnaireView
		if err := json.Unmarshal(raw, &q); err != nil {
			return nil, "", unreachableErr("unexpected questionnaire answer: %s", err)
		}
		if q.Status != "open" || (timeout > 0 && time.Since(start) >= timeout) {
			return raw, q.Status, nil
		}
	}
}

func runQuestionnaireCancel(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire cancel")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("questionnaire cancel takes one questionnaire id")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/questionnaires/"+url.PathEscape(pos[0])+"/cancel", nil, nil, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	fmt.Fprintf(c.Stdout, "Cancelled questionnaire %s.\n", pos[0])
	return nil
}
