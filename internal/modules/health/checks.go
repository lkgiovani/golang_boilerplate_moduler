package health

import (
	"context"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type databaseCheck struct{ db *gorm.DB }

func (databaseCheck) Name() string { return "database" }

func (c databaseCheck) Check(ctx context.Context) error {
	sqlDB, err := c.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

type redisCheck struct{ client *redis.Client }

func (redisCheck) Name() string { return "redis" }

func (c redisCheck) Check(ctx context.Context) error {
	return c.client.Ping(ctx).Err()
}

// NewChecks lists the dependencies the service needs to be ready.
func NewChecks(db *gorm.DB, client *redis.Client) []Check {
	return []Check{databaseCheck{db: db}, redisCheck{client: client}}
}
