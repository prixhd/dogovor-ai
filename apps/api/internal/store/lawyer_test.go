package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLawyerRequestRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	data := json.RawMessage(`{"seller.name":"Иванов Пётр"}`)
	edits := json.RawMessage(`{"replaced":{"p-1":"текст"}}`)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "kuplya-prodazha", 2, "Договор купли-продажи", data, edits, true, "Проверьте п. 3")
	if err != nil {
		t.Fatal(err)
	}
	got, msgs, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != string(data) || string(got.Edits) != string(edits) || got.Status != LawyerNew || !got.Complete || got.TemplateVersion != 2 {
		t.Fatalf("got %+v", got)
	}
	if len(msgs) != 1 || msgs[0].Author != "user" || msgs[0].Text != "Проверьте п. 3" {
		t.Fatalf("messages %+v", msgs)
	}
	var raw, rawMsg []byte
	_ = s.DB.QueryRow(ctx, `SELECT data_enc FROM lawyer_requests WHERE id = $1`, r.ID).Scan(&raw)
	_ = s.DB.QueryRow(ctx, `SELECT text_enc FROM lawyer_messages WHERE request_id = $1`, r.ID).Scan(&rawMsg)
	if bytes.Contains(raw, []byte("Иванов")) || bytes.Contains(rawMsg, []byte("Проверьте")) {
		t.Fatal("stored in plain text")
	}
}

func TestLawyerRequestWithoutFirstMessage(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, false, "")
	if err != nil {
		t.Fatal(err)
	}
	_, msgs, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("msgs %v err %v", msgs, err)
	}
}

func TestLawyerRequestOwnerOnly(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, other := newUser(t, s), newUser(t, s)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetLawyerRequest(ctx, other.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get by other: %v", err)
	}
	if err := s.DeleteLawyerRequest(ctx, other.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete by other: %v", err)
	}
	if err := s.DeleteLawyerRequest(ctx, u.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetLawyerRequest(ctx, u.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestLawyerOneOpenPerDocument(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, err := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	var open OpenRequestError
	if !errors.Is(err, ErrLawyerOpenExists) || !errors.As(err, &open) || open.ID != first.ID {
		t.Fatalf("second open request: %v", err)
	}
	if id, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); err != nil || id != first.ID {
		t.Fatalf("open for doc %v %v", id, err)
	}
	if err := s.SetLawyerStatus(ctx, first.ID, LawyerClosed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("closed is not open: %v", err)
	}
	if _, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, ""); err != nil {
		t.Fatalf("after close: %v", err)
	}
}

func TestLawyerMessageStatus(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, staff := newUser(t, s), newUser(t, s)
	r, _ := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "")
	prev, err := s.AddLawyerMessage(ctx, r.ID, "staff", &staff.ID, "Ответ")
	if err != nil || prev != LawyerNew {
		t.Fatalf("staff: %q %v", prev, err)
	}
	got, _, _ := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if got.Status != LawyerAnswered {
		t.Fatalf("status %q", got.Status)
	}
	prev, err = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё вопрос")
	if err != nil || prev != LawyerAnswered {
		t.Fatalf("user: %q %v", prev, err)
	}
	got, msgs, _ := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if got.Status != LawyerNew || len(msgs) != 2 || msgs[0].Text != "Ответ" || msgs[1].Author != "user" {
		t.Fatalf("status %q msgs %+v", got.Status, msgs)
	}
}

