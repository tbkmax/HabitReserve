package database

import (
	"context"
	"errors"
	"fmt"

	"app/internal/user"

	"github.com/jackc/pgx/v5"
)

func (s *UserStore) Ranking(ctx context.Context, id int64) (user.Ranking, error) {
	const query = `SELECT rank, work_seconds-play_seconds, work_seconds, play_seconds FROM (
		SELECT user_id, work_seconds, play_seconds,
			RANK() OVER (ORDER BY work_seconds-play_seconds DESC) AS rank
		FROM leaderboard_stats
	) ranked WHERE user_id=$1`
	var value user.Ranking
	err := s.pool.QueryRow(ctx, query, id).Scan(&value.Rank, &value.ScoreSeconds, &value.WorkSeconds, &value.PlaySeconds)
	if errors.Is(err, pgx.ErrNoRows) {
		return user.Ranking{}, user.ErrNotFound
	}
	if err != nil {
		return user.Ranking{}, fmt.Errorf("query ranking: %w", err)
	}
	return value, nil
}

func (s *UserStore) Leaderboard(ctx context.Context, metric, direction string, page, pageSize int) (user.LeaderboardPage, error) {
	expression := "work_seconds-play_seconds"
	if metric == "work" {
		expression = "work_seconds"
	} else if metric == "play" {
		expression = "play_seconds"
	}
	order := "DESC"
	if direction == "asc" {
		order = "ASC"
	}
	query := `SELECT user_id, display_name, accent_color, profile_visibility, rank,
		work_seconds, play_seconds, work_seconds-play_seconds
		FROM (
			SELECT ranking.user_id, settings.display_name, settings.accent_color, settings.profile_visibility,
				ranking.work_seconds, ranking.play_seconds,
				RANK() OVER (ORDER BY ` + expression + ` DESC) AS rank
			FROM leaderboard_stats ranking
			JOIN user_settings settings ON settings.user_id=ranking.user_id
		) ranked
		ORDER BY ` + expression + ` ` + order + `, user_id ASC LIMIT $1 OFFSET $2`
	result := user.LeaderboardPage{Entries: make([]user.LeaderboardEntry, 0), Page: page, PageSize: pageSize}
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM leaderboard_stats`).Scan(&result.TotalUsers); err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("count leaderboard: %w", err)
	}
	rows, err := s.pool.Query(ctx, query, pageSize, (page-1)*pageSize)
	if err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("query leaderboard: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry user.LeaderboardEntry
		if err := rows.Scan(&entry.UserID, &entry.DisplayName, &entry.AccentColor, &entry.Visibility,
			&entry.Rank, &entry.WorkSeconds, &entry.PlaySeconds, &entry.TotalSeconds); err != nil {
			return user.LeaderboardPage{}, fmt.Errorf("scan leaderboard: %w", err)
		}
		result.Entries = append(result.Entries, entry)
	}
	if err := rows.Err(); err != nil {
		return user.LeaderboardPage{}, fmt.Errorf("read leaderboard: %w", err)
	}
	result.TotalPages = int((result.TotalUsers + int64(pageSize) - 1) / int64(pageSize))
	return result, nil
}
