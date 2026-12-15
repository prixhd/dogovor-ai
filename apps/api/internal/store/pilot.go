package store

import (
	"context"
	"time"

	"github.com/google/uuid"
)

type PilotSource string

const (
	PilotTemplate     PilotSource = "template"
	PilotAISuggestion PilotSource = "ai_suggestion"
	PilotAIDraft      PilotSource = "ai_draft"
)

type pilotDocument struct {
	source PilotSource
	ready  bool
}

// PilotStats describes the cohort of tracked documents created in the period.
type PilotStats struct {
	Questionnaires int64    `json:"questionnaires"`
	Completed      int64    `json:"completed"`
	Exported       int64    `json:"exported"`
	FromAI         int64    `json:"fromAI"`
	AIDrafted      int64    `json:"aiDrafted"`
	MedianSeconds  *float64 `json:"medianSeconds"`
}

func (s *Store) PilotStats(ctx context.Context, days int) (PilotStats, error) {
	var stats PilotStats
	err := s.DB.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE pilot_source <> 'ai_draft'),
		count(*) FILTER (WHERE pilot_source <> 'ai_draft' AND pilot_ready_at IS NOT NULL),
		count(*) FILTER (WHERE pilot_source <> 'ai_draft' AND pilot_exported_at IS NOT NULL),
		count(*) FILTER (WHERE pilot_source = 'ai_suggestion'),
		count(*) FILTER (WHERE pilot_source = 'ai_draft'),
		percentile_cont(0.5) WITHIN GROUP (ORDER BY extract(epoch FROM pilot_ready_at - created_at))
			FILTER (WHERE pilot_source <> 'ai_draft' AND pilot_ready_at IS NOT NULL)
		FROM documents
		WHERE pilot_source IS NOT NULL
		AND created_at >= date_trunc('day', now(), 'UTC') - ($1::int - 1) * interval '1 day'`, days).
		Scan(&stats.Questionnaires, &stats.Completed, &stats.Exported, &stats.FromAI, &stats.AIDrafted, &stats.MedianSeconds)
	return stats, err
}

// MarkPilotExport records a document's first successful export without
// changing the revision used to protect user edits.
func (s *Store) MarkPilotExport(ctx context.Context, owner, id uuid.UUID, revision time.Time) error {
	_, err := s.DB.Exec(ctx, `UPDATE documents SET pilot_exported_at = clock_timestamp()
		WHERE id = $1 AND owner_id = $2 AND updated_at = $3
		AND pilot_source IS NOT NULL AND pilot_exported_at IS NULL`, id, owner, revision)
	return err
}
