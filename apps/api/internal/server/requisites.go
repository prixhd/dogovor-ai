package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

// requisitesSeeded is when the seeded requisites were read from the
// courts' slips (shown as the check date until the first daily check).
var requisitesSeeded = time.Date(2026, 12, 5, 0, 0, 0, 0, time.FixedZone("MSK", 3*3600))

func courtInvoiceURL(court string) string {
	return "https://" + requisitesSites[court] + "/process/duty/invoice"
}

// dutyRequisites gives the payment slip its requisites, or only the link to
// the court's own slip while ours are off.
func (s *Server) dutyRequisites(w http.ResponseWriter, r *http.Request) {
	court := r.URL.Query().Get("court")
	if _, ok := requisitesSites[court]; !ok {
		httpx.Error(w, http.StatusBadRequest, "bad_court", "Квитанция есть для Арбитражного суда г. Москвы и Московской области")
		return
	}
	st, err := s.Store.GetRequisites(r.Context(), court)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := map[string]any{"available": st.Available(), "verification": dutyCheck(st.Status, st.MatchedAt, time.Now()), "matchedAt": st.MatchedAt, "site": requisitesSites[court], "courtInvoiceUrl": courtInvoiceURL(court)}
	if st.Available() {
		// The last time ours matched the court's slip (a failed check since
		// does not count), or the day the seed was read.
		checked := requisitesSeeded
		if st.MatchedAt != nil {
			checked = *st.MatchedAt
		}
		out["requisites"], out["checkedAt"] = st.Ours, checked
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, out)
}

type adminRequisites struct {
	store.RequisitesState
	Available bool   `json:"available"`
	Site      string `json:"site"`
}

// adminRequisitesList shows ours next to what the check last read.
func (s *Server) adminRequisitesList(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListRequisites(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	courts := make([]adminRequisites, 0, len(list))
	for _, st := range list {
		courts = append(courts, adminRequisites{st, st.Available(), requisitesSites[st.Court]})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"courts": courts})
}

// adminRequisitesConfirm takes what the check read on the court's slip as
// ours, which turns our slip back on. Audited.
func (s *Server) adminRequisitesConfirm(w http.ResponseWriter, r *http.Request) {
	court := chi.URLParam(r, "court")
	if _, ok := requisitesSites[court]; !ok {
		httpx.Error(w, http.StatusNotFound, "not_found", "Нет такого суда")
		return
	}
	shown, ok := shownRead(w, r)
	if !ok {
		return
	}
	actor := sessionFrom(r).User.ID
	st, err := s.Store.ConfirmRequisites(r.Context(), court, actor, shown)
	switch {
	case errors.Is(err, store.ErrNothingSeen):
		httpx.Error(w, http.StatusConflict, "nothing_seen", "Проверка ещё ничего не прочитала на сайте суда")
		return
	case errors.Is(err, store.ErrRequisitesStale):
		httpx.Error(w, http.StatusConflict, "requisites_stale", "Реквизиты на сайте суда обновились — посмотрите ещё раз")
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	if err := s.Store.AddAudit(r.Context(), actor, "duty_requisites.confirm", court, map[string]any{"oktmo": st.Ours.OKTMO, "kbk": st.Ours.KBK}); err != nil {
		s.Log.Error("audit failed", "action", "duty_requisites.confirm", "err", err)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": adminRequisites{st, st.Available(), requisitesSites[court]}})
}

// shownRead is the read the admin confirms ({"seenAt": …}, as the admin
// page showed it): confirming accepts exactly what was shown. Without it
// the request is answered 400.
func shownRead(w http.ResponseWriter, r *http.Request) (time.Time, bool) {
	var body struct {
		SeenAt *time.Time `json:"seenAt"`
	}
	if r.ContentLength != 0 {
		if err := httpx.Decode(w, r, &body); err != nil {
			httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
			return time.Time{}, false
		}
	}
	if body.SeenAt == nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Не указано, какую проверку вы подтверждаете")
		return time.Time{}, false
	}
	return *body.SeenAt, true
}
