package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/store"
)

func TestCardAndConversationPagesPastLegacyLimits(t *testing.T) {
	ts, s := newTestServer(t)
	account := newClient(t, ts)
	owner, err := s.Store.UserByEmail(t.Context(), account.register())
	if err != nil {
		t.Fatal(err)
	}

	var firstCard store.Party
	for i := 0; i < 501; i++ {
		card, err := s.Store.CreateParty(t.Context(), owner.ID, "person", fmt.Sprintf("Карточка %03d", i), map[string]string{"name": "Иван Макетов"})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstCard = card
		}
	}
	var firstConv store.Conversation
	for i := 0; i < 101; i++ {
		conv, err := s.Store.CreateConversation(t.Context(), owner.ID, "chat", fmt.Sprintf("Вопрос %03d", i), nil)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			firstConv = conv
		}
	}
	if err := s.Store.AddAIMessage(t.Context(), owner.ID, firstConv.ID, "user", "Первый вопрос", nil); err != nil {
		t.Fatal(err)
	}
	// Give the newer records identical timestamps to exercise the ID tie-breaker.
	if _, err := s.DB.Exec(t.Context(), `UPDATE parties SET updated_at = CASE WHEN id = $2 THEN now() - interval '1 day' ELSE now() END WHERE owner_id = $1`, owner.ID, firstCard.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(t.Context(), `UPDATE ai_conversations SET updated_at = CASE WHEN id = $2 THEN now() - interval '1 day' ELSE now() END WHERE owner_id = $1`, owner.ID, firstConv.ID); err != nil {
		t.Fatal(err)
	}

	other := newClient(t, ts)
	other.register()
	tests := []struct {
		path       string
		total      int
		firstID    uuid.UUID
		firstTitle string
	}{
		{"/parties", 501, firstCard.ID, firstCard.Title},
		{"/ai/conversations", 101, firstConv.ID, firstConv.Title},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			type item struct {
				ID    uuid.UUID
				Title string
				Data  map[string]string
			}
			type result struct {
				Parties, Conversations []item
				Total, Page, PageSize  int
			}
			last := (tc.total-1)/100 + 1
			seen := make(map[uuid.UUID]bool)
			for page := 1; page <= last; page++ {
				path := fmt.Sprintf("%s?page=%d&pageSize=100", tc.path, page)
				r := account.do("GET", path, nil)
				if r.Code != 200 {
					t.Fatalf("%s: %d %s", path, r.Code, r.Body)
				}
				var out result
				r.JSON(t, &out)
				items := append(out.Parties, out.Conversations...)
				if out.Total != tc.total || out.Page != page || out.PageSize != 100 || len(items) != min(100, tc.total-(page-1)*100) {
					t.Fatalf("page %d: total=%d page=%d size=%d rows=%d", page, out.Total, out.Page, out.PageSize, len(items))
				}
				for _, item := range items {
					if seen[item.ID] {
						t.Fatalf("duplicate across pages: %s", item.ID)
					}
					seen[item.ID] = true
				}
				if page == last {
					got := items[0]
					if got.ID != tc.firstID || got.Title != tc.firstTitle {
						t.Fatalf("oldest record missing from last page: %+v", got)
					}
					if tc.path == "/parties" && got.Data["name"] != "Иван Макетов" {
						t.Fatal("old card lost its encrypted fields")
					}
				}
			}
			r := other.do("GET", tc.path+"?page=1", nil)
			if r.Code != 200 || !strings.Contains(r.Body, `"total":0`) || !strings.Contains(r.Body, `:[]`) {
				t.Fatalf("another account received records: %d %s", r.Code, r.Body)
			}
		})
	}
	path := "/ai/conversations/" + firstConv.ID.String()
	if r := account.do("GET", path, nil); r.Code != 200 || !strings.Contains(r.Body, "Первый вопрос") {
		t.Fatalf("old conversation cannot be opened: %d %s", r.Code, r.Body)
	}
	if r := other.do("GET", path, nil); r.Code != 404 {
		t.Fatalf("another account can open old conversation: %d", r.Code)
	}
}
