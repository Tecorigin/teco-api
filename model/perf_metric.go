package model

import (
	"math"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// PerfMetric stores aggregated relay performance metrics for the model square.
type PerfMetric struct {
	Id             int    `json:"id" gorm:"primaryKey"`
	ModelName      string `json:"model_name" gorm:"size:128;uniqueIndex:idx_perf_model_group_bucket,priority:1"`
	Group          string `json:"group" gorm:"column:group;size:64;uniqueIndex:idx_perf_model_group_bucket,priority:2"`
	BucketTs       int64  `json:"bucket_ts" gorm:"uniqueIndex:idx_perf_model_group_bucket,priority:3;index:idx_perf_bucket_ts"`
	RequestCount   int64  `json:"-" gorm:"default:0"`
	SuccessCount   int64  `json:"-" gorm:"default:0"`
	TotalLatencyMs int64  `json:"-" gorm:"default:0"`
	TtftSumMs      int64  `json:"-" gorm:"default:0"`
	TtftCount      int64  `json:"-" gorm:"default:0"`
	OutputTokens   int64  `json:"-" gorm:"default:0"`
	GenerationMs   int64  `json:"-" gorm:"default:0"`
}

func (PerfMetric) TableName() string {
	return "perf_metrics"
}

func UpsertPerfMetric(metric *PerfMetric) error {
	if metric == nil || metric.RequestCount == 0 {
		return nil
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{
			{Name: "model_name"},
			{Name: "group"},
			{Name: "bucket_ts"},
		},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"request_count":    gorm.Expr("perf_metrics.request_count + ?", metric.RequestCount),
			"success_count":    gorm.Expr("perf_metrics.success_count + ?", metric.SuccessCount),
			"total_latency_ms": gorm.Expr("perf_metrics.total_latency_ms + ?", metric.TotalLatencyMs),
			"ttft_sum_ms":      gorm.Expr("perf_metrics.ttft_sum_ms + ?", metric.TtftSumMs),
			"ttft_count":       gorm.Expr("perf_metrics.ttft_count + ?", metric.TtftCount),
			"output_tokens":    gorm.Expr("perf_metrics.output_tokens + ?", metric.OutputTokens),
			"generation_ms":    gorm.Expr("perf_metrics.generation_ms + ?", metric.GenerationMs),
		}),
	}).Create(metric).Error
}

func GetPerfMetrics(modelName string, group string, startTs int64, endTs int64) ([]PerfMetric, error) {
	var metrics []PerfMetric
	query := DB.Model(&PerfMetric{}).
		Where("model_name = ? AND bucket_ts >= ? AND bucket_ts <= ?", modelName, startTs, endTs)
	if group != "" {
		query = query.Where(commonGroupCol+" = ?", group)
	}
	err := query.Order("bucket_ts ASC").Find(&metrics).Error
	return metrics, err
}

type PerfMetricSummary struct {
	ModelName      string `json:"model_name"`
	RequestCount   int64  `json:"request_count"`
	SuccessCount   int64  `json:"success_count"`
	TotalLatencyMs int64  `json:"total_latency_ms"`
	OutputTokens   int64  `json:"output_tokens"`
	GenerationMs   int64  `json:"generation_ms"`
}

type PerfMetricSummaryBucket struct {
	ModelName      string `json:"model_name"`
	BucketTs       int64  `json:"bucket_ts"`
	RequestCount   int64  `json:"request_count"`
	SuccessCount   int64  `json:"success_count"`
	TotalLatencyMs int64  `json:"total_latency_ms"`
	OutputTokens   int64  `json:"output_tokens"`
	GenerationMs   int64  `json:"generation_ms"`
}

func GetPerfMetricsSummaryAll(startTs int64, endTs int64, groups []string) ([]PerfMetricSummary, error) {
	var summaries []PerfMetricSummary
	query := DB.Model(&PerfMetric{}).
		Select("model_name, SUM(request_count) as request_count, SUM(success_count) as success_count, SUM(total_latency_ms) as total_latency_ms, SUM(output_tokens) as output_tokens, SUM(generation_ms) as generation_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return summaries, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name").
		Having("SUM(request_count) > 0").
		Find(&summaries).Error
	return summaries, err
}

