package service

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"

	"github.com/bytedance/gopkg/util/gopool"
)

const (
	slaResultCleanupInterval = time.Minute
	slaResultCleanupBatch    = 500
	slaResultCleanupRounds   = 20
)

var slaResultCleanupOnce sync.Once

func StartSLAResultCleanupTask() {
	if !common.IsMasterNode {
		return
	}
	slaResultCleanupOnce.Do(func() {
		const retentionEnv = "SLA_RESULT_RETENTION_HOURS"
		hours := common.GetEnvOrDefault(retentionEnv, 24)
		if hours == 0 {
			return
		}
		if hours < 0 || hours > int((1<<63-1)/time.Hour) {
			common.SysError(fmt.Sprintf("invalid %s=%d, using 24 hours", retentionEnv, hours))
			hours = 24
		}
		retention := time.Duration(hours) * time.Hour
		gopool.Go(func() {
			ticker := time.NewTicker(slaResultCleanupInterval)
			defer ticker.Stop()
			for {
				cleanupExpiredSLAResults(retention)
				<-ticker.C
			}
		})
	})
}

func cleanupExpiredSLAResults(retention time.Duration) {
	ctx, cancel := context.WithTimeout(context.Background(), slaResultCleanupInterval/2)
	defer cancel()
	cutoff := time.Now().Add(-retention).Unix()
	for round := 0; round < slaResultCleanupRounds; round++ {
		deleted, err := model.DeleteExpiredSLAResultsBatch(ctx, cutoff, slaResultCleanupBatch)
		if err != nil {
			logger.LogWarn(ctx, fmt.Sprintf("SLA result cleanup failed: %v", err))
			return
		}
		if deleted < slaResultCleanupBatch {
			return
		}
	}
}
