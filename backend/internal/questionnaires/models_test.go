package questionnaires

import (
	"encoding/json"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// The models round-trip through migration 00018: normalised questions in jsonb, one answer row per
// question, and the table's constraints.
func TestModelsRoundTrip(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	u := &identity.User{Handle: "bob", Role: identity.RoleUser, Status: identity.StatusActive}
	if err := gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	req, err := ParseCreate(body(nil, qScale, qSingle))
	if err != nil {
		t.Fatal(err)
	}
	client := "Claude Code"
	q := &Questionnaire{UserID: u.ID, Client: &client, Title: req.Title, Questions: req.Questions,
		Status: StatusOpen, ExpiresAt: time.Now().Add(req.ExpiresIn)}
	if err := gdb.Create(q).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&Answer{QuestionnaireID: q.ID, QuestionID: "mood", Value: json.RawMessage(`3`)}).Error; err != nil {
		t.Fatal(err)
	}
	if err := gdb.Create(&Answer{QuestionnaireID: q.ID, QuestionID: "pick", Value: json.RawMessage(`{"other":"x"}`)}).Error; err != nil {
		t.Fatal(err)
	}

	var got Questionnaire
	if err := gdb.First(&got, "id = ?", q.ID).Error; err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(got.Questions)
	b, _ := json.Marshal(req.Questions)
	if string(a) != string(b) || *got.Client != client || got.Status != StatusOpen || got.EndedAt != nil {
		t.Errorf("questionnaire = %+v\nquestions %s", got, a)
	}
	var answers []Answer
	if err := gdb.Order("question_id").Find(&answers, "questionnaire_id = ?", q.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(answers) != 2 || string(answers[0].Value) != `3` || string(answers[1].Value) != `{"other": "x"}` && string(answers[1].Value) != `{"other":"x"}` {
		t.Errorf("answers = %+v", answers)
	}
	var stored string
	gdb.Raw(`SELECT jsonb_typeof(value) FROM questionnaire_answers WHERE question_id = 'mood'`).Scan(&stored)
	if stored != "number" {
		t.Errorf("mood stored as jsonb %s, want number", stored)
	}

	// A final status needs ended_at, and an open one must not have it.
	if err := gdb.Model(&Questionnaire{}).Where("id = ?", q.ID).Update("status", StatusSubmitted).Error; err == nil {
		t.Error("submitted without ended_at was accepted")
	}
	now := time.Now()
	if err := gdb.Model(&Questionnaire{}).Where("id = ?", q.ID).Updates(map[string]any{"status": StatusSubmitted, "ended_at": now}).Error; err != nil {
		t.Fatal(err)
	}
	// Answers go with their questionnaire.
	if err := gdb.Delete(&Questionnaire{}, "id = ?", q.ID).Error; err != nil {
		t.Fatal(err)
	}
	var n int64
	gdb.Model(&Answer{}).Count(&n)
	if n != 0 {
		t.Errorf("%d answers left after delete", n)
	}
}
