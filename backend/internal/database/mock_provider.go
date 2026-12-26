package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"smartcampaigncomposer/internal/mockprovider"
)

type MockProviderStore struct {
	DB interface {
		Begin(context.Context) (pgx.Tx, error)
	}
	Config mockprovider.Config
}

// Record commits the simulated provider decision before any response delay or
// forced disconnect. A conflict also counts as an observed request.
func (s MockProviderStore) Record(ctx context.Context, a mockprovider.Attempt) (mockprovider.Result, error) {
	key, payload, err := a.Fingerprints()
	if err != nil {
		return mockprovider.Result{}, err
	}
	if s.DB == nil {
		return mockprovider.Result{}, errors.New("provider database unavailable")
	}
	var result mockprovider.Result
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO mock_provider_keys (key_hash,payload_hash)
            VALUES ($1,$2) ON CONFLICT DO NOTHING`, key[:], payload[:])
		if err != nil {
			return err
		}
		var same bool
		var id *string
		err = tx.QueryRow(ctx, `SELECT payload_hash=$2, message_id::text
            FROM mock_provider_keys WHERE key_hash=$1 FOR UPDATE`, key[:], payload[:]).Scan(&same, &id)
		if err != nil {
			return err
		}
		result.Outcome = s.Config.Decide(tag.RowsAffected() == 1, same, id != nil)
		switch result.Outcome {
		case mockprovider.Replay:
			result.MessageID = *id
		case mockprovider.Accepted, mockprovider.Disconnect:
			err = tx.QueryRow(ctx, `UPDATE mock_provider_keys
                SET message_id=gen_random_uuid(), accepted_at=clock_timestamp()
                WHERE key_hash=$1 AND message_id IS NULL RETURNING message_id::text`, key[:]).Scan(&result.MessageID)
			if err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO mock_provider_attempts
            (key_hash,received_at,channel,outcome) VALUES ($1,$2,$3,$4)`,
			key[:], a.ReceivedAt, a.Message.Channel, string(result.Outcome))
		return err
	})
	if err != nil {
		return mockprovider.Result{}, err
	}
	return result, nil
}
