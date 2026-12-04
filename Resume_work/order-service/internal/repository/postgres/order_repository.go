package postgres

import (
	"context"
	"errors"
	"time"

	"example.com/order-service/internal/order"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool    *pgxpool.Pool
	timeout time.Duration
}

func New(pool *pgxpool.Pool, timeout time.Duration) *Repository {
	return &Repository{pool: pool, timeout: timeout}
}

func (r *Repository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, "INSERT INTO orders(total_price,status,created_at) VALUES($1,$2,$3) RETURNING id", value.TotalPrice, value.Status, value.CreatedAt).Scan(&value.ID)
	if err != nil {
		return order.Order{}, err
	}
	for i, item := range value.Items {
		if _, err = tx.Exec(ctx, "INSERT INTO order_items(order_id,position,name,quantity,price) VALUES($1,$2,$3,$4,$5)", value.ID, i, item.Name, item.Quantity, item.Price); err != nil {
			return order.Order{}, err
		}
	}
	h := value.History[0]
	if _, err = tx.Exec(ctx, "INSERT INTO order_status_history(order_id,status,changed_at) VALUES($1,$2,$3)", value.ID, h.Status, h.ChangedAt); err != nil {
		return order.Order{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func readOrder(ctx context.Context, tx pgx.Tx, id int64) (order.Order, error) {
	value := order.Order{Items: []order.Item{}, History: []order.StatusChange{}}
	err := tx.QueryRow(ctx, "SELECT id,total_price,status,created_at FROM orders WHERE id=$1", id).Scan(&value.ID, &value.TotalPrice, &value.Status, &value.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	rows, err := tx.Query(ctx, "SELECT name,quantity,price FROM order_items WHERE order_id=$1 ORDER BY position", id)
	if err != nil {
		return order.Order{}, err
	}
	for rows.Next() {
		var item order.Item
		if err = rows.Scan(&item.Name, &item.Quantity, &item.Price); err != nil {
			rows.Close()
			return order.Order{}, err
		}
		value.Items = append(value.Items, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return order.Order{}, err
	}
	rows, err = tx.Query(ctx, "SELECT status,changed_at FROM order_status_history WHERE order_id=$1 ORDER BY id", id)
	if err != nil {
		return order.Order{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var h order.StatusChange
		if err = rows.Scan(&h.Status, &h.ChangedAt); err != nil {
			return order.Order{}, err
		}
		value.History = append(value.History, h)
	}
	return value, rows.Err()
}

func (r *Repository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback(ctx)
	value, err := readOrder(ctx, tx, id)
	if err != nil {
		return order.Order{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *Repository) List(ctx context.Context) ([]order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, "SELECT id FROM orders ORDER BY id")
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	values := make([]order.Order, 0, len(ids))
	for _, id := range ids {
		value, err := readOrder(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return values, nil
}

func (r *Repository) Update(ctx context.Context, value order.Order) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback(ctx)
	var current order.Status
	err = tx.QueryRow(ctx, "SELECT status FROM orders WHERE id=$1 FOR UPDATE", value.ID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	// The service supplies the previous status in the penultimate history entry.
	// Checking it under the row lock also protects multiple API instances.
	if len(value.History) < 2 || current != value.History[len(value.History)-2].Status {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	if _, err = tx.Exec(ctx, "UPDATE orders SET status=$2 WHERE id=$1", value.ID, value.Status); err != nil {
		return order.Order{}, err
	}
	h := value.History[len(value.History)-1]
	if _, err = tx.Exec(ctx, "INSERT INTO order_status_history(order_id,status,changed_at) VALUES($1,$2,$3)", value.ID, h.Status, h.ChangedAt); err != nil {
		return order.Order{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return order.Order{}, err
	}
	return value, nil
}
