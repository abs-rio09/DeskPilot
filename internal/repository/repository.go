// Package repository owns the durable work queue and order reservations.
package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/abs-rio09/DeskPilot/internal/model"
	"github.com/abs-rio09/DeskPilot/migrations"
	_ "github.com/lib/pq"
)

type Store struct {
	db    *sql.DB
	owner *sql.Conn
}

func Open(ctx context.Context, url string, orders []model.Order) (*Store, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(20)
	// Hold a dedicated session for the lifetime of this queue. A second API
	// must not reset live processing claims or double the model concurrency.
	conn, err := db.Conn(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	s := &Store{db: db, owner: conn}
	var acquired bool
	err = conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(hashtext(current_schema()),hashtext('deskpilot'))").Scan(&acquired)
	if err != nil || !acquired {
		s.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("another API owns this queue")
	}
	if err := s.init(ctx, orders); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() {
	s.owner.Close()
	s.db.Close()
}

func (s *Store) init(ctx context.Context, orders []model.Order) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, migrations.Initial); err != nil {
		return err
	}
	for _, o := range orders {
		_, err = tx.ExecContext(ctx, `INSERT INTO orders(id, customer_id, paid, refunded, status, delivered_at)
		  VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT (id) DO NOTHING`, o.ID, o.Customer, o.Paid, o.Refunded, o.Status, o.Delivered)
		if err != nil {
			return err
		}
	}
	// A single API instance owns the queue. No shop request has started in processing.
	if _, err = tx.ExecContext(ctx, "UPDATE messages SET status='queued' WHERE status='processing'"); err != nil {
		return err
	}
	return tx.Commit()
}

const fields = "id, customer_id, received_at, body, status, assessment"

func scan(row interface{ Scan(...any) error }) (model.Ticket, error) {
	var t model.Ticket
	var raw []byte
	err := row.Scan(&t.ID, &t.Customer, &t.Received, &t.Text, &t.Status, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return t, model.ErrNotFound
	}
	if err != nil {
		return t, err
	}
	return t, json.Unmarshal(raw, &t.Assessment)
}

func (s *Store) Get(ctx context.Context, id string) (model.Ticket, error) {
	return scan(s.db.QueryRowContext(ctx, "SELECT "+fields+" FROM messages WHERE id=$1", id))
}

