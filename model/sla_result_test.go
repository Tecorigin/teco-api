package model

import (
	"context"
	"os"
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestSLAResultAggregation(t *testing.T) {
	database, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	testSLAResultAggregation(t, database)
}

func TestSLAResultAggregationPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set TEST_POSTGRES_DSN to run PostgreSQL SLA aggregation test")
	}
	database, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := database.DB()
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, sqlDB.Close()) })
	tx := database.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { require.NoError(t, tx.Rollback().Error) })
	require.NoError(t, tx.Exec("CREATE SCHEMA test_sla_result_aggregation").Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO test_sla_result_aggregation").Error)
	testSLAResultAggregation(t, tx)
}

func testSLAResultAggregation(t *testing.T, database *gorm.DB) {
	t.Helper()
	previous := DB
	DB = database
	t.Cleanup(func() { DB = previous })
	require.NoError(t, DB.AutoMigrate(&SLAResult{}, &SLABucket{}))
	failed := SLAResult{EventID: "request-model-0", RequestID: "request", Mode: "model", UserID: 1, Username: "alice", ModelName: "model", StartedAt: 610, FinishedAt: 899}
	require.NoError(t, RecordSLAResult(failed))
	require.NoError(t, RecordSLAResult(failed))
	success := failed
	success.EventID = "request-model-1"
	success.Succeeded = true
	require.NoError(t, RecordSLAResult(success))
	success.EventID = "request-model-2"
	success.StartedAt = 1200
	success.FinishedAt = 1210
	require.NoError(t, RecordSLAResult(success))
	success.EventID = "request-user"
	success.Mode = "user"
	success.StartedAt = 610
	require.NoError(t, RecordSLAResult(success))
	var buckets []SLABucket
	require.NoError(t, DB.Order("mode, bucket_ts").Find(&buckets).Error)
	require.Len(t, buckets, 3)
	assert.Equal(t, int64(2), buckets[0].Total)
	assert.Equal(t, int64(1), buckets[0].Failed)
	assert.Equal(t, int64(600), buckets[0].BucketTs)
	assert.Zero(t, buckets[1].Failed)
	assert.Equal(t, "user", buckets[2].Mode)
	assert.Equal(t, int64(600), buckets[2].BucketTs)
	assert.Zero(t, buckets[2].Failed)

	deleted, err := DeleteExpiredSLAResultsBatch(context.Background(), 1210, 1)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	deleted, err = DeleteExpiredSLAResultsBatch(context.Background(), 1210, 10)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	var remainingEvents []string
	require.NoError(t, DB.Model(&SLAResult{}).Order("event_id").Pluck("event_id", &remainingEvents).Error)
	assert.Equal(t, []string{"request-model-2", "request-user"}, remainingEvents)
	var retainedBuckets []SLABucket
	require.NoError(t, DB.Order("mode, bucket_ts").Find(&retainedBuckets).Error)
	assert.Equal(t, buckets, retainedBuckets)
}
