package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"time"
)

var (
	errForbiddenAction   = errors.New("forbidden action")
	errUnknownAction     = errors.New("unknown action")
	errInvalidTransition = errors.New("invalid transition")
)

type insufficientStock struct {
	item transferItem
}

func (err insufficientStock) Error() string {
	return fmt.Sprintf("Stok tidak cukup untuk %s (%s).", err.item.ProductName, err.item.SKU)
}

func (s *server) actOnTransfer(w http.ResponseWriter, r *http.Request, actor user) {
	id, valid := parseTransferID(w, r)
	if !valid {
		return
	}
	details, err := s.applyAction(r.Context(), actor, id, r.PathValue("action"))
	var shortage insufficientStock
	switch {
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, errUnknownAction):
		notFound(w)
	case errors.Is(err, errForbiddenAction):
		forbidden(w)
	case errors.Is(err, errInvalidTransition):
		writeError(w, http.StatusConflict, "invalid_status", "Status transfer saat ini tidak mengizinkan tindakan ini.")
	case errors.As(err, &shortage):
		writeError(w, http.StatusConflict, "insufficient_stock", shortage.Error())
	case err != nil:
		internalError(w, err)
	default:
		writeJSON(w, http.StatusOK, details)
	}
}

func (s *server) applyAction(ctx context.Context, actor user, id int64, action string) (transferDetails, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return transferDetails{}, err
	}
	defer tx.Rollback()
	// Serializing on the transfer row makes each retry see the committed status.
	var current string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM transfers
		WHERE id = $1 AND ($2 OR destination_id = $3)
		FOR UPDATE`, id, actor.Role == warehouseAdmin, actor.LocationID).Scan(&current)
	if err != nil {
		return transferDetails{}, err
	}
	next, err := nextStatus(actor.Role, action, current)
	if err != nil {
		return transferDetails{}, err
	}
	if next != current {
		if err := recordTransition(ctx, tx, actor, id, current, next); err != nil {
			return transferDetails{}, err
		}
	}
	details, err := readTransferDetails(ctx, tx, actor, id)
	if err != nil {
		return transferDetails{}, err
	}
	return details, tx.Commit()
}

func nextStatus(role string, action string, current string) (string, error) {
	switch action {
	case "approve":
		if role != warehouseAdmin {
			return "", errForbiddenAction
		}
		if current == requested {
			return approved, nil
		}
	case "ship":
		if role != warehouseAdmin {
			return "", errForbiddenAction
		}
		if current == approved {
			return shipped, nil
		}
		if current == shipped || current == received {
			return current, nil
		}
	case "receive":
		if role != branchStaff {
			return "", errForbiddenAction
		}
		if current == shipped {
			return received, nil
		}
		if current == received {
			return current, nil
		}
	case "cancel":
		if current == requested || (current == approved && role == warehouseAdmin) {
			return cancelled, nil
		}
		if current == approved {
			return "", errForbiddenAction
		}
	default:
		return "", errUnknownAction
	}
	return "", errInvalidTransition
}

func recordTransition(ctx context.Context, tx *sql.Tx, actor user, id int64, current string, next string) error {
	var eventTime time.Time
	err := tx.QueryRowContext(ctx, `
		UPDATE transfers SET status = $1, updated_at = clock_timestamp()
		WHERE id = $2 RETURNING updated_at`, next, id).Scan(&eventTime)
	if err != nil {
		return err
	}
	if next != cancelled || current == approved {
		entries, err := readTransfers(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return errors.New("transfer is missing items")
		}
		entry := entries[0]
		// readTransfers orders product IDs consistently across transfers to avoid lock-order cycles.
		for _, item := range entry.Items {
			if err := recordStockChange(ctx, tx, actor.ID, entry, item, eventTime); err != nil {
				return err
			}
		}
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO transfer_history (transfer_id, status, user_id, created_at)
		VALUES ($1, $2, $3, $4)`, id, next, actor.ID, eventTime)
	return err
}

func recordStockChange(ctx context.Context, tx *sql.Tx, userID int64, entry transfer, item transferItem, eventTime time.Time) error {
	var kind, query string
	locationID := entry.SourceID
	var physicalDelta, reservedDelta int64
	switch entry.Status {
	case approved:
		kind = "reserve"
		reservedDelta = item.Quantity
		// PostgreSQL reevaluates the available-stock predicate after a concurrent row update.
		query = `UPDATE stock SET reserved = reserved + $3
		         WHERE location_id = $1 AND product_id = $2 AND physical - reserved >= $3`
	case shipped:
		kind = "ship"
		physicalDelta = -item.Quantity
		reservedDelta = -item.Quantity
		query = `UPDATE stock SET physical = physical - $3, reserved = reserved - $3
		         WHERE location_id = $1 AND product_id = $2 AND reserved >= $3`
	case received:
		kind = "receive"
		locationID = entry.DestinationID
		physicalDelta = item.Quantity
		query = `INSERT INTO stock (location_id, product_id, physical) VALUES ($1, $2, $3)
		         ON CONFLICT (location_id, product_id) DO UPDATE SET physical = stock.physical + excluded.physical`
	case cancelled:
		kind = "release"
		reservedDelta = -item.Quantity
		query = `UPDATE stock SET reserved = reserved - $3
		         WHERE location_id = $1 AND product_id = $2 AND reserved >= $3`
	default:
		return fmt.Errorf("unexpected stock-changing status: %s", entry.Status)
	}
	result, err := tx.ExecContext(ctx, query, locationID, item.ProductID, item.Quantity)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		if kind == "reserve" {
			return insufficientStock{item: item}
		}
		return fmt.Errorf("stock missing for transfer %d and product %d", entry.ID, item.ProductID)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO stock_mutations
			(transfer_id, kind, location_id, product_id, quantity, physical_delta, reserved_delta, user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		entry.ID, kind, locationID, item.ProductID, item.Quantity, physicalDelta, reservedDelta, userID, eventTime)
	return err
}
