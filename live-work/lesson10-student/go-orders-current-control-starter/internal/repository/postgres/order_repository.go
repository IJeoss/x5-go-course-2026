package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"example.com/order-service/internal/order"
	"github.com/jmoiron/sqlx"
)

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return order.Order{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	err = tx.GetContext(ctx, &value, `
		INSERT INTO orders (total_price, status, created_at)
		VALUES ($1, $2, $3)
		RETURNING id, created_at
	`, value.TotalPrice, value.Status, value.CreatedAt)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert order: %w", err)
	}

	for position, item := range value.Items {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO order_items (order_id, position, name, quantity, price)
			VALUES ($1, $2, $3, $4, $5)
		`, value.ID, position, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, fmt.Errorf("insert order item: %w", err)
		}
	}

	for _, change := range value.History {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO order_status_history (order_id, status, changed_at)
			VALUES ($1, $2, $3)
		`, value.ID, change.Status, change.ChangedAt)
		if err != nil {
			return order.Order{}, fmt.Errorf("insert status history: %w", err)
		}
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("commit transaction: %w", err)
	}

	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return order.Order{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	value, err := readOrder(ctx, tx, id)
	if err != nil {
		return order.Order{}, err
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("commit transaction: %w", err)
	}

	return value, nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	tx, err := r.db.BeginTxx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	orders := make([]order.Order, 0)
	if err := tx.SelectContext(ctx, &orders, `
		SELECT id, total_price, status, created_at
		FROM orders
		ORDER BY id
	`); err != nil {
		return nil, fmt.Errorf("list orders: %w", err)
	}

	ordersByID := make(map[int64]*order.Order, len(orders))
	for i := range orders {
		ordersByID[orders[i].ID] = &orders[i]
	}

	var items []struct {
		OrderID int64 `db:"order_id"`
		order.Item
	}

	if err := tx.SelectContext(ctx, &items, `
		SELECT order_id, name, quantity, price
		FROM order_items
		ORDER BY order_id, position
	`); err != nil {
		return nil, fmt.Errorf("list order items: %w", err)
	}

	for _, item := range items {
		value := ordersByID[item.OrderID]
		value.Items = append(value.Items, item.Item)
	}

	var history []struct {
		OrderID int64 `db:"order_id"`
		order.StatusChange
	}

	if err := tx.SelectContext(ctx, &history, `
		SELECT order_id, status, changed_at
		FROM order_status_history
		ORDER BY order_id, id
	`); err != nil {
		return nil, fmt.Errorf("list status history: %w", err)
	}

	for _, change := range history {
		value := ordersByID[change.OrderID]
		value.History = append(value.History, change.StatusChange)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit transaction: %w", err)
	}

	return orders, nil
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id int64, expected order.Status, change order.StatusChange) (order.Order, error) {
	ctx, cancel := context.WithTimeout(ctx, operationTimeout)
	defer cancel()

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return order.Order{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE orders
		SET status = $1
		WHERE id = $2 AND status = $3
	`, change.Status, id, expected)
	if err != nil {
		return order.Order{}, fmt.Errorf("update order status: %w", err)
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return order.Order{}, fmt.Errorf("get affected rows: %w", err)
	}

	if affected == 0 {
		var exists bool
		if err := tx.GetContext(ctx, &exists, `
			SELECT EXISTS (SELECT 1 FROM orders WHERE id = $1)
		`, id); err != nil {
			return order.Order{}, fmt.Errorf("check order existence: %w", err)
		}

		if !exists {
			return order.Order{}, order.ErrOrderNotFound
		}

		return order.Order{}, order.ErrStatusConflict
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO order_status_history (order_id, status, changed_at)
		VALUES ($1, $2, $3)
	`, id, change.Status, change.ChangedAt)
	if err != nil {
		return order.Order{}, fmt.Errorf("insert status history: %w", err)
	}

	value, err := readOrder(ctx, tx, id)
	if err != nil {
		return order.Order{}, err
	}

	if err := tx.Commit(); err != nil {
		return order.Order{}, fmt.Errorf("commit transaction: %w", err)
	}

	return value, nil
}

func readOrder(ctx context.Context, tx *sqlx.Tx, id int64) (order.Order, error) {
	var value order.Order

	err := tx.GetContext(ctx, &value, `
		SELECT id, total_price, status, created_at
		FROM orders
		WHERE id = $1
	`, id)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, fmt.Errorf("get order: %w", err)
	}

	if err := tx.SelectContext(ctx, &value.Items, `
		SELECT name, quantity, price
		FROM order_items
		WHERE order_id = $1
		ORDER BY position
	`, id); err != nil {
		return order.Order{}, fmt.Errorf("get order items: %w", err)
	}

	if err := tx.SelectContext(ctx, &value.History, `
		SELECT status, changed_at
		FROM order_status_history
		WHERE order_id = $1
		ORDER BY id
	`, id); err != nil {
		return order.Order{}, fmt.Errorf("get order history: %w", err)
	}

	return value, nil
}
