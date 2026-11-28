package cli

import (
	"bytes"
	"encoding/json"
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
)

func init() {
	commands["questionnaire create"] = command{run: runQuestionnaireCreate, usage: "<file|->\tcreate a questionnaire from JSON or YAML and show it in your following tab or the browser (--attempt, --no-open, --wait)"}
	commands["questionnaire get"] = command{run: runQuestionnaireGet, usage: "<id>\tshow a questionnaire's status and, once submitted, its answers"}
	commands["questionnaire list"] = command{run: runQuestionnaireList, usage: "\tlist your questionnaires (--status open|submitted, --attempt, --limit)"}
	commands["questionnaire wait"] = command{run: runQuestionnaireWait, usage: "<id>\twait for the answers (--timeout, default 100s; 0 waits until it ends)"}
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

func runQuestionnaireCreate(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire create")
	attemptRef := fs.String("attempt", "", "link it to this attempt (`name or id`); wins over a link in the file")
	noOpen := fs.Bool("no-open", false, "do not open the questionnaire in the browser")
	wait := fs.Bool("wait", false, "then wait for the answers, as questionnaire wait does")
	timeout := fs.Duration("timeout", questionnaireTimeout, "with --wait: stop waiting after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("questionnaire create takes one file (- for stdin)")
	}
	body, err := readQuestionnaireInput(c, pos[0])
	if err != nil {
		return err
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	if *attemptRef != "" {
		a, err := c.findAttempt(s, *attemptRef)
		if err != nil {
			return err
		}
		body["attempt"] = a.ID
		delete(body, "kata")
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/questionnaires", nil, body, &raw); err != nil {
		return err
	}
	var q questionnaireView
	if err := json.Unmarshal(raw, &q); err != nil {
		return unreachableErr("unexpected questionnaire answer: %s", err)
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
	return waitQuestionnaire(c, s, q.ID, *timeout)
}

func runQuestionnaireGet(c *ctx, args []string) error {
	fs := newFlags(c, "questionnaire get")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("questionnaire get takes one questionnaire id")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/questionnaires/"+url.PathEscape(pos[0]), nil, nil, &raw); err != nil {
		return err
	}
	return showQuestionnaire(c, raw)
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
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("questionnaire wait takes one questionnaire id")
	}
	if *timeout < 0 {
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	return waitQuestionnaire(c, s, pos[0], *timeout)
}

// waitQuestionnaire long-polls the result in rounds of at most 50 s until it is final or timeout
// has passed (0: no limit), then shows it. A questionnaire still open is shown as such, not an error.
func waitQuestionnaire(c *ctx, s *session, id string, timeout time.Duration) error {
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
			return err
		}
		var q questionnaireView
		if err := json.Unmarshal(raw, &q); err != nil {
			return unreachableErr("unexpected questionnaire answer: %s", err)
		}
		if q.Status != "open" || (timeout > 0 && time.Since(start) >= timeout) {
			return showQuestionnaire(c, raw)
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
