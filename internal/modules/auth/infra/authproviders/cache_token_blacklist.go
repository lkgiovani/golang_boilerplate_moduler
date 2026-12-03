package authproviders

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

const (
	blacklistKeyPrefix   = "blacklist:"
	userRevokedKeyPrefix = "revoked_before:"
)

// CacheTokenBlacklist implements authprovider.TokenBlacklist on the shared cache.
type CacheTokenBlacklist struct {
	cache providers.CacheProvider
}

func NewCacheTokenBlacklist(cache providers.CacheProvider) authprovider.TokenBlacklist {
	return &CacheTokenBlacklist{cache: cache}
}

func (b *CacheTokenBlacklist) Revoke(ctx context.Context, tokenID string, ttl time.Duration) error {
	return b.cache.Set(ctx, blacklistKeyPrefix+tokenID, "1", ttl)
}

func (b *CacheTokenBlacklist) IsRevoked(ctx context.Context, tokenID string) (bool, error) {
	return b.cache.Exists(ctx, blacklistKeyPrefix+tokenID)
}

func (b *CacheTokenBlacklist) RevokeUser(ctx context.Context, userID int64, at time.Time, ttl time.Duration) error {
	// Milliseconds, like the iat the tokens carry: a token issued a moment
	// before the revocation, in the same second, is still caught.
	return b.cache.Set(ctx, userRevokedKey(userID), strconv.FormatInt(at.UnixMilli(), 10), ttl)
}

func (b *CacheTokenBlacklist) UserRevokedBefore(ctx context.Context, userID int64) (time.Time, bool, error) {
	raw, err := b.cache.Get(ctx, userRevokedKey(userID))
	if errors.Is(err, providers.ErrCacheMiss) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	millis, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("corrupt revocation entry")
	}
	return time.UnixMilli(millis), true, nil
}

func userRevokedKey(userID int64) string {
	return userRevokedKeyPrefix + strconv.FormatInt(userID, 10)
}