func TestLawyerDocumentDeleteKeepsRequest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, _ := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	r, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDocument(ctx, u.ID, doc.ID); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil || got.DocumentID != nil {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestAdminListLawyerUnread(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, staff := newUser(t, s), newUser(t, s)
	r, _ := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "Вопрос")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "staff", &staff.ID, "Ответ")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё 1")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё 2")
	list, err := s.AdminListLawyerRequests(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	var found *LawyerRequest
	for i := range list {
		if list[i].ID == r.ID {
			found = &list[i]
		}
	}
	if found == nil || found.Unread != 2 || found.Data != nil {
		t.Fatalf("found %+v", found)
	}
	answered, _ := s.AdminListLawyerRequests(ctx, LawyerAnswered, "")
	for _, x := range answered {
		if x.ID == r.ID {
			t.Fatal("status filter")
		}
	}
	full, msgs, err := s.AdminGetLawyerRequest(ctx, r.ID)
	if err != nil || len(msgs) != 4 || full.UserID == nil || *full.UserID != u.ID {
		t.Fatalf("admin get %v %d", err, len(msgs))
	}
}

// A closed request comes back to life (a message or an admin) while the same
// document already has a newer open request: the old one lets go of the
// document instead of breaking the one-open rule.
func TestLawyerReopenClosedDetachesDocument(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, err := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	reopen := map[string]func(id uuid.UUID) error{
		"user message": func(id uuid.UUID) error {
			_, err := s.AddLawyerMessage(ctx, id, "user", nil, "ещё вопрос")
			return err
		},
		"staff message": func(id uuid.UUID) error {
			_, err := s.AddLawyerMessage(ctx, id, "staff", &u.ID, "ответ")
			return err
		},
		"admin status": func(id uuid.UUID) error { return s.SetLawyerStatus(ctx, id, LawyerNew) },
	}
	for name, do := range reopen {
		old, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
		if err != nil {
			t.Fatalf("%s: create old: %v", name, err)
		}
		if err := s.SetLawyerStatus(ctx, old.ID, LawyerClosed); err != nil {
			t.Fatal(err)
		}
		fresh, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
		if err != nil {
			t.Fatalf("%s: create fresh: %v", name, err)
		}
		if err := do(old.ID); err != nil {
			t.Fatalf("%s: reopen: %v", name, err)
		}
		got, _, err := s.GetLawyerRequest(ctx, u.ID, old.ID)
		if err != nil || got.DocumentID != nil || got.Status == LawyerClosed {
			t.Fatalf("%s: old request %+v %v", name, got, err)
		}
		if id, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); err != nil || id != fresh.ID {
			t.Fatalf("%s: open for doc %v %v", name, id, err)
		}
		if err := s.SetLawyerStatus(ctx, fresh.ID, LawyerClosed); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSupportRequestGuest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	r, err := s.CreateSupportRequest(ctx, SupportInput{GuestEmail: "a@b.test", Topic: TopicSupport, Category: "login", Title: "Поддержка: Не могу войти", Message: "не могу войти уже час"})
	if err != nil {
		t.Fatal(err)
	}
	got, msgs, err := s.AdminGetLawyerRequest(ctx, r.ID)
	if err != nil || got.GuestEmail != "a@b.test" || got.Topic != TopicSupport || got.Category != "login" {
		t.Fatalf("%+v %v", got, err)
	}
	if len(msgs) != 1 || msgs[0].Text != "не могу войти уже час" || msgs[0].Author != "user" {
		t.Fatalf("%+v", msgs)
	}
	u := newUser(t, s)
	if _, _, err := s.GetLawyerRequest(ctx, u.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("guest request visible to a user: %v", err)
	}
	if _, _, err := s.GetLawyerRequest(ctx, uuid.Nil, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("guest request visible to nil owner: %v", err)
	}
}

