package db

import (
	"context"
	"time"
)

// DBLog is one persisted backend log row from the server_logs table.
type DBLog struct {
	ID        int64
	CreatedAt time.Time
	Level     string
	Tag       string
	Text      string
}

// InsertLog appends one log line and returns its auto-assigned id.
func (d *DB) InsertLog(level, tag, text string) (int64, error) {
	var id int64
	err := d.QueryRowContext(context.Background(),
		"INSERT INTO server_logs(level,tag,text) VALUES($1,$2,$3) RETURNING id",
		level, tag, text,
	).Scan(&id)
	return id, err
}

// RecentLogs returns the most recent limit rows, oldest-first.
func (d *DB) RecentLogs(limit int) ([]*DBLog, error) {
	return d.RecentLogsTagged("", limit)
}

// RecentLogsTagged is RecentLogs with an optional tag filter. An empty tag
// returns every tag.
func (d *DB) RecentLogsTagged(tag string, limit int) ([]*DBLog, error) {
	rows, err := d.QueryContext(context.Background(),
		`SELECT id, created_at, level, tag, text
		   FROM server_logs
		  WHERE ($1 = '' OR tag = $1)
		  ORDER BY id DESC
		  LIMIT $2`, tag, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*DBLog
	for rows.Next() {
		l := &DBLog{}
		if err := rows.Scan(&l.ID, &l.CreatedAt, &l.Level, &l.Tag, &l.Text); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	// Reverse to oldest-first
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// ListLogsBefore returns up to limit rows with id < beforeID, oldest-first.
func (d *DB) ListLogsBefore(beforeID int64, limit int) ([]*DBLog, error) {
	return d.ListLogsBeforeTagged(beforeID, "", limit)
}

// ListLogsBeforeTagged is ListLogsBefore with an optional tag filter.
func (d *DB) ListLogsBeforeTagged(beforeID int64, tag string, limit int) ([]*DBLog, error) {
	rows, err := d.QueryContext(context.Background(),
		`SELECT id, created_at, level, tag, text
		   FROM server_logs
		  WHERE id < $1 AND ($2 = '' OR tag = $2)
		  ORDER BY id DESC
		  LIMIT $3`, beforeID, tag, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*DBLog
	for rows.Next() {
		l := &DBLog{}
		if err := rows.Scan(&l.ID, &l.CreatedAt, &l.Level, &l.Tag, &l.Text); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	// Reverse to oldest-first
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// PruneLogs deletes rows older than before and then trims the table to the
// newest maxRows rows. Either limit can be disabled by passing a zero value.
func (d *DB) PruneLogs(before time.Time, maxRows int64) (int64, error) {
	var total int64
	if !before.IsZero() {
		res, err := d.ExecContext(context.Background(),
			`DELETE FROM server_logs WHERE created_at < $1`, before)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	if maxRows > 0 {
		// The subquery resolves the cutoff id and yields NULL when the table is
		// already under the cap, so nothing is deleted in that case.
		res, err := d.ExecContext(context.Background(),
			`DELETE FROM server_logs
			  WHERE id <= (SELECT id FROM server_logs ORDER BY id DESC OFFSET $1 LIMIT 1)`,
			maxRows)
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}
