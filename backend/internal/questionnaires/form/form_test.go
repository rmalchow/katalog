package form

import (
	"errors"
	"testing"
	"time"
)

func TestParseQuizRequest(t *testing.T) {
	t.Parallel()
	const attempt = "0b6f2c1e-1111-4222-8333-944455556666"
	req, err := ParseCreate([]byte(`{"attempt":"` + attempt + `","quiz":"prediction"}`))
	if err != nil || req.Quiz != "prediction" || req.Attempt == nil || req.Attempt.String() != attempt || req.ExpiresIn != 0 || req.Questions != nil {
		t.Fatalf("%+v %v", req, err)
	}
	if req, err := ParseCreate([]byte(`{"attempt":"` + attempt + `","quiz":"prediction","expiresIn":"2h"}`)); err != nil || req.ExpiresIn != 2*time.Hour {
		t.Errorf("expiresIn: %+v %v", req, err)
	}
	for body, field := range map[string]string{
		`{"quiz":"prediction"}`: "attempt",
		`{"attempt":"` + attempt + `","quiz":"prediction","questions":[]}`:   "questions",
		`{"attempt":"` + attempt + `","quiz":"prediction","title":"T"}`:      "title",
		`{"attempt":"` + attempt + `","quiz":"prediction","intro":"I"}`:      "intro",
		`{"attempt":"` + attempt + `","quiz":"prediction","kata":"a/b"}`:     "kata",
		`{"attempt":"` + attempt + `","quiz":"Not An Id"}`:                   "quiz",
		`{"attempt":"` + attempt + `","quiz":"prediction","expiresIn":"9d"}`: "expiresIn",
	} {
		_, err := ParseCreate([]byte(body))
		var fe *FieldError
		if !errors.As(err, &fe) || fe.Field != field {
			t.Errorf("%s: %v, want a field error at %s", body, err, field)
		}
	}
}