func GetPerfMetricsSummaryBucketsAll(startTs int64, endTs int64, groups []string) ([]PerfMetricSummaryBucket, error) {
	var summaries []PerfMetricSummaryBucket
	query := DB.Model(&PerfMetric{}).
		Select("model_name, bucket_ts, SUM(request_count) as request_count, SUM(success_count) as success_count, SUM(total_latency_ms) as total_latency_ms, SUM(output_tokens) as output_tokens, SUM(generation_ms) as generation_ms").
		Where("bucket_ts >= ? AND bucket_ts <= ?", startTs, endTs)
	if groups != nil {
		if len(groups) == 0 {
			return summaries, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}
	err := query.
		Group("model_name, bucket_ts").
		Having("SUM(request_count) > 0").
		Order("bucket_ts ASC").
		Find(&summaries).Error
	return summaries, err
}

func DeletePerfMetricsBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("bucket_ts < ?", cutoffTs).Delete(&PerfMetric{}).Error
}

func PerfMetricStartTime(hours int) int64 {
	if hours <= 0 {
		hours = 24
	}
	return time.Now().Add(-time.Duration(hours) * time.Hour).Unix()
}

// PerfMetricSample stores per-request samples for percentile and SLO analytics.
type PerfMetricSample struct {
	Id            int64  `json:"id" gorm:"primaryKey"`
	ModelName     string `json:"model_name" gorm:"size:128;index:idx_perf_sample_model_bucket,priority:1;index:idx_perf_sample_bucket"`
	Group         string `json:"group" gorm:"column:group;size:64;index:idx_perf_sample_model_bucket,priority:2"`
	BucketTs      int64  `json:"bucket_ts" gorm:"index:idx_perf_sample_model_bucket,priority:3;index:idx_perf_sample_bucket"`
	LatencyMs     int64  `json:"latency_ms" gorm:"default:0"`
	TtftMs        int64  `json:"ttft_ms" gorm:"default:0"`
	TpotMs        int64  `json:"tpot_ms" gorm:"default:0"`
	HasTtft       bool   `json:"has_ttft" gorm:"default:false"`
	OutputTokens  int64  `json:"output_tokens" gorm:"default:0"`
	Success       bool   `json:"success"`
	IsChannelTest bool   `json:"-" gorm:"default:false;index:idx_perf_sample_slo,priority:1"`
	IsAdminUser   bool   `json:"-" gorm:"default:false"`
	CreatedAt     int64  `json:"created_at" gorm:"index:idx_perf_sample_created_at;index:idx_perf_sample_slo,priority:2"`
}

func (PerfMetricSample) TableName() string {
	return "perf_metric_samples"
}

func CreatePerfMetricSample(sample *PerfMetricSample) error {
	if sample == nil || sample.ModelName == "" {
		return nil
	}
	return DB.Create(sample).Error
}

func DeletePerfMetricSamplesBefore(cutoffTs int64) error {
	if cutoffTs <= 0 {
		return nil
	}
	return DB.Where("created_at < ?", cutoffTs).Delete(&PerfMetricSample{}).Error
}

type ModelSLOStatsRow struct {
	ModelName       string  `json:"model_name"`
	RequestCount    int64   `json:"request_count"`
	SuccessCount    int64   `json:"success_count"`
	Rpm             float64 `json:"rpm"`
	Tpm             float64 `json:"tpm"`
	P99LatencyMs    int64   `json:"p99_latency_ms"`
	P99TtftMs       int64   `json:"p99_ttft_ms"`
	P99TpotMs       int64   `json:"p99_tpot_ms"`
	TpotSampleCount int64   `json:"tpot_sample_count"`
	Slo             float64 `json:"slo"`
}

