package bancho

import (
	"context"
	"fmt"
	"strconv"

	"github.com/osuTitanic/titanic/internal/constants"
	"github.com/redis/go-redis/v9"
)

type Status struct {
	UserId          int                    `redis:"-"`
	Action          constants.ClientStatus `redis:"action"`
	Text            string                 `redis:"text"`
	Mods            constants.Mods         `redis:"mods"`
	Mode            constants.Mode         `redis:"mode"`
	BeatmapChecksum string                 `redis:"beatmap_checksum"`
	BeatmapId       int                    `redis:"beatmap_id"`
	ClientHash      string                 `redis:"hash"`
	ClientVersion   int                    `redis:"version"`
	ClientString    string                 `redis:"version_string"`
}

var requiredStatusFields = [...]string{
	"action",
	"text",
	"mods",
	"mode",
	"beatmap_checksum",
	"beatmap_id",
	"hash",
	"version",
	"version_string",
}

type StatusStore struct {
	client redis.Cmdable
}

func NewStatusStore(client redis.Cmdable) *StatusStore {
	return &StatusStore{client: client}
}

func (store *StatusStore) Exists(ctx context.Context, userId int) (bool, error) {
	exists, err := store.client.Exists(ctx, statusKey(userId)).Result()
	if err != nil {
		return false, fmt.Errorf("check bancho status for user %d: %w", userId, err)
	}
	return exists > 0, nil
}

func (store *StatusStore) Get(ctx context.Context, userId int) (*Status, error) {
	cmd := store.client.HGetAll(ctx, statusKey(userId))

	values, err := cmd.Result()
	if err != nil {
		return nil, fmt.Errorf("get bancho status for user %d: %w", userId, err)
	}
	if len(values) == 0 {
		return nil, nil
	}

	// Ensure fields are not missing (scan doesn't care if they are)
	for _, field := range requiredStatusFields {
		if _, ok := values[field]; !ok {
			return nil, invalidStatus("missing %s", field)
		}
	}

	status := &Status{
		UserId: userId,
	}
	if err := cmd.Scan(status); err != nil {
		return nil, invalidStatus("%w", err)
	}
	if err := validateStatus(status); err != nil {
		return nil, err
	}

	return status, nil
}

func (store *StatusStore) Set(ctx context.Context, userId int, status *Status) error {
	if err := validateStatus(status); err != nil {
		return err
	}

	fields := map[string]any{
		"action":           int8(status.Action),
		"text":             status.Text,
		"mods":             uint32(status.Mods),
		"mode":             int8(status.Mode),
		"beatmap_checksum": status.BeatmapChecksum,
		"beatmap_id":       status.BeatmapId,
	}
	if status.ClientHash != "" {
		fields["hash"] = status.ClientHash
	}
	if status.ClientVersion != 0 {
		fields["version"] = status.ClientVersion
	}
	if status.ClientString != "" {
		fields["version_string"] = status.ClientString
	}
	key := statusKey(userId)

	pipe := store.client.Pipeline()
	pipe.HSet(ctx, key, fields)

	if status.ClientHash == "" {
		pipe.HSetNX(ctx, key, "hash", "")
	}
	if status.ClientVersion == 0 {
		pipe.HSetNX(ctx, key, "version", 0)
	}
	if status.ClientString == "" {
		pipe.HSetNX(ctx, key, "version_string", "Unknown")
	}

	if _, err := pipe.Exec(ctx); err != nil {
		return fmt.Errorf("update bancho status for user %d: %w", userId, err)
	}
	return nil
}

func (store *StatusStore) Delete(ctx context.Context, userId int) error {
	if err := store.client.Del(ctx, statusKey(userId)).Err(); err != nil {
		return fmt.Errorf("delete bancho status for user %d: %w", userId, err)
	}
	return nil
}

func statusKey(userId int) string {
	return "bancho:status:" + strconv.Itoa(userId)
}

func invalidStatus(format string, a ...any) error {
	return fmt.Errorf("invalid bancho status: %w", fmt.Errorf(format, a...))
}

func validateStatus(status *Status) error {
	if status == nil {
		return invalidStatus("status is nil")
	}
	if !status.Action.Valid() {
		return invalidStatus("invalid action %d", status.Action)
	}
	if !status.Mods.Valid() {
		return invalidStatus("invalid mods %d", status.Mods)
	}
	if !status.Mode.Valid() {
		return invalidStatus("invalid mode %d", status.Mode)
	}
	return nil
}
