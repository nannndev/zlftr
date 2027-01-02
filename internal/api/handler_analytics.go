package api

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/username/zlftr/internal/crypto"
	"github.com/username/zlftr/internal/platform"
)

type analyticsSummaryDTO struct {
	TotalViews     int64   `json:"total_views"`
	TotalLikes     int64   `json:"total_likes"`
	TotalComments  int64   `json:"total_comments"`
	TotalShares    int64   `json:"total_shares"`
	TotalSaves     int64   `json:"total_saves"`
	EngagementRate float64 `json:"engagement_rate"`
	TotalPosts     int64   `json:"total_posts"`
	PublishedJobs  int64   `json:"published_jobs"`
	FailedJobs     int64   `json:"failed_jobs"`
	PendingJobs    int64   `json:"pending_jobs"`
	SuccessRate    float64 `json:"success_rate"`
}

type analyticsPlatformDTO struct {
	Platform       string  `json:"platform"`
	Views          int64   `json:"views"`
	Likes          int64   `json:"likes"`
	Comments       int64   `json:"comments"`
	Shares         int64   `json:"shares"`
	Saves          int64   `json:"saves"`
	EngagementRate float64 `json:"engagement_rate"`
	Published      int64   `json:"published"`
	Failed         int64   `json:"failed"`
	Pending        int64   `json:"pending"`
}

type analyticsDailyDTO struct {
	Date      string `json:"date"`
	Views     int64  `json:"views"`
	Likes     int64  `json:"likes"`
	Comments  int64  `json:"comments"`
	Shares    int64  `json:"shares"`
	Published int64  `json:"published"`
}

type analyticsTopVideoDTO struct {
	JobID          string  `json:"job_id"`
	PostID         string  `json:"post_id"`
	Title          string  `json:"title"`
	Platform       string  `json:"platform"`
	AccountName    string  `json:"account_name"`
	Permalink      string  `json:"permalink"`
	Views          int64   `json:"views"`
	Likes          int64   `json:"likes"`
	Comments       int64   `json:"comments"`
	Shares         int64   `json:"shares"`
	EngagementRate float64 `json:"engagement_rate"`
	PublishedAt    string  `json:"published_at"`
}

var supportedPlatforms = []string{"instagram", "tiktok", "youtube"}

type analyticsOverviewData struct {
	Platform   string
	Days       int
	Summary    analyticsSummaryDTO
	ByPlatform []analyticsPlatformDTO
	Daily      []analyticsDailyDTO
	TopVideos  []analyticsTopVideoDTO
}

func parseAnalyticsFilter(r *http.Request) (string, int) {
	plat := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("platform")))
	switch plat {
	case "instagram", "tiktok", "youtube":
	default:
		plat = "all"
	}

	days := 30
	if rawDays := strings.TrimSpace(r.URL.Query().Get("days")); rawDays != "" {
		if parsed, err := strconv.Atoi(rawDays); err == nil {
			days = parsed
		}
	}
	if days < 1 {
		days = 1
	}
	if days > 365 {
		days = 365
	}
	return plat, days
}