func TestSupportRequestRules(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	if _, err := s.CreateSupportRequest(ctx, SupportInput{GuestEmail: "a@b.test", Topic: TopicLawyer, Category: "draft", Title: "т", Message: "вопрос юристу без входа"}); err == nil {
		t.Fatal("guest lawyer request stored")
	}
	if _, err := s.CreateSupportRequest(ctx, SupportInput{Topic: TopicSupport, Category: "login", Title: "т", Message: "вопрос без почты и входа"}); err == nil {
		t.Fatal("guest request without email stored")
	}
	var n int
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM lawyer_requests WHERE user_id IS NULL AND title = 'т'`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows", n)
	}
}

func TestAdminListByTopic(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	law, err := s.CreateSupportRequest(ctx, SupportInput{Owner: &u.ID, Topic: TopicLawyer, Category: "court", Title: "Вопрос юристу", Message: "нужен иск в суд"})
	if err != nil {
		t.Fatal(err)
	}
	sup, err := s.CreateSupportRequest(ctx, SupportInput{Owner: &u.ID, Topic: TopicSupport, Category: "billing", Title: "Поддержка", Message: "вопрос по тарифам"})
	if err != nil {
		t.Fatal(err)
	}
	has := func(l []LawyerRequest, id uuid.UUID) bool {
		for _, r := range l {
			if r.ID == id {
				return true
			}
		}
		return false
	}
	only, _ := s.AdminListLawyerRequests(ctx, "", TopicSupport)
	if !has(only, sup.ID) || has(only, law.ID) {
		t.Fatal("topic filter")
	}
	all, _ := s.AdminListLawyerRequests(ctx, "", "")
	if !has(all, sup.ID) || !has(all, law.ID) {
		t.Fatal("no filter")
	}
	if mine, _ := s.ListLawyerRequests(ctx, u.ID); !has(mine, law.ID) || !has(mine, sup.ID) {
		t.Fatal("owner list")
	}
}

// Each reply to a guest is mailed as written: the job names the message.
func TestStaffMessageByID(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	r, _ := s.CreateSupportRequest(ctx, SupportInput{GuestEmail: "g@b.test", Topic: TopicSupport, Category: "other", Title: "П", Message: "вопрос гостя"})
	first, err := s.AddStaffMessage(ctx, r.ID, nil, "ответ 1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddStaffMessage(ctx, r.ID, nil, "ответ 2"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.StaffMessage(ctx, r.ID, first); err != nil || got != "ответ 1" {
		t.Fatalf("%q %v", got, err)
	}
	if err := s.EnqueueReplyMail(ctx, "reply-test", r.ID, first); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimMail(ctx, "reply-test", time.Minute)
	if err != nil || j.Kind != MailSupportReply || j.MessageID == nil || *j.MessageID != first {
		t.Fatalf("%+v %v", j, err)
	}
	_ = s.FinishMail(ctx, j)
}

// Sending a message only needs to know the request is the user's and its
// topic: no decrypting the document to find out.
func TestOwnLawyerRequestTopic(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, other := newUser(t, s), newUser(t, s)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if topic, err := s.OwnLawyerRequestTopic(ctx, u.ID, r.ID); err != nil || topic != TopicLawyer {
		t.Fatalf("owner: %q %v", topic, err)
	}
	if _, err := s.OwnLawyerRequestTopic(ctx, other.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("other user: %v", err)
	}
}

func TestSupportNoticeSurvivesWorkerLease(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	queue := "support-restart-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = s.DB.Exec(context.Background(), `DELETE FROM mail_jobs WHERE queue = $1`, queue)
	})
	r, err := s.CreateSupportRequest(ctx, SupportInput{
		GuestEmail: "restart@example.test", Topic: TopicSupport, Category: "other",
		Title: "Тест доставки", Message: "Макет обращения", NoticeQueue: queue,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.ClaimMail(ctx, queue, time.Minute)
	if err != nil || first.Kind != MailStaffNotice || first.RequestID == nil || *first.RequestID != r.ID {
		t.Fatalf("no durable notice for the new request: %+v, %v", first, err)
	}
	if _, err := s.DB.Exec(ctx, `UPDATE mail_jobs SET locked_until = now() - interval '1 second' WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}
	next, err := New(s.DB).ClaimMail(ctx, queue, time.Minute)
	if err != nil || next.ID != first.ID || next.Attempts != 2 {
		t.Fatalf("replacement worker could not resume delivery: %+v, %v", next, err)
	}
}