func (s *Store) Insert(ctx context.Context, m model.Message) (model.Ticket, bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO messages(id,customer_id,received_at,body)
	 VALUES ($1,$2,$3,$4) ON CONFLICT (id) DO NOTHING`, m.ID, m.Customer, m.Received, m.Text)
	if err != nil {
		return model.Ticket{}, false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return model.Ticket{}, false, err
	}
	t, err := s.Get(ctx, m.ID)
	if err == nil && t.Message != m {
		err = model.ErrConflict
	}
	return t, n == 1, err
}

func (s *Store) List(ctx context.Context, status string, limit, offset int) ([]model.Ticket, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+fields+` FROM messages
	  WHERE $1='' OR status=$1 ORDER BY seq LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.Ticket{}
	for rows.Next() {
		t, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Claim in delivery order per sender. A short grace interval lets corrections arrive.
func (s *Store) Claim(ctx context.Context) (model.Ticket, error) {
	return scan(s.db.QueryRowContext(ctx, `UPDATE messages SET status='processing'
	 WHERE id=(SELECT m.id FROM messages m
	   WHERE m.status='queued' AND m.created_at <= now()-interval '1 second'
	     AND NOT EXISTS (SELECT 1 FROM messages p WHERE p.customer_id=m.customer_id
	       AND p.seq<m.seq AND p.status IN ('queued','processing','executing'))
	   ORDER BY m.seq LIMIT 1 FOR UPDATE SKIP LOCKED)
	 RETURNING `+fields))
}

// Requeue is safe only before a shop reservation was committed.
func (s *Store) Requeue(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE messages SET status='queued' WHERE id=$1 AND status='processing'", id)
	return err
}

func (s *Store) Record(ctx context.Context, id string, c model.Call) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO ai_calls(message_id,elapsed_ms,tokens,failed,disagreed)
	  VALUES ($1,$2,$3,$4,$5)`, id, c.MS, c.Tokens, c.Failed, c.Disagreed)
	return err
}

func (s *Store) Stats(ctx context.Context) (model.Stats, error) {
	var v model.Stats
	err := s.db.QueryRowContext(ctx, `SELECT
	  count(*) FILTER (WHERE assessment->>'ai_verdict'='accepted'),
	  count(*) FILTER (WHERE assessment->>'ai_verdict'='blocked'),
	  count(*) FILTER (WHERE assessment->>'ai_verdict'='review')
	  FROM messages`).Scan(&v.Accepted, &v.Blocked, &v.Review)
	if err != nil {
		return v, err
	}
	err = s.db.QueryRowContext(ctx, `SELECT count(*),coalesce(avg(failed::int),0),
	  coalesce(avg(elapsed_ms),0),coalesce(sum(tokens),0),
	  coalesce(avg(disagreed::int) FILTER (WHERE NOT failed),0) FROM ai_calls`).
		Scan(&v.Calls, &v.FailureRate, &v.AverageMS, &v.Tokens, &v.DisagreementRate)
	return v, err
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func orders(ctx context.Context, q queryer, customer string, lock bool) ([]model.Order, error) {
	query := "SELECT id,customer_id,paid,refunded,status,delivered_at,pending FROM orders WHERE customer_id=$1 ORDER BY id"
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := q.QueryContext(ctx, query, customer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Order
	for rows.Next() {
		var o model.Order
		if err := rows.Scan(&o.ID, &o.Customer, &o.Paid, &o.Refunded, &o.Status, &o.Delivered, &o.Pending); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Store) Orders(ctx context.Context, customer string) ([]model.Order, error) {
	return orders(ctx, s.db, customer, false)
}

func save(ctx context.Context, tx *sql.Tx, t model.Ticket) error {
	raw, err := json.Marshal(t.Assessment)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "UPDATE messages SET status=$1,assessment=$2 WHERE id=$3", t.Status, string(raw), t.ID)
	return err
}

// Decide locks the ticket and its customer's orders while policy runs, never
// across a network call. The reservation commits BEFORE any irreversible POST.
func (s *Store) Decide(ctx context.Context, id, expected string, decide func(*model.Ticket, []model.Order, []model.Ticket) error) (model.Ticket, error) {
	var t model.Ticket
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return t, err
	}
	defer tx.Rollback()
	t, err = scan(tx.QueryRowContext(ctx, "SELECT "+fields+" FROM messages WHERE id=$1 FOR UPDATE", id))
	if err != nil {
		return t, err
	}
	if t.Status != expected {
		return t, model.ErrNotReview
	}
	owned, err := orders(ctx, tx, t.Customer, true)
	if err != nil {
		return t, err
	}
	// Include completed actions (for duplicates) and the immediate follow-up.
	rows, err := tx.QueryContext(ctx, "SELECT "+fields+` FROM messages
	  WHERE customer_id=$1 AND (status='completed' OR seq=(
	    SELECT min(seq) FROM messages WHERE customer_id=$1 AND seq>(SELECT seq FROM messages WHERE id=$2)))
	  ORDER BY seq`, t.Customer, id)
	if err != nil {
		return t, err
	}
	defer rows.Close()
	var history []model.Ticket
	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			return t, err
		}
		history = append(history, h)
	}
	if err = rows.Err(); err != nil {
		return t, err
	}
	if err = decide(&t, owned, history); err != nil {
		return t, err
	}
	if t.Status == model.Executing {
		res, err := tx.ExecContext(ctx, "UPDATE orders SET pending=$1 WHERE id=$2 AND customer_id=$3 AND pending=''", id, t.Proposed.OrderID, t.Customer)
		if err != nil {
			return t, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return t, errors.New("order reservation failed")
		}
	}
	if err = save(ctx, tx, t); err != nil {
		return t, err
	}
	return t, tx.Commit()
}

// Finish keeps the reservation on an uncertain result. A missing receipt after
// a transport error is not evidence that it is safe to spend the balance again.
func (s *Store) Finish(ctx context.Context, t model.Ticket) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if t.Status == model.Completed {
		a := t.Proposed
		res, err := tx.ExecContext(ctx, `UPDATE orders SET pending='', refunded=refunded+$1,
		  status=CASE WHEN $2='cancel_order' THEN 'cancelled' ELSE status END
		  WHERE id=$3 AND pending=$4`, a.Amount, a.Kind, a.OrderID, t.ID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return fmt.Errorf("missing reservation for %s", t.ID)
		}
	}
	if err = save(ctx, tx, t); err != nil {
		return err
	}
	return tx.Commit()
}
