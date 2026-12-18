package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const DefaultWebsiteSessionPrefix = "authentication:website:"

type WebsiteSession struct {
	Id        string `json:"id"`
	UserId    int    `json:"user_id"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

func (session *WebsiteSession) Lifetime() time.Duration {
	expiry := time.Unix(session.ExpiresAt, 0)
	createdAt := time.Unix(session.CreatedAt, 0)
	return expiry.Sub(createdAt)
}

func (session *WebsiteSession) Remaining() time.Duration {
	expiry := time.Unix(session.ExpiresAt, 0)
	return max(time.Until(expiry), 0)
}

func (session *WebsiteSession) Expired() bool {
	return session.Remaining() <= 0
}

func (session *WebsiteSession) Token() string {
	if session.UserId <= 0 {
		return ""
	}
	if session.Id == "" {
		return ""
	}
	return strconv.Itoa(session.UserId) + ":" + session.Id
}

func ResolveWebsiteSessionToken(token string) (int, string, bool) {
	rawUserId, sessionId, ok := strings.Cut(token, ":")
	if !ok {
		return 0, "", false
	}
	if rawUserId == "" || sessionId == "" {
		return 0, "", false
	}

	userId, err := strconv.Atoi(rawUserId)
	if err != nil {
		return 0, "", false
	}
	if userId <= 0 {
		return 0, "", false
	}

	return userId, sessionId, true
}

type WebsiteSessionStore struct {
	Redis  redis.Cmdable
	Prefix string
}

func NewWebsiteSessionStore(client redis.Cmdable) *WebsiteSessionStore {
	return &WebsiteSessionStore{
		Redis:  client,
		Prefix: DefaultWebsiteSessionPrefix,
	}
}

func WebsiteSessionRedisKey(userId int) string {
	return DefaultWebsiteSessionPrefix + strconv.Itoa(userId)
}

func (store *WebsiteSessionStore) WebsiteSessionRedisKey(userId int) string {
	prefix := DefaultWebsiteSessionPrefix
	if store != nil && store.Prefix != "" {
		prefix = store.Prefix
	}
	return prefix + strconv.Itoa(userId)
}

func NewWebsiteSession(userId int, now time.Time, ttl time.Duration) (*WebsiteSession, error) {
	if userId <= 0 {
		return nil, ErrInvalidUserId
	}
	if now.IsZero() {
		now = time.Now()
	}
	if ttl <= 0 {
		return nil, ErrExpiredToken
	}

	return &WebsiteSession{
		Id:        GenerateTokenId(),
		UserId:    userId,
		CreatedAt: now.Unix(),
		ExpiresAt: now.Add(ttl).Unix(),
	}, nil
}

func (store *WebsiteSessionStore) Create(ctx context.Context, userId int, now time.Time, ttl time.Duration) (*WebsiteSession, error) {
	session, err := NewWebsiteSession(userId, now, ttl)
	if err != nil {
		return nil, err
	}

	if err := store.Upsert(ctx, session, now); err != nil {
		return nil, err
	}

	return session, nil
}

func (store *WebsiteSessionStore) Upsert(ctx context.Context, session *WebsiteSession, now time.Time) error {
	if store.Redis == nil {
		return ErrMissingSessionStore
	}
	if session.UserId <= 0 {
		return ErrInvalidUserId
	}
	if session.Id == "" {
		return ErrMissingTokenId
	}
	if now.IsZero() {
		now = time.Now()
	}

	ttl := time.Unix(session.ExpiresAt, 0).Sub(now)
	if ttl <= 0 {
		return ErrExpiredToken
	}
	if ttl < time.Second {
		ttl = time.Second
	}

	payload, err := json.Marshal(session)
	if err != nil {
		return fmt.Errorf("authentication: marshal website session: %w", err)
	}

	key := store.WebsiteSessionRedisKey(session.UserId)
	pipe := store.Redis.TxPipeline()
	pipe.HSet(ctx, key, session.Id, payload)
	pipe.HExpire(ctx, key, ttl, session.Id)
	_, err = pipe.Exec(ctx)
	return err
}

func (store *WebsiteSessionStore) Get(ctx context.Context, userId int, sessionId string) (*WebsiteSession, error) {
	if store.Redis == nil {
		return nil, ErrMissingSessionStore
	}
	if userId <= 0 {
		return nil, ErrInvalidUserId
	}
	if sessionId == "" {
		return nil, ErrMissingTokenId
	}

	payload, err := store.Redis.HGet(ctx, store.WebsiteSessionRedisKey(userId), sessionId).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var session WebsiteSession
	if err := json.Unmarshal(payload, &session); err != nil {
		return nil, fmt.Errorf("authentication: decode website session: %w", err)
	}
	if session.UserId != userId {
		return nil, nil
	}
	if session.Id != sessionId {
		return nil, nil
	}

	return &session, nil
}

func (store *WebsiteSessionStore) Validate(ctx context.Context, token string, now time.Time) (*WebsiteSession, error) {
	if now.IsZero() {
		now = time.Now()
	}

	userId, sessionId, ok := ResolveWebsiteSessionToken(token)
	if !ok {
		return nil, nil
	}

	session, err := store.Get(ctx, userId, sessionId)
	if err != nil {
		return nil, err
	}
	if session == nil {
		return nil, nil
	}
	if now.Unix() > session.ExpiresAt {
		return nil, nil
	}

	return session, nil
}

func (store *WebsiteSessionStore) Delete(ctx context.Context, userId int, sessionId string) error {
	if store.Redis == nil {
		return ErrMissingSessionStore
	}
	if userId <= 0 {
		return ErrInvalidUserId
	}
	if sessionId == "" {
		return ErrMissingTokenId
	}
	return store.Redis.HDel(ctx, store.WebsiteSessionRedisKey(userId), sessionId).Err()
}

func (store *WebsiteSessionStore) DeleteToken(ctx context.Context, token string) error {
	userId, sessionId, ok := ResolveWebsiteSessionToken(token)
	if !ok {
		return ErrInvalidToken
	}
	return store.Delete(ctx, userId, sessionId)
}

func (store *WebsiteSessionStore) DeleteAll(ctx context.Context, userId int) error {
	if store.Redis == nil {
		return ErrMissingSessionStore
	}
	if userId <= 0 {
		return ErrInvalidUserId
	}
	return store.Redis.Del(ctx, store.WebsiteSessionRedisKey(userId)).Err()
}
