package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/abdurore/web_application_firewall/gateway/internal/events"
)

// Postgres is the real Store. A pgxpool.Pool is a set of reusable connections that
// is safe to share between goroutines.
type Postgres struct {
	pool *pgxpool.Pool
}

// NewPostgres prepares a connection pool. It does NOT require the database to be up:
// connections are opened lazily, so the gateway can start and protect traffic even
// while Postgres is down.
func NewPostgres(ctx context.Context, url string) (*Postgres, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("invalid DATABASE_URL: %w", err)
	}
	cfg.MaxConns = 10
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &Postgres{pool: pool}, nil
}

// Close releases all connections.
func (p *Postgres) Close() { p.pool.Close() }

// Ping checks the database is reachable.
func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

const insertSQL = `INSERT INTO events
	(ts, request_id, method, path, client_ip, score, matched_rule_ids, categories,
	 action, mode, upstream_status, duration_ms, excerpt)
	VALUES ($1, $2, $3, $4, NULLIF($5, '')::inet, $6, $7, $8, $9, $10, $11, $12, $13)`

// Insert writes a batch of events in one network round trip (pgx.Batch).
// Every value is a $n parameter, never pasted into the SQL text.
func (p *Postgres) Insert(ctx context.Context, evs []events.Event) error {
	b := &pgx.Batch{}
	for _, e := range evs {
		b.Queue(insertSQL, e.Time, e.RequestID, e.Method, e.Path, e.ClientIP, e.Score,
			e.MatchedRuleIDs, e.Categories, e.Action, e.Mode, e.UpstreamStatus, e.DurationMS, e.Excerpt)
	}
	return p.pool.SendBatch(ctx, b).Close() // Close returns the first error, if any
}

const selectCols = `id, ts, request_id, method, path, COALESCE(host(client_ip), ''), score,
	matched_rule_ids, categories, action, mode, upstream_status, duration_ms, excerpt`

// escapeLike makes user text safe inside LIKE: % and _ are wildcards, \ is the escape.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Query builds the WHERE clause from the filter. Only the SQL *shape* is assembled here;
// every user-supplied value goes in args and is sent separately as a parameter.
func (p *Postgres) Query(ctx context.Context, f Filter) ([]events.Event, int64, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Action != "" {
		add("action = $%d", f.Action)
	}
	if f.Category != "" {
		add("categories @> ARRAY[$%d::text]", f.Category)
	}
	if f.IP != "" {
		add("client_ip = $%d::inet", f.IP)
	}
	if !f.Since.IsZero() {
		add("ts >= $%d", f.Since)
	}
	if !f.Until.IsZero() {
		add("ts < $%d", f.Until)
	}
	if f.Q != "" {
		add(`(path ILIKE $%[1]d OR excerpt ILIKE $%[1]d OR request_id ILIKE $%[1]d)`, "%"+escapeLike(f.Q)+"%")
	}
	if f.Cursor > 0 {
		add("id < $%d", f.Cursor)
	}
	limit := f.Limit
	if limit <= 0 {
		limit = 50
	}
	sql := "SELECT " + selectCols + " FROM events"
	if len(where) > 0 {
		sql += " WHERE " + strings.Join(where, " AND ")
	}
	args = append(args, limit+1) // fetch one extra row to know whether another page exists
	sql += fmt.Sprintf(" ORDER BY id DESC LIMIT $%d", len(args))

	rows, err := p.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []events.Event{}
	for rows.Next() {
		var e events.Event
		if err := rows.Scan(&e.ID, &e.Time, &e.RequestID, &e.Method, &e.Path, &e.ClientIP, &e.Score,
			&e.MatchedRuleIDs, &e.Categories, &e.Action, &e.Mode, &e.UpstreamStatus, &e.DurationMS, &e.Excerpt); err != nil {
			return nil, 0, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var next int64
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	return out, next, nil
}

// Stats runs four small aggregate queries over the window.
func (p *Postgres) Stats(ctx context.Context, w Window, now time.Time) (Stats, error) {
	since := now.Add(-w.Span)
	s := Stats{
		Window: w.Name, Since: since, BucketSeconds: int(w.Bucket.Seconds()),
		TotalsByAction: map[string]int64{}, ByCategory: map[string]int64{}, TopIPs: []IPCount{},
	}

	// 1. totals per action
	rows, err := p.pool.Query(ctx, `SELECT action, count(*) FROM events WHERE ts >= $1 GROUP BY action`, since)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var a string
		var n int64
		if err := rows.Scan(&a, &n); err != nil {
			rows.Close()
			return s, err
		}
		s.TotalsByAction[a] = n
	}
	rows.Close()

	// 2. totals per category (unnest turns each array element into its own row)
	rows, err = p.pool.Query(ctx, `SELECT c, count(*) FROM events, unnest(categories) AS c
		WHERE ts >= $1 GROUP BY c`, since)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var c string
		var n int64
		if err := rows.Scan(&c, &n); err != nil {
			rows.Close()
			return s, err
		}
		s.ByCategory[c] = n
	}
	rows.Close()

	// 3. top 10 client IPs
	rows, err = p.pool.Query(ctx, `SELECT host(client_ip), count(*),
		count(*) FILTER (WHERE action IN ('blocked', 'blocked_oversize'))
		FROM events WHERE ts >= $1 AND client_ip IS NOT NULL
		GROUP BY client_ip ORDER BY count(*) DESC, client_ip LIMIT 10`, since)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var ic IPCount
		if err := rows.Scan(&ic.IP, &ic.Total, &ic.Blocked); err != nil {
			rows.Close()
			return s, err
		}
		s.TopIPs = append(s.TopIPs, ic)
	}
	rows.Close()

	// 4. time series: date_bin rounds each timestamp down to its bucket.
	s.Series = emptySeries(since, now, w.Bucket)
	index := map[int64]int{}
	for i, b := range s.Series {
		index[b.Start.Unix()] = i
	}
	rows, err = p.pool.Query(ctx, `SELECT date_bin($2::interval, ts, $3::timestamptz) AS b,
		count(*) FILTER (WHERE action = 'allowed'),
		count(*) FILTER (WHERE action IN ('blocked', 'blocked_oversize')),
		count(*) FILTER (WHERE action = 'would_block')
		FROM events WHERE ts >= $1 GROUP BY b`, since, w.Bucket, bucketOrigin)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.Start, &b.Allowed, &b.Blocked, &b.WouldBlock); err != nil {
			return s, err
		}
		if i, ok := index[b.Start.Unix()]; ok {
			s.Series[i].Allowed, s.Series[i].Blocked, s.Series[i].WouldBlock = b.Allowed, b.Blocked, b.WouldBlock
		}
	}
	return s, rows.Err()
}

// DeleteOlderThan removes events before t and reports how many were deleted.
func (p *Postgres) DeleteOlderThan(ctx context.Context, t time.Time) (int64, error) {
	tag, err := p.pool.Exec(ctx, "DELETE FROM events WHERE ts < $1", t)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
