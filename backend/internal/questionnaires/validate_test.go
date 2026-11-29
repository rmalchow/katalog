package questionnaires

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// body builds a create body: title "T" plus the given top-level fields (raw JSON values) and the
// questions (raw JSON objects).
func body(fields map[string]string, questions ...string) []byte {
	parts := []string{`"title":"T"`}
	for k, v := range fields {
		parts = append(parts, fmt.Sprintf("%q:%s", k, v))
	}
	if questions != nil {
		parts = append(parts, `"questions":[`+strings.Join(questions, ",")+`]`)
	}
	return []byte("{" + strings.Join(parts, ",") + "}")
}

const (
	qScale  = `{"id":"mood","type":"scale","prompt":"How?","min":1,"max":5}`
	qSingle = `{"id":"pick","type":"single","prompt":"Which?","options":[{"id":"a","label":"A"},{"id":"b","label":"B"}]}`
)

func opts(n int) string {
	var o []string
	for i := range n {
		o = append(o, fmt.Sprintf(`{"id":"o%d","label":"O%d"}`, i, i))
	}
	return "[" + strings.Join(o, ",") + "]"
}

func TestParseCreateRejects(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("x", n) }
	many := make([]string, 31)
	for i := range many {
		many[i] = fmt.Sprintf(`{"id":"q%d","type":"text","prompt":"P"}`, i)
	}
	cases := []struct {
		name string
		body []byte
		want string // substring of the error
	}{
		{"not json", []byte(`{`), "one JSON object"},
		{"array body", []byte(`[]`), "one JSON object"},
		{"trailing data", []byte(`{"title":"T","questions":[` + qScale + `]} {}`), "one JSON object"},
		{"unknown top field", body(map[string]string{"status": `"open"`}, qScale), "status: unknown field"},
		{"title missing", []byte(`{"questions":[` + qScale + `]}`), "title: required"},
		{"title blank", []byte(`{"title":"  ","questions":[` + qScale + `]}`), "title: required"},
		{"title not string", []byte(`{"title":5,"questions":[` + qScale + `]}`), "title: must be a string"},
		{"title too long", []byte(`{"title":"` + long(201) + `","questions":[` + qScale + `]}`), "title: at most 200"},
		{"intro too long", body(map[string]string{"intro": `"` + long(4001) + `"`}, qScale), "intro: at most 4000"},
		// Scenario "Expiry out of range".
		{"expiry 2m", body(map[string]string{"expiresIn": `"2m"`}, qScale), "expiresIn"},
		{"expiry 8d", body(map[string]string{"expiresIn": `"8d"`}, qScale), "expiresIn"},
		{"expiry 169h", body(map[string]string{"expiresIn": `"169h"`}, qScale), "expiresIn"},
		{"expiry go syntax", body(map[string]string{"expiresIn": `"1h30m"`}, qScale), "expiresIn"},
		{"expiry seconds", body(map[string]string{"expiresIn": `"600s"`}, qScale), "expiresIn"},
		{"expiry huge", body(map[string]string{"expiresIn": `"99999999999999999999d"`}, qScale), "expiresIn"},
		{"expiry number", body(map[string]string{"expiresIn": `24`}, qScale), "expiresIn: must be a string"},
		{"attempt and kata", body(map[string]string{"attempt": `"0193d1aa-0000-7000-8000-000000000001"`, "kata": `"alice/go"`}, qScale), "attempt: give either"},
		{"attempt not uuid", body(map[string]string{"attempt": `"go-worker-pool-1"`}, qScale), "attempt: must be an attempt id"},
		{"kata without slash", body(map[string]string{"kata": `"go-worker-pool"`}, qScale), "kata: must be <owner>/<name>"},
		{"kata two slashes", body(map[string]string{"kata": `"a/b/c"`}, qScale), "kata: must be"},
		{"no questions field", body(nil), "questions: required"},
		{"empty questions", []byte(`{"title":"T","questions":[]}`), "questions: at least one"},
		{"questions not list", []byte(`{"title":"T","questions":{}}`), "questions: must be a list"},
		// Scenario "Thirty-one questions".
		{"thirty-one questions", body(nil, many...), "questions: at most 30 questions"},
		{"question not object", body(nil, `"q"`), "questions[0]: must be an object"},
		{"type missing", body(nil, `{"id":"a","prompt":"P"}`), "questions[0].type: required"},
		{"type unknown", body(nil, `{"id":"a","type":"ranking","prompt":"P"}`), "questions[0].type: must be"},
		{"id missing", body(nil, `{"type":"text","prompt":"P"}`), "questions[0].id"},
		{"id uppercase", body(nil, `{"id":"A","type":"text","prompt":"P"}`), "questions[0].id"},
		{"id too long", body(nil, `{"id":"`+long(41)+`","type":"text","prompt":"P"}`), "questions[0].id"},
		{"id duplicate", body(nil, qScale, qScale), `questions[1].id: duplicate id "mood"`},
		{"prompt missing", body(nil, `{"id":"a","type":"text"}`), "questions[0].prompt: required"},
		{"prompt blank", body(nil, `{"id":"a","type":"text","prompt":" \n"}`), "questions[0].prompt: required"},
		{"prompt too long", body(nil, `{"id":"a","type":"text","prompt":"`+long(4001)+`"}`), "questions[0].prompt: at most 4000"},
		{"label too long", body(nil, `{"id":"a","type":"text","prompt":"P","label":"`+long(41)+`"}`), "questions[0].label: at most 40"},
		{"required not bool", body(nil, `{"id":"a","type":"text","prompt":"P","required":"yes"}`), "questions[0].required: must be true or false"},
		// Scenario "Correct answer field".
		{"correct answer field", body(nil, `{"id":"pick","type":"single","prompt":"P","correct":"a","options":`+opts(2)+`}`), "questions[0].correct: unknown field"},
		// Scenario "Field of another type".
		{"options on scale", body(nil, `{"id":"s","type":"scale","prompt":"P","min":1,"max":5,"options":`+opts(2)+`}`), "questions[0].options: not a field of a scale question"},
		{"maxLength on single", body(nil, `{"id":"s","type":"single","prompt":"P","maxLength":5,"options":`+opts(2)+`}`), "questions[0].maxLength: not a field of a single question"},
		{"other on multiple", body(nil, `{"id":"s","type":"multiple","prompt":"P","other":true,"options":`+opts(2)+`}`), "questions[0].other: not a field"},
		{"min on text", body(nil, `{"id":"s","type":"text","prompt":"P","min":1}`), "questions[0].min: not a field"},
		{"minLabel on multiple", body(nil, `{"id":"s","type":"multiple","prompt":"P","minLabel":"x","options":`+opts(2)+`}`), "questions[0].minLabel: not a field"},
		{"options missing", body(nil, `{"id":"s","type":"single","prompt":"P"}`), "questions[0].options: required"},
		{"one option", body(nil, `{"id":"s","type":"single","prompt":"P","options":`+opts(1)+`}`), "questions[0].options: at least 2"},
		{"twenty-one options", body(nil, qScale, `{"id":"s","type":"multiple","prompt":"P","options":`+opts(21)+`}`), "questions[1].options: at most 20 options"},
		{"option unknown field", body(nil, `{"id":"s","type":"single","prompt":"P","options":[{"id":"a","label":"A","correct":true},{"id":"b","label":"B"}]}`), "questions[0].options[0].correct: unknown field"},
		{"option bad id", body(nil, `{"id":"s","type":"single","prompt":"P","options":[{"id":"A b","label":"A"},{"id":"b","label":"B"}]}`), "questions[0].options[0].id"},
		{"option duplicate id", body(nil, `{"id":"s","type":"single","prompt":"P","options":[{"id":"a","label":"A"},{"id":"a","label":"B"}]}`), `questions[0].options[1].id: duplicate id "a"`},
		{"option label missing", body(nil, `{"id":"s","type":"single","prompt":"P","options":[{"id":"a"},{"id":"b","label":"B"}]}`), "questions[0].options[0].label: required"},
		{"option label too long", body(nil, `{"id":"s","type":"single","prompt":"P","options":[{"id":"a","label":"`+long(201)+`"},{"id":"b","label":"B"}]}`), "questions[0].options[0].label: at most 200"},
		{"multiple max over options", body(nil, `{"id":"s","type":"multiple","prompt":"P","max":3,"options":`+opts(2)+`}`), "questions[0].max"},
		{"multiple max zero", body(nil, `{"id":"s","type":"multiple","prompt":"P","max":0,"options":`+opts(2)+`}`), "questions[0].max"},
		{"multiple min over max", body(nil, `{"id":"s","type":"multiple","prompt":"P","min":2,"max":1,"options":`+opts(3)+`}`), "questions[0].min"},
		{"multiple min negative", body(nil, `{"id":"s","type":"multiple","prompt":"P","min":-1,"options":`+opts(3)+`}`), "questions[0].min"},
		{"multiple min fraction", body(nil, `{"id":"s","type":"multiple","prompt":"P","min":1.5,"options":`+opts(3)+`}`), "questions[0].min: must be an integer"},
		{"text maxLength zero", body(nil, `{"id":"s","type":"text","prompt":"P","maxLength":0}`), "questions[0].maxLength"},
		{"text maxLength too big", body(nil, `{"id":"s","type":"text","prompt":"P","maxLength":10001}`), "questions[0].maxLength"},
		{"text multiline not bool", body(nil, `{"id":"s","type":"text","prompt":"P","multiline":1}`), "questions[0].multiline"},
		// Scenario "Scale with too many steps".
		{"scale twelve steps", body(nil, `{"id":"s","type":"scale","prompt":"P","min":0,"max":11}`), "questions[0].max: a scale has 2 to 11 steps"},
		{"scale one step", body(nil, `{"id":"s","type":"scale","prompt":"P","min":3,"max":3}`), "questions[0].max"},
		{"scale reversed", body(nil, `{"id":"s","type":"scale","prompt":"P","min":5,"max":1}`), "questions[0].max"},
		{"scale overflow", body(nil, `{"id":"s","type":"scale","prompt":"P","min":-9223372036854775808,"max":9223372036854775807}`), "questions[0].max"},
		{"scale min missing", body(nil, `{"id":"s","type":"scale","prompt":"P","max":5}`), "questions[0].min: required"},
		{"scale max missing", body(nil, `{"id":"s","type":"scale","prompt":"P","min":1}`), "questions[0].max: required"},
		{"scale label too long", body(nil, `{"id":"s","type":"scale","prompt":"P","min":1,"max":5,"maxLabel":"`+long(101)+`"}`), "questions[0].maxLabel: at most 100"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseCreate(c.body)
			var fe *FieldError
			if !errors.As(err, &fe) {
				t.Fatalf("err = %v, want a *FieldError", err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %q, want it to contain %q", err, c.want)
			}
		})
	}
}