func GetModelSLOStats(startTs int64, endTs int64, modelName string, groups []string, sloTtftThresholdMs int64, sloTpotThresholdMs int64) ([]ModelSLOStatsRow, error) {
	query := DB.Model(&PerfMetricSample{}).
		Select("model_name, bucket_ts, latency_ms, ttft_ms, tpot_ms, has_ttft, output_tokens, success").
		Where("created_at >= ? AND created_at <= ? AND is_channel_test = ? AND is_admin_user = ?", startTs, endTs, false, false)
	if modelName != "" {
		query = query.Where("model_name LIKE ? ESCAPE '!'", "%"+escapeLikeValue(modelName)+"%")
	}
	if groups != nil {
		if len(groups) == 0 {
			return nil, nil
		}
		query = query.Where(commonGroupCol+" IN ?", groups)
	}

	sampleRows, err := query.Rows()
	if err != nil {
		return nil, err
	}
	defer sampleRows.Close()

	type agg struct {
		requestCount int64
		successCount int64
		outputTokens int64
		latencies    []int64
		ttfts        []int64
		tpots        []int64
		sloHits      int64
		bucketRpm    map[int64]int64
		bucketTpm    map[int64]int64
	}

	byModel := make(map[string]*agg)
	for sampleRows.Next() {
		var sample struct {
			ModelName    string
			BucketTs     int64
			LatencyMs    int64
			TtftMs       int64
			TpotMs       int64
			HasTtft      bool
			OutputTokens int64
			Success      bool
		}
		if err := sampleRows.Scan(
			&sample.ModelName,
			&sample.BucketTs,
			&sample.LatencyMs,
			&sample.TtftMs,
			&sample.TpotMs,
			&sample.HasTtft,
			&sample.OutputTokens,
			&sample.Success,
		); err != nil {
			return nil, err
		}

		current := byModel[sample.ModelName]
		if current == nil {
			current = &agg{}
			current.bucketRpm = make(map[int64]int64)
			current.bucketTpm = make(map[int64]int64)
			byModel[sample.ModelName] = current
		}
		current.requestCount++
		if sample.Success {
			current.successCount++
		}
		current.outputTokens += sample.OutputTokens
		current.latencies = append(current.latencies, sample.LatencyMs)
		current.ttfts = append(current.ttfts, sample.TtftMs)
		if sample.Success && sample.HasTtft && sample.OutputTokens >= 2 && sample.TpotMs > 0 {
			current.tpots = append(current.tpots, sample.TpotMs)
		}
		current.bucketRpm[sample.BucketTs]++
		current.bucketTpm[sample.BucketTs] += sample.OutputTokens
		// SLO = success AND TTFT <= thresholdA AND TPOT <= thresholdB
		if sample.Success && sample.TtftMs > 0 && sample.TtftMs <= sloTtftThresholdMs && sample.TpotMs > 0 && sample.TpotMs <= sloTpotThresholdMs {
			current.sloHits++
		}
	}
	if err := sampleRows.Err(); err != nil {
		return nil, err
	}
	if len(byModel) == 0 {
		return []ModelSLOStatsRow{}, nil
	}

	rows := make([]ModelSLOStatsRow, 0, len(byModel))
	for name, current := range byModel {
		peakRPM := peakBucketValue(current.bucketRpm)
		peakTPM := peakBucketValue(current.bucketTpm)
		rows = append(rows, ModelSLOStatsRow{
			ModelName:       name,
			RequestCount:    current.requestCount,
			SuccessCount:    current.successCount,
			Rpm:             float64(peakRPM),
			Tpm:             float64(peakTPM),
			P99LatencyMs:    percentileInt64(current.latencies, 0.99),
			P99TtftMs:       percentileInt64(current.ttfts, 0.99),
			P99TpotMs:       percentileInt64(current.tpots, 0.99),
			TpotSampleCount: int64(len(current.tpots)),
			Slo:             percent(current.sloHits, current.requestCount),
		})
	}

	sort.Slice(rows, func(i, j int) bool {
		return rows[i].RequestCount > rows[j].RequestCount
	})
	return rows, nil
}

func percentileInt64(values []int64, p float64) int64 {
	if len(values) == 0 {
		return 0
	}
	sort.Slice(values, func(i, j int) bool {
		return values[i] < values[j]
	})
	idx := int(math.Ceil(float64(len(values))*p)) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(values) {
		idx = len(values) - 1
	}
	return values[idx]
}

func percent(hit int64, total int64) float64 {
	if total <= 0 {
		return 0
	}
	return math.Round((float64(hit)/float64(total))*10000) / 100
}

func peakBucketValue(values map[int64]int64) int64 {
	var peak int64
	for _, value := range values {
		if value > peak {
			peak = value
		}
	}
	return peak
}

func escapeLikeValue(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	value = strings.ReplaceAll(value, "_", "!_")
	return value
}
