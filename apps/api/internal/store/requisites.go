package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Check status of a court's payment requisites.
const (
	RequisitesOK          = "ok"
	RequisitesMismatch    = "mismatch"
	RequisitesCheckFailed = "check_failed"
)

// RequisitesMaxFails: after this many failed checks in a row the slip is
// off, as after a mismatch.
const RequisitesMaxFails = 3

// ErrNothingSeen: there is nothing read from the court to confirm.
var ErrNothingSeen = errors.New("nothing read from the court")

// ErrRequisitesStale: a newer check read the court after the one the admin
// saw; they must look again before confirming.
var ErrRequisitesStale = errors.New("a newer check read the court")

// ErrRequisitesChanged: the requisites were confirmed while a check was
// running; its outcome is dropped.
var ErrRequisitesChanged = errors.New("requisites confirmed during the check")

// Requisites is what a state duty payment slip prints.
type Requisites struct {
	Payee       string `json:"payee"`
	INN         string `json:"inn"`
	KPP         string `json:"kpp"`
	Account     string `json:"account"`
	Bank        string `json:"bank"`
	BIK         string `json:"bik"`
	CorrAccount string `json:"corrAccount"`
	OKTMO       string `json:"oktmo"`
	KBK         string `json:"kbk"`
	Purpose     string `json:"purpose"`
}

// RequisitesState is a court's requisites and how the last check went.
type RequisitesState struct {
	Court     string      `json:"court"`
	Ours      Requisites  `json:"ours"`
	Seen      *Requisites `json:"seen"`
	Status    string      `json:"status"`
	FailCount int         `json:"failCount"`
	CheckedAt *time.Time  `json:"checkedAt"`
	// SeenAt: when the check read Seen; a failed check leaves it.
	SeenAt *time.Time `json:"seenAt"`
	// MatchedAt: the last check that found ours on the court's slip.
	MatchedAt   *time.Time `json:"matchedAt"`
	ConfirmedAt *time.Time `json:"confirmedAt"`
}

// Available tells whether our slip may be given out: the requisites
// matched, or the court's page could not be read fewer than 3 times in a row.
func (s RequisitesState) Available() bool {
	return s.Status == RequisitesOK || s.Status == RequisitesCheckFailed && s.FailCount < RequisitesMaxFails
}

const requisitesCols = `court, ours, seen, status, fail_count, checked_at, seen_at, matched_at, confirmed_at`

func scanRequisites(row pgx.Row) (RequisitesState, error) {
	var st RequisitesState
	err := row.Scan(&st.Court, &st.Ours, &st.Seen, &st.Status, &st.FailCount, &st.CheckedAt, &st.SeenAt, &st.MatchedAt, &st.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

// GetRequisites returns the court's requisites ("msk" or "mo").
func (s *Store) GetRequisites(ctx context.Context, court string) (RequisitesState, error) {
	return scanRequisites(s.DB.QueryRow(ctx, `SELECT `+requisitesCols+` FROM duty_requisites WHERE court = $1`, court))
}

// ListRequisites returns every court's requisites, by court.
func (s *Store) ListRequisites(ctx context.Context) ([]RequisitesState, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+requisitesCols+` FROM duty_requisites ORDER BY court`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RequisitesState
	for rows.Next() {
		st, err := scanRequisites(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// SaveRequisitesCheck stores the outcome of a check (seen, status, fail
// count, times); our requisites are changed only by ConfirmRequisites.
// st.ConfirmedAt is what the check read: if an admin confirmed since, the
// outcome is stale and ErrRequisitesChanged is returned.
func (s *Store) SaveRequisitesCheck(ctx context.Context, st RequisitesState) error {
	tag, err := s.DB.Exec(ctx, `UPDATE duty_requisites SET seen = $2, status = $3, fail_count = $4, checked_at = $5, matched_at = $6, seen_at = $8
		WHERE court = $1 AND confirmed_at IS NOT DISTINCT FROM $7`,
		st.Court, st.Seen, st.Status, st.FailCount, st.CheckedAt, st.MatchedAt, st.ConfirmedAt, st.SeenAt)
	if err == nil && tag.RowsAffected() == 0 {
		if _, err := s.GetRequisites(ctx, st.Court); err != nil {
			return err
		}
		return ErrRequisitesChanged
	}
	return err
}

// ConfirmRequisites takes what the check read from the court at seenAt as
// ours: the slip works again. seenAt is the read the admin saw; if a newer
// read has come since, or the status moved on from «mismatch» (confirmed,
// or the check broke), nothing changes and ErrRequisitesStale is returned.
func (s *Store) ConfirmRequisites(ctx context.Context, court string, actor uuid.UUID, seenAt time.Time) (RequisitesState, error) {
	st, err := scanRequisites(s.DB.QueryRow(ctx, `UPDATE duty_requisites SET ours = seen, status = 'ok', fail_count = 0, matched_at = seen_at, confirmed_by = $2, confirmed_at = now()
		WHERE court = $1 AND status = 'mismatch' AND seen IS NOT NULL AND seen_at = $3 RETURNING `+requisitesCols, court, actor, seenAt))
	if errors.Is(err, ErrNotFound) {
		cur, err := s.GetRequisites(ctx, court)
		if err != nil {
			return st, err
		}
		if cur.Seen == nil {
			return st, ErrNothingSeen
		}
		return st, ErrRequisitesStale
	}
	return st, err
}
