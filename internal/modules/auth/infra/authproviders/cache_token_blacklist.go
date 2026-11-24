package authproviders

import (
	"context"
	"time"

	"golang_boilerplate_module/internal/modules/auth/authdomain/authprovider"
	"golang_boilerplate_module/internal/shared/domain/providers"
)

const blacklistKeyPrefix = "blacklist:"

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