func buildAnalyticsOverview(ctx context.Context, db *sql.DB, plat string, days int) (analyticsOverviewData, error) {
	windowExpr := fmt.Sprintf("-%d days", days)

	// 1. Per-platform breakdown
	targetPlatforms := supportedPlatforms
	if plat != "all" {
		targetPlatforms = []string{plat}
	}
	byPlatMap := make(map[string]*analyticsPlatformDTO, len(targetPlatforms))
	for _, p := range targetPlatforms {
		byPlatMap[p] = &analyticsPlatformDTO{Platform: p}
	}

	platFilterSQL := ""
	args := []any{windowExpr}
	if plat != "all" {
		platFilterSQL = " AND j.platform = ?"
		args = append(args, plat)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT
			j.platform,
			SUM(CASE WHEN j.status = 'published' THEN 1 ELSE 0 END) AS published_cnt,
			SUM(CASE WHEN j.status = 'failed' THEN 1 ELSE 0 END) AS failed_cnt,
			SUM(CASE WHEN j.status IN ('pending', 'processing', 'polling') THEN 1 ELSE 0 END) AS pending_cnt,
			COALESCE(SUM(pm.views), 0) AS views,
			COALESCE(SUM(pm.likes), 0) AS likes,
			COALESCE(SUM(pm.comments), 0) AS comments,
			COALESCE(SUM(pm.shares), 0) AS shares,
			COALESCE(SUM(pm.saves), 0) AS saves
		FROM publish_jobs j
		LEFT JOIN post_metrics pm ON pm.publish_job_id = j.id
		WHERE datetime(j.created_at) >= datetime('now', ?)`+platFilterSQL+`
		GROUP BY j.platform
	`, args...)
	if err != nil {
		return analyticsOverviewData{}, err
	}
	for rows.Next() {
		var p string
		var pub, fail, pend, views, likes, comments, shares, saves int64
		if err := rows.Scan(&p, &pub, &fail, &pend, &views, &likes, &comments, &shares, &saves); err == nil {
			entry, ok := byPlatMap[p]
			if !ok {
				entry = &analyticsPlatformDTO{Platform: p}
				byPlatMap[p] = entry
			}
			entry.Published = pub
			entry.Failed = fail
			entry.Pending = pend
			entry.Views = views
			entry.Likes = likes
			entry.Comments = comments
			entry.Shares = shares
			entry.Saves = saves
			entry.EngagementRate = platform.ComputeEngagementRate(platform.VideoMetrics{
				Views: views, Likes: likes, Comments: comments, Shares: shares, Saves: saves,
			})
		}
	}
	_ = rows.Close()

	byPlatform := make([]analyticsPlatformDTO, 0, len(targetPlatforms))
	var summary analyticsSummaryDTO
	for _, p := range targetPlatforms {
		entry := byPlatMap[p]
		byPlatform = append(byPlatform, *entry)
		summary.TotalViews += entry.Views
		summary.TotalLikes += entry.Likes
		summary.TotalComments += entry.Comments
		summary.TotalShares += entry.Shares
		summary.TotalSaves += entry.Saves
		summary.PublishedJobs += entry.Published
		summary.FailedJobs += entry.Failed
		summary.PendingJobs += entry.Pending
	}

	if plat == "all" {
		_ = db.QueryRowContext(ctx, `
			SELECT COUNT(1) FROM posts WHERE datetime(created_at) >= datetime('now', ?)
		`, windowExpr).Scan(&summary.TotalPosts)
	} else {
		_ = db.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT p.id)
			FROM posts p
			JOIN publish_jobs j ON j.post_id = p.id
			WHERE datetime(p.created_at) >= datetime('now', ?) AND j.platform = ?
		`, windowExpr, plat).Scan(&summary.TotalPosts)
	}

	summary.EngagementRate = platform.ComputeEngagementRate(platform.VideoMetrics{
		Views:    summary.TotalViews,
		Likes:    summary.TotalLikes,
		Comments: summary.TotalComments,
		Shares:   summary.TotalShares,
		Saves:    summary.TotalSaves,
	})
	if finished := summary.PublishedJobs + summary.FailedJobs; finished > 0 {
		summary.SuccessRate = math.Round(float64(summary.PublishedJobs)/float64(finished)*10000) / 100
	}

	// 2. Daily time series
	today := time.Now().UTC().Truncate(24 * time.Hour)
	startDate := today.AddDate(0, 0, -(days - 1))
	dailyMap := make(map[string]*analyticsDailyDTO, days)
	dailyKeys := make([]string, 0, days)
	for i := 0; i < days; i++ {
		d := startDate.AddDate(0, 0, i).Format("2006-01-02")
		dailyKeys = append(dailyKeys, d)
		dailyMap[d] = &analyticsDailyDTO{Date: d}
	}

	jobDailyArgs := []any{startDate.Format("2006-01-02")}
	jobDailySQL := `
		SELECT
			date(j.updated_at) AS d,
			COALESCE(SUM(pm.views), 0),
			COALESCE(SUM(pm.likes), 0),
			COALESCE(SUM(pm.comments), 0),
			COALESCE(SUM(pm.shares), 0),
			SUM(CASE WHEN j.status = 'published' THEN 1 ELSE 0 END)
		FROM publish_jobs j
		LEFT JOIN post_metrics pm ON pm.publish_job_id = j.id
		WHERE date(j.updated_at) >= ?`
	if plat != "all" {
		jobDailySQL += " AND j.platform = ?"
		jobDailyArgs = append(jobDailyArgs, plat)
	}
	jobDailySQL += " GROUP BY date(j.updated_at)"

	if jRows, err := db.QueryContext(ctx, jobDailySQL, jobDailyArgs...); err == nil {
		for jRows.Next() {
			var d string
			var views, likes, comments, shares, pub int64
			if err := jRows.Scan(&d, &views, &likes, &comments, &shares, &pub); err == nil {
				if entry, ok := dailyMap[d]; ok {
					entry.Views = views
					entry.Likes = likes
					entry.Comments = comments
					entry.Shares = shares
					entry.Published = pub
				}
			}
		}
		_ = jRows.Close()
	}

	snapArgs := []any{startDate.Format("2006-01-02")}
	snapSQL := `
		SELECT
			metric_date,
			COALESCE(SUM(views), 0),
			COALESCE(SUM(likes), 0),
			COALESCE(SUM(comments), 0),
			COALESCE(SUM(shares), 0),
			COALESCE(SUM(posts_published), 0)
		FROM analytics_snapshots
		WHERE metric_date >= ?`
	if plat != "all" {
		snapSQL += " AND platform = ?"
		snapArgs = append(snapArgs, plat)
	}
	snapSQL += " GROUP BY metric_date"

	if sRows, err := db.QueryContext(ctx, snapSQL, snapArgs...); err == nil {
		for sRows.Next() {
			var d string
			var views, likes, comments, shares, pub int64
			if err := sRows.Scan(&d, &views, &likes, &comments, &shares, &pub); err == nil {
				if entry, ok := dailyMap[d]; ok {
					entry.Views = views
					entry.Likes = likes
					entry.Comments = comments
					entry.Shares = shares
					entry.Published = pub
				}
			}
		}
		_ = sRows.Close()
	}

	daily := make([]analyticsDailyDTO, 0, len(dailyKeys))
	for _, k := range dailyKeys {
		daily = append(daily, *dailyMap[k])
	}

	// 3. Top videos
	topArgs := []any{windowExpr}
	topSQL := `
		SELECT
			j.id, j.post_id, p.title, j.platform,
			COALESCE(a.display_name, j.platform),
			COALESCE(j.platform_permalink, ''),
			COALESCE(pm.views, 0),
			COALESCE(pm.likes, 0),
			COALESCE(pm.comments, 0),
			COALESCE(pm.shares, 0),
			COALESCE(pm.engagement_rate, 0),
			j.updated_at
		FROM publish_jobs j
		JOIN posts p ON p.id = j.post_id
		LEFT JOIN accounts a ON a.id = j.account_id
		LEFT JOIN post_metrics pm ON pm.publish_job_id = j.id
		WHERE j.status = 'published'
		  AND datetime(j.created_at) >= datetime('now', ?)`
	if plat != "all" {
		topSQL += " AND j.platform = ?"
		topArgs = append(topArgs, plat)
	}
	topSQL += " ORDER BY COALESCE(pm.views, 0) DESC, j.updated_at DESC LIMIT 10"

	topVideos := make([]analyticsTopVideoDTO, 0)
	if tRows, err := db.QueryContext(ctx, topSQL, topArgs...); err == nil {
		for tRows.Next() {
			var v analyticsTopVideoDTO
			if err := tRows.Scan(
				&v.JobID, &v.PostID, &v.Title, &v.Platform,
				&v.AccountName, &v.Permalink,
				&v.Views, &v.Likes, &v.Comments, &v.Shares,
				&v.EngagementRate, &v.PublishedAt,
			); err == nil {
				topVideos = append(topVideos, v)
			}
		}
		_ = tRows.Close()
	}

	return analyticsOverviewData{
		Platform:   plat,
		Days:       days,
		Summary:    summary,
		ByPlatform: byPlatform,
		Daily:      daily,
		TopVideos:  topVideos,
	}, nil
}

func analyticsOverviewHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plat, days := parseAnalyticsFilter(r)
		data, err := buildAnalyticsOverview(r.Context(), db, plat, days)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"platform":    data.Platform,
			"days":        data.Days,
			"summary":     data.Summary,
			"by_platform": data.ByPlatform,
			"daily":       data.Daily,
			"top_videos":  data.TopVideos,
		})
	}
}

func analyticsExportCSVHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		plat, days := parseAnalyticsFilter(r)
		data, err := buildAnalyticsOverview(r.Context(), db, plat, days)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}

		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="zlftr-analytics.csv"`)
		w.WriteHeader(http.StatusOK)

		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"date", "platform", "views", "likes", "comments", "shares", "published"})
		for _, d := range data.Daily {
			_ = cw.Write([]string{
				d.Date,
				data.Platform,
				strconv.FormatInt(d.Views, 10),
				strconv.FormatInt(d.Likes, 10),
				strconv.FormatInt(d.Comments, 10),
				strconv.FormatInt(d.Shares, 10),
				strconv.FormatInt(d.Published, 10),
			})
		}

		_ = cw.Write([]string{})
		_ = cw.Write([]string{"job_id", "post_id", "title", "platform", "account_name", "permalink", "views", "likes", "comments", "shares", "engagement_rate", "published_at"})
		for _, v := range data.TopVideos {
			_ = cw.Write([]string{
				v.JobID,
				v.PostID,
				v.Title,
				v.Platform,
				v.AccountName,
				v.Permalink,
				strconv.FormatInt(v.Views, 10),
				strconv.FormatInt(v.Likes, 10),
				strconv.FormatInt(v.Comments, 10),
				strconv.FormatInt(v.Shares, 10),
				strconv.FormatFloat(v.EngagementRate, 'f', 2, 64),
				v.PublishedAt,
			})
		}
		cw.Flush()
	}
}

func syncAnalyticsHandler(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		synced, errCount := SyncPublishedMetrics(r.Context(), d.DB, d.Cipher, d.Providers, d.Broker)
		writeJSON(w, http.StatusOK, map[string]int{
			"synced": synced,
			"errors": errCount,
		})
	}
}

// SyncPublishedMetrics mengambil metrik terbaru dari setiap platform untuk publish_jobs yang sudah tayang,
// menyimpannya ke post_metrics, serta memperbarui snapshot harian di analytics_snapshots.
func SyncPublishedMetrics(
	ctx context.Context,
	db *sql.DB,
	cipher *crypto.Cipher,
	providers *platform.Registry,
	broker *SSEBroker,
) (synced int, errCount int) {
	if db == nil || providers == nil || cipher == nil {
		return 0, 0
	}

	rows, err := db.QueryContext(ctx, `
		SELECT j.id, j.platform, j.platform_post_id, a.access_token_enc
		FROM publish_jobs j
		JOIN accounts a ON a.id = j.account_id
		WHERE j.status = 'published'
		  AND j.platform_post_id IS NOT NULL
		  AND j.platform_post_id != ''
		  AND a.status = 'active'
	`)
	if err != nil {
		log.Printf("analytics sync query error: %v", err)
		return 0, 1
	}

	type syncTarget struct {
		jobID          string
		platform       string
		platformPostID string
		accessTokenEnc []byte
	}
	var targets []syncTarget
	for rows.Next() {
		var t syncTarget
		if err := rows.Scan(&t.jobID, &t.platform, &t.platformPostID, &t.accessTokenEnc); err == nil {
			targets = append(targets, t)
		}
	}
	_ = rows.Close()

	for _, t := range targets {
		prov, ok := providers.Get(t.platform)
		if !ok {
			continue
		}
		mp, ok := prov.(platform.MetricsProvider)
		if !ok {
			continue
		}
		accessToken, err := cipher.Decrypt(t.accessTokenEnc)
		if err != nil {
			log.Printf("analytics sync dekripsi token job %s gagal: %v", t.jobID, err)
			errCount++
			continue
		}

		metrics, err := mp.FetchVideoMetrics(ctx, accessToken, t.platformPostID)
		if err != nil {
			log.Printf("analytics sync fetch %s job %s gagal: %v", t.platform, t.jobID, err)
			errCount++
			continue
		}

		engRate := platform.ComputeEngagementRate(metrics)
		_, err = db.ExecContext(ctx, `
			INSERT INTO post_metrics (
				publish_job_id, platform, views, likes, comments, shares, saves, engagement_rate, fetched_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP)
			ON CONFLICT(publish_job_id) DO UPDATE SET
				views = excluded.views,
				likes = excluded.likes,
				comments = excluded.comments,
				shares = excluded.shares,
				saves = excluded.saves,
				engagement_rate = excluded.engagement_rate,
				fetched_at = CURRENT_TIMESTAMP
		`, t.jobID, t.platform, metrics.Views, metrics.Likes, metrics.Comments, metrics.Shares, metrics.Saves, engRate)
		if err != nil {
			log.Printf("analytics sync upsert post_metrics job %s gagal: %v", t.jobID, err)
			errCount++
			continue
		}
		synced++
	}

	// Perbarui snapshot harian untuk hari ini per platform
	today := time.Now().UTC().Format("2006-01-02")
	for _, p := range supportedPlatforms {
		var views, likes, comments, shares, pub int64
		_ = db.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(pm.views), 0),
				COALESCE(SUM(pm.likes), 0),
				COALESCE(SUM(pm.comments), 0),
				COALESCE(SUM(pm.shares), 0),
				COUNT(DISTINCT CASE WHEN j.status = 'published' THEN j.id END)
			FROM publish_jobs j
			LEFT JOIN post_metrics pm ON pm.publish_job_id = j.id
			WHERE j.platform = ? AND j.status = 'published'
		`, p).Scan(&views, &likes, &comments, &shares, &pub)

		if views > 0 || likes > 0 || comments > 0 || shares > 0 || pub > 0 {
			_, _ = db.ExecContext(ctx, `
				INSERT INTO analytics_snapshots (platform, metric_date, views, likes, comments, shares, posts_published)
				VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(platform, metric_date) DO UPDATE SET
					views = excluded.views,
					likes = excluded.likes,
					comments = excluded.comments,
					shares = excluded.shares,
					posts_published = excluded.posts_published
			`, p, today, views, likes, comments, shares, pub)
		}
	}

	if broker != nil {
		broker.Publish(Event{
			Type: "analytics.synced",
			Payload: map[string]int{
				"synced": synced,
				"errors": errCount,
			},
		})
	}

	return synced, errCount
}