func TestParseCreateTooLarge(t *testing.T) {
	t.Parallel()
	big := body(map[string]string{"intro": `"` + strings.Repeat("x", 70<<10) + `"`}, qScale)
	if _, err := ParseCreate(big); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
}

func TestParseCreateDefaults(t *testing.T) {
	t.Parallel()
	req, err := ParseCreate([]byte(`{
		"title": "  Before we pick a kata  ",
		"questions": [
			{"id":"pick","type":"single","prompt":"Which?","options":[{"id":"a","label":"A"},{"id":"b","label":"B"}]},
			{"id":"focus","type":"multiple","prompt":"What?","options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}]},
			{"id":"notes","type":"text","prompt":"More?","label":null},
			{"id":"mood","type":"scale","prompt":"How?","min":1,"max":5}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	if req.Title != "Before we pick a kata" || req.Intro != "" || req.ExpiresIn != DefaultExpiresIn || req.Attempt != nil || req.Kata != "" {
		t.Errorf("top level = %+v", req)
	}
	got, err := json.Marshal(req.Questions)
	if err != nil {
		t.Fatal(err)
	}
	want := `[` +
		`{"id":"pick","type":"single","prompt":"Which?","required":false,"options":[{"id":"a","label":"A"},{"id":"b","label":"B"}],"other":false},` +
		`{"id":"focus","type":"multiple","prompt":"What?","required":false,"options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}],"min":0,"max":3},` +
		`{"id":"notes","type":"text","prompt":"More?","required":false,"multiline":false,"maxLength":2000},` +
		`{"id":"mood","type":"scale","prompt":"How?","required":false,"min":1,"max":5}]`
	if string(got) != want {
		t.Errorf("questions JSON\n got %s\nwant %s", got, want)
	}

	// Stored JSON decodes back to the same questions.
	var back []Question
	if err := json.Unmarshal(got, &back); err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(back, req.Questions, func(a, b Question) bool { return fmt.Sprint(a) == fmt.Sprint(b) }) {
		t.Errorf("round trip\n got %+v\nwant %+v", back, req.Questions)
	}
}

func TestParseCreateFull(t *testing.T) {
	t.Parallel()
	req, err := ParseCreate([]byte(`{
		"title": "Go concurrency", "intro": "Four **quick** questions.", "expiresIn": "2d",
		"attempt": "0193d1aa-0000-7000-8000-000000000001",
		"questions": [
			{"id":"pick","label":"Pick","type":"single","required":true,"other":true,"prompt":"Which?","options":[{"id":"a","label":"A"},{"id":"b","label":"B"}]},
			{"id":"focus","type":"multiple","min":1,"max":2,"prompt":"What?","options":[{"id":"a","label":"A"},{"id":"b","label":"B"},{"id":"c","label":"C"}]},
			{"id":"notes","type":"text","multiline":true,"maxLength":10000,"prompt":"More?"},
			{"id":"mood","type":"scale","prompt":"How?","min":0,"max":10,"minLabel":"never","maxLabel":"daily"}
		]}`))
	if err != nil {
		t.Fatal(err)
	}
	if req.ExpiresIn != 48*time.Hour || req.Attempt == nil || req.Attempt.String() != "0193d1aa-0000-7000-8000-000000000001" || req.Intro != "Four **quick** questions." {
		t.Errorf("top level = %+v", req)
	}
	q := req.Questions
	if !q[0].Required || !q[0].Other || q[0].Label != "Pick" ||
		q[1].Min != 1 || q[1].Max != 2 ||
		!q[2].Multiline || q[2].MaxLength != 10000 ||
		q[3].Min != 0 || q[3].Max != 10 || q[3].MinLabel != "never" || q[3].MaxLabel != "daily" {
		t.Errorf("questions = %+v", q)
	}
	got, _ := json.Marshal(q[3])
	if want := `{"id":"mood","type":"scale","prompt":"How?","required":false,"min":0,"max":10,"minLabel":"never","maxLabel":"daily"}`; string(got) != want {
		t.Errorf("scale JSON = %s", got)
	}

	kata, err := ParseCreate(body(map[string]string{"kata": `"alice/go-worker-pool"`}, qScale))
	if err != nil || kata.Kata != "alice/go-worker-pool" {
		t.Errorf("kata link = %+v, %v", kata, err)
	}
}

func TestParseExpiresIn(t *testing.T) {
	t.Parallel()
	for s, want := range map[string]time.Duration{"5m": 5 * time.Minute, "30m": 30 * time.Minute, "24h": 24 * time.Hour, "168h": 7 * 24 * time.Hour, "7d": 7 * 24 * time.Hour, "10080m": 7 * 24 * time.Hour} {
		req, err := ParseCreate(body(map[string]string{"expiresIn": `"` + s + `"`}, qScale))
		if err != nil || req.ExpiresIn != want {
			t.Errorf("%s: %v, %v; want %v", s, req, err, want)
		}
	}
	for _, s := range []string{"4m", "0d", "10081m", "", "d", "1w", " 1h", "-1h"} {
		if _, err := ParseCreate(body(map[string]string{"expiresIn": `"` + s + `"`}, qScale)); err == nil || !strings.HasPrefix(err.Error(), "expiresIn:") {
			t.Errorf("%q: err = %v", s, err)
		}
	}
}

func TestParseCreateBounds(t *testing.T) {
	t.Parallel()
	// Exactly at every upper bound is accepted.
	thirty := make([]string, 30)
	for i := range thirty {
		thirty[i] = fmt.Sprintf(`{"id":"q%d","type":"text","prompt":"P"}`, i)
	}
	ok := [][]byte{
		body(nil, thirty...),
		body(nil, `{"id":"s","type":"multiple","prompt":"P","options":`+opts(20)+`}`),
		body(nil, `{"id":"`+strings.Repeat("a", 40)+`","type":"text","prompt":"`+strings.Repeat("ä", 4000)+`","label":"`+strings.Repeat("ü", 40)+`"}`),
		[]byte(`{"title":"` + strings.Repeat("é", 200) + `","intro":"` + strings.Repeat("x", 4000) + `","questions":[` + qScale + `]}`),
		body(nil, `{"id":"s","type":"scale","prompt":"P","min":-5,"max":5}`),
	}
	for i, b := range ok {
		if _, err := ParseCreate(b); err != nil {
			t.Errorf("case %d: %v", i, err)
		}
	}
}

func mustQuestions(t *testing.T, questions ...string) []Question {
	t.Helper()
	req, err := ParseCreate(body(nil, questions...))
	if err != nil {
		t.Fatal(err)
	}
	return req.Questions
}

func TestCheckDraft(t *testing.T) {
	t.Parallel()
	qs := mustQuestions(t,
		`{"id":"pick","type":"single","prompt":"P","options":`+opts(3)+`}`,
		`{"id":"other","type":"single","prompt":"P","other":true,"options":`+opts(2)+`}`,
		`{"id":"focus","type":"multiple","prompt":"P","min":2,"max":2,"options":`+opts(3)+`}`,
		`{"id":"notes","type":"text","prompt":"P","maxLength":5}`,
		`{"id":"mood","type":"scale","prompt":"P","min":1,"max":5}`,
	)
	pick, other, focus, notes, mood := qs[0], qs[1], qs[2], qs[3], qs[4]
	cases := []struct {
		name  string
		q     Question
		value string
		want  string // stored JSON; "" clears
		err   string // substring of the error; "" means accepted
	}{
		{"single option", pick, `"o1"`, `"o1"`, ""},
		// Scenario "Unknown option".
		{"single unknown option", pick, `"zz"`, "", `value: unknown option "zz"`},
		{"single number", pick, `1`, "", "value: must be an option id"},
		{"single other refused", pick, `{"other":"x"}`, "", `no "other"`},
		{"other option", other, `"o0"`, `"o0"`, ""},
		{"other text", other, ` {"other": "Rust"} `, `{"other":"Rust"}`, ""},
		{"other empty clears", other, `{"other":""}`, "", ""},
		{"other extra key", other, `{"other":"x","y":1}`, "", "value: must be an option id or"},
		{"other not string", other, `{"other":5}`, "", "value: must be an option id or"},
		{"other too long", other, `{"other":"` + strings.Repeat("ö", 501) + `"}`, "", "at most 500"},
		{"other at limit", other, `{"other":"` + strings.Repeat("ö", 500) + `"}`, `{"other":"` + strings.Repeat("ö", 500) + `"}`, ""},
		// Scenario "Partial multiple choice saved", at the check level: below min is a valid draft.
		{"multiple partial", focus, `["o0"]`, `["o0"]`, ""},
		{"multiple full", focus, `[ "o2", "o0" ]`, `["o2","o0"]`, ""},
		{"multiple over max", focus, `["o0","o1","o2"]`, "", "value: at most 2 choices"},
		{"multiple unknown", focus, `["o0","zz"]`, "", `unknown option "zz"`},
		{"multiple duplicate", focus, `["o0","o0"]`, "", `"o0" chosen twice`},
		{"multiple not list", focus, `"o0"`, "", "list of option ids"},
		{"multiple numbers", focus, `[1]`, "", "list of option ids"},
		{"text", notes, `"héllo"`, `"héllo"`, ""},
		{"text too long", notes, `"héllo!"`, "", "value: at most 5 characters"},
		{"text not string", notes, `5`, "", "must be a string"},
		{"scale", mood, `3`, `3`, ""},
		{"scale low", mood, `0`, "", "from 1 to 5"},
		{"scale high", mood, `6`, "", "from 1 to 5"},
		{"scale fraction", mood, `2.5`, "", "from 1 to 5"},
		{"scale string", mood, `"3"`, "", "from 1 to 5"},
		{"null clears", mood, `null`, "", ""},
		{"empty string clears", notes, `""`, "", ""},
		{"empty list clears", focus, `[]`, "", ""},
		{"absent clears", pick, ``, "", ""},
		{"not json", pick, `{`, "", "one JSON value"},
		{"two values", pick, `"o1" "o2"`, "", "one JSON value"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CheckDraft(c.q, json.RawMessage(c.value))
			if c.err != "" {
				var fe *FieldError
				if !errors.As(err, &fe) || fe.Field != "value" || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("err = %v, want a value error containing %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.want {
				t.Errorf("stored %q, want %q", got, c.want)
			}
		})
	}
}

func TestCheckComplete(t *testing.T) {
	t.Parallel()
	qs := mustQuestions(t,
		`{"id":"goroutines","type":"scale","prompt":"P","min":1,"max":5,"required":true}`,
		`{"id":"focus","type":"multiple","prompt":"P","min":2,"options":`+opts(3)+`}`,
		`{"id":"notes","type":"text","prompt":"P"}`,
	)
	raw := func(m map[string]string) map[string]json.RawMessage {
		out := map[string]json.RawMessage{}
		for k, v := range m {
			out[k] = json.RawMessage(v)
		}
		return out
	}
	cases := []struct {
		name    string
		answers map[string]string
		missing []string
	}{
		{"complete", map[string]string{"goroutines": `2`, "focus": `["o0","o1"]`, "notes": `"x"`}, nil},
		{"optional ones unanswered", map[string]string{"goroutines": `2`}, nil},
		// Scenario "Required question missing".
		{"required missing", map[string]string{"focus": `["o0","o1"]`}, []string{"goroutines"}},
		{"required null", map[string]string{"goroutines": `null`}, []string{"goroutines"}},
		// Scenario "Partial multiple choice saved": submitting names the question.
		{"multiple below min", map[string]string{"goroutines": `2`, "focus": `["o0"]`}, []string{"focus"}},
		{"both, in question order", map[string]string{"focus": `["o0"]`}, []string{"goroutines", "focus"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckComplete(qs, raw(c.answers))
			if c.missing == nil {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ie *IncompleteError
			if !errors.As(err, &ie) || !slices.Equal(ie.Questions, c.missing) {
				t.Fatalf("err = %v, want incomplete %v", err, c.missing)
			}
			if !strings.Contains(err.Error(), c.missing[0]) {
				t.Errorf("message %q does not name %s", err, c.missing[0])
			}
		})
	}
}

func TestStatusFinal(t *testing.T) {
	t.Parallel()
	if StatusOpen.Final() {
		t.Error("open is final")
	}
	for _, s := range []Status{StatusSubmitted, StatusDeclined, StatusCancelled, StatusExpired} {
		if !s.Final() {
			t.Errorf("%s is not final", s)
		}
	}
}
