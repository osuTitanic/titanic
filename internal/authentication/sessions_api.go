package authentication

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

const DefaultSessionPrefix = "authentication:session:"

var (
	ErrMissingSessionStore = errors.New("authentication: missing session store")
	ErrMissingClaims       = errors.New("authentication: missing token claims")
	ErrInvalidUserId       = errors.New("authentication: invalid user id")
)

type Session struct {
	TokenId  string      `json:"token_id"`
	UserId   int         `json:"user_id"`
	Source   TokenSource `json:"source"`
	Type     TokenType   `json:"type"`
	IssuedAt int64       `json:"issued_at"`
	Expiry   int64       `json:"expiry"`
}

type SessionStore struct {
	Redis  redis.Cmdable
	Prefix string
}

func NewSessionStore(client redis.Cmdable) *SessionStore {
	return &SessionStore{
		Redis:  client,
		Prefix: DefaultSessionPrefix,
	}
}

func SessionRedisKey(userId int) string {
	return DefaultSessionPrefix + strconv.Itoa(userId)
}

func (store *SessionStore) SessionRedisKey(userId int) string {
	prefix := DefaultSessionPrefix
	if store != nil && store.Prefix != "" {
		prefix = store.Prefix
	}
	return prefix + strconv.Itoa(userId)
}

func NewSessionFromClaims(claims *TokenClaims) (*Session, error) {
	if claims == nil {
		return nil, ErrMissingClaims
	}
	if claims.Id <= 0 {
		return nil, ErrInvalidUserId
	}
	if claims.TokenId == "" {
		return nil, ErrMissingTokenId
	}
	if claims.Type != TokenTypeAccess && claims.Type != TokenTypeRefresh {
		return nil, ErrInvalidTokenType
	}

	return &Session{
		TokenId:  claims.TokenId,
		UserId:   claims.Id,
		Source:   claims.Source,
		Type:     claims.Type,
		IssuedAt: claims.IssuedAt,
		Expiry:   claims.Expiry,
	}, nil
}

func (store *SessionStore) Upsert(ctx context.Context, claims *TokenClaims, now time.Time) (*Session, error) {
	if store.Redis == nil {
		return nil, ErrMissingSessionStore
	}
	if now.IsZero() {
		now = time.Now()
	}

	session, err := NewSessionFromClaims(claims)
	if err != nil {
		return nil, err
	}

	ttl := time.Unix(session.Expiry, 0).Sub(now)
	if ttl <= 0 {
		return nil, ErrExpiredToken
	}
	if ttl < time.Second {
		ttl = time.Second
	}

	payload, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("authentication: marshal session: %w", err)
	}

	key := store.SessionRedisKey(session.UserId)
	pipe := store.Redis.TxPipeline()
	pipe.HSet(ctx, key, session.TokenId, payload)
	pipe.HExpire(ctx, key, ttl, session.TokenId)
	if _, err := pipe.Exec(ctx); err != nil {
		return nil, err
	}

	return session, nil
}

func (store *SessionStore) Get(ctx context.Context, userId int, tokenId string) (*Session, error) {
	if store.Redis == nil {
		return nil, ErrMissingSessionStore
	}
	if userId <= 0 {
		return nil, ErrInvalidUserId
	}
	if tokenId == "" {
		return nil, ErrMissingTokenId
	}

	payload, err := store.Redis.HGet(ctx, store.SessionRedisKey(userId), tokenId).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var session Session
	if err := json.Unmarshal(payload, &session); err != nil {
		return nil, fmt.Errorf("authentication: decode session: %w", err)
	}
	if session.UserId != userId || session.TokenId != tokenId {
		return nil, nil
	}

	return &session, nil
}

func (store *SessionStore) Validate(ctx context.Context, claims *TokenClaims, now time.Time) (bool, error) {
	if claims.Id <= 0 {
		return false, ErrInvalidUserId
	}
	if now.IsZero() {
		now = time.Now()
	}
	if now.Unix() > claims.Expiry {
		return false, ErrExpiredToken
	}

	session, err := store.Get(ctx, claims.Id, claims.TokenId)
	if err != nil {
		return false, err
	}
	if session == nil {
		return false, nil
	}

	if session.TokenId != claims.TokenId {
		return false, nil
	}
	if session.UserId != claims.Id {
		return false, nil
	}
	if session.Source != claims.Source {
		return false, nil
	}
	if session.Type != claims.Type {
		return false, nil
	}
	if session.IssuedAt != claims.IssuedAt {
		return false, nil
	}
	if session.Expiry != claims.Expiry {
		return false, nil
	}
	if now.Unix() > session.Expiry {
		return false, nil
	}

	return true, nil
}

func (store *SessionStore) Delete(ctx context.Context, userId int, tokenId string) error {
	if store.Redis == nil {
		return ErrMissingSessionStore
	}
	if userId <= 0 {
		return ErrInvalidUserId
	}
	if tokenId == "" {
		return ErrMissingTokenId
	}
	return store.Redis.HDel(ctx, store.SessionRedisKey(userId), tokenId).Err()
}

func (store *SessionStore) DeleteClaims(ctx context.Context, claims *TokenClaims) error {
	if claims == nil {
		return ErrMissingClaims
	}
	return store.Delete(ctx, claims.Id, claims.TokenId)
}

func (store *SessionStore) DeleteAll(ctx context.Context, userId int) error {
	if store.Redis == nil {
		return ErrMissingSessionStore
	}
	if userId <= 0 {
		return ErrInvalidUserId
	}
	return store.Redis.Del(ctx, store.SessionRedisKey(userId)).Err()
}
