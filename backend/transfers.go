package main

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	requested = "requested"
	approved  = "approved"
	shipped   = "shipped"
	received  = "received"
	cancelled = "cancelled"
)

type transfer struct {
	ID              int64          `json:"id"`
	Reference       string         `json:"reference"`
	Status          string         `json:"status"`
	SourceID        int64          `json:"source_id"`
	SourceName      string         `json:"source_name"`
	DestinationID   int64          `json:"destination_id"`
	DestinationName string         `json:"destination_name"`
	RequestedBy     int64          `json:"requested_by"`
	RequestedByName string         `json:"requested_by_name"`
	Note            string         `json:"note"`
	CreatedAt       time.Time      `json:"created_at"`
	UpdatedAt       time.Time      `json:"updated_at"`
	Items           []transferItem `json:"items"`
}

type transferItem struct {
	ProductID   int64  `json:"product_id"`
	SKU         string `json:"sku"`
	ProductName string `json:"product_name"`
	Unit        string `json:"unit"`
	Quantity    int64  `json:"quantity"`
}

type statusEvent struct {
	Status    string    `json:"status"`
	UserID    int64     `json:"user_id"`
	UserName  string    `json:"user_name"`
	CreatedAt time.Time `json:"created_at"`
}

type stockMutation struct {
	ID                int64     `json:"id"`
	TransferID        int64     `json:"transfer_id"`
	TransferReference string    `json:"transfer_reference"`
	Kind              string    `json:"kind"`
	LocationID        int64     `json:"location_id"`
	LocationName      string    `json:"location_name"`
	ProductID         int64     `json:"product_id"`
	SKU               string    `json:"sku"`
	ProductName       string    `json:"product_name"`
	Quantity          int64     `json:"quantity"`
	PhysicalDelta     int64     `json:"physical_delta"`
	ReservedDelta     int64     `json:"reserved_delta"`
	UserID            int64     `json:"user_id"`
	UserName          string    `json:"user_name"`
	CreatedAt         time.Time `json:"created_at"`
}

type transferDetails struct {
	Transfer  transfer        `json:"transfer"`
	History   []statusEvent   `json:"history"`
	Mutations []stockMutation `json:"mutations"`
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readTransfers(ctx context.Context, db queryer, actor user, transferID int64) ([]transfer, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.id, t.reference, t.status, t.source_id, src.name,
		       t.destination_id, dst.name, t.requested_by, u.name, t.note, t.created_at, t.updated_at,
		       i.product_id, p.sku, p.name, p.unit, i.quantity
		FROM transfers t
		JOIN locations src ON src.id = t.source_id
		JOIN locations dst ON dst.id = t.destination_id
		JOIN users u ON u.id = t.requested_by
		JOIN transfer_items i ON i.transfer_id = t.id
		JOIN products p ON p.id = i.product_id
		WHERE ($1 OR t.destination_id = $2) AND ($3::bigint = 0 OR t.id = $3)
		ORDER BY t.id DESC, i.product_id`, actor.Role == warehouseAdmin, actor.LocationID, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []transfer{}
	for rows.Next() {
		var entry transfer
		var item transferItem
		if err := rows.Scan(&entry.ID, &entry.Reference, &entry.Status, &entry.SourceID, &entry.SourceName,
			&entry.DestinationID, &entry.DestinationName, &entry.RequestedBy, &entry.RequestedByName,
			&entry.Note, &entry.CreatedAt, &entry.UpdatedAt, &item.ProductID, &item.SKU, &item.ProductName, &item.Unit, &item.Quantity); err != nil {
			return nil, err
		}
		if len(result) == 0 || result[len(result)-1].ID != entry.ID {
			result = append(result, entry)
		}
		last := &result[len(result)-1]
		last.Items = append(last.Items, item)
	}
	return result, rows.Err()
}

func readTransferDetails(ctx context.Context, tx *sql.Tx, actor user, transferID int64) (transferDetails, error) {
	entries, err := readTransfers(ctx, tx, actor, transferID)
	if err != nil {
		return transferDetails{}, err
	}
	if len(entries) == 0 {
		return transferDetails{}, sql.ErrNoRows
	}
	details := transferDetails{Transfer: entries[0]}
	details.History, err = readStatusEvents(ctx, tx, transferID)
	if err != nil {
		return transferDetails{}, err
	}
	details.Mutations, err = readMutations(ctx, tx, transferID)
	return details, err
}

func readStatusEvents(ctx context.Context, tx *sql.Tx, transferID int64) ([]statusEvent, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT h.status, h.user_id, u.name, h.created_at
		FROM transfer_history h JOIN users u ON u.id = h.user_id
		WHERE h.transfer_id = $1 ORDER BY h.id`, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	history := []statusEvent{}
	for rows.Next() {
		var event statusEvent
		if err := rows.Scan(&event.Status, &event.UserID, &event.UserName, &event.CreatedAt); err != nil {
			return nil, err
		}
		history = append(history, event)
	}
	return history, rows.Err()
}

func readMutations(ctx context.Context, tx *sql.Tx, transferID int64) ([]stockMutation, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT m.id, m.transfer_id, t.reference, m.kind, m.location_id, l.name, m.product_id, p.sku, p.name,
		       m.quantity, m.physical_delta, m.reserved_delta, m.user_id, u.name, m.created_at
		FROM stock_mutations m
		JOIN transfers t ON t.id = m.transfer_id
		JOIN locations l ON l.id = m.location_id
		JOIN products p ON p.id = m.product_id
		JOIN users u ON u.id = m.user_id
		WHERE m.transfer_id = $1 ORDER BY m.id`, transferID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	mutations := []stockMutation{}
	for rows.Next() {
		var m stockMutation
		if err := rows.Scan(&m.ID, &m.TransferID, &m.TransferReference, &m.Kind, &m.LocationID, &m.LocationName,
			&m.ProductID, &m.SKU, &m.ProductName, &m.Quantity, &m.PhysicalDelta, &m.ReservedDelta,
			&m.UserID, &m.UserName, &m.CreatedAt); err != nil {
			return nil, err
		}
		mutations = append(mutations, m)
	}
	return mutations, rows.Err()
}

func (s *server) transfers(w http.ResponseWriter, r *http.Request, actor user) {
	result, err := readTransfers(r.Context(), s.db, actor, 0)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Transfers []transfer `json:"transfers"`
	}{Transfers: result})
}

func parseTransferID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		notFound(w)
		return 0, false
	}
	return id, true
}

func (s *server) transfer(w http.ResponseWriter, r *http.Request, actor user) {
	id, valid := parseTransferID(w, r)
	if !valid {
		return
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	details, err := readTransferDetails(ctx, tx, actor, id)
	if errors.Is(err, sql.ErrNoRows) {
		notFound(w)
		return
	}
	if err != nil {
		internalError(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, details)
}

func (s *server) createTransfer(w http.ResponseWriter, r *http.Request, actor user) {
	if actor.Role != branchStaff {
		forbidden(w)
		return
	}
	var input struct {
		Note  string `json:"note"`
		Items []struct {
			ProductID int64 `json:"product_id"`
			Quantity  int64 `json:"quantity"`
		} `json:"items"`
	}
	if !decodeJSON(w, r, &input) {
		return
	}
	input.Note = strings.TrimSpace(input.Note)
	if utf8.RuneCountInString(input.Note) > 500 || strings.ContainsRune(input.Note, 0) {
		writeError(w, http.StatusBadRequest, "invalid_note", "Catatan harus berisi maksimal 500 karakter yang valid.")
		return
	}
	if len(input.Items) == 0 || len(input.Items) > 100 {
		writeError(w, http.StatusBadRequest, "invalid_items", "Pilih 1 hingga 100 produk untuk transfer.")
		return
	}
	sort.Slice(input.Items, func(i, j int) bool { return input.Items[i].ProductID < input.Items[j].ProductID })
	for index, item := range input.Items {
		if item.ProductID <= 0 || item.ProductID > 1<<31-1 || item.Quantity <= 0 || item.Quantity > 1_000_000 {
			writeError(w, http.StatusBadRequest, "invalid_items", "Pilih produk yang valid dengan jumlah 1 hingga 1.000.000 per produk.")
			return
		}
		if index > 0 && input.Items[index-1].ProductID == item.ProductID {
			writeError(w, http.StatusBadRequest, "invalid_items", "Setiap produk hanya boleh muncul satu kali.")
			return
		}
	}
	ctx := r.Context()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		internalError(w, err)
		return
	}
	defer tx.Rollback()
	var id int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO transfers (status, source_id, destination_id, requested_by, note)
		SELECT 'requested', id, $1, $2, $3 FROM locations WHERE kind = 'warehouse'
		RETURNING id`, actor.LocationID, actor.ID, input.Note).Scan(&id)
	if err != nil {
		internalError(w, err)
		return
	}
	for _, item := range input.Items {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO transfer_items (transfer_id, product_id, quantity)
			SELECT $1, id, $3 FROM products WHERE id = $2`, id, item.ProductID, item.Quantity)
		if err != nil {
			internalError(w, err)
			return
		}
		count, err := result.RowsAffected()
		if err != nil {
			internalError(w, err)
			return
		}
		if count == 0 {
			writeError(w, http.StatusBadRequest, "invalid_items", "Salah satu produk tidak ditemukan.")
			return
		}
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO transfer_history (transfer_id, status, user_id) VALUES ($1, 'requested', $2)`, id, actor.ID); err != nil {
		internalError(w, err)
		return
	}
	result, err := readTransfers(ctx, tx, actor, id)
	if err != nil {
		internalError(w, err)
		return
	}
	if len(result) == 0 {
		internalError(w, errors.New("created transfer is missing"))
		return
	}
	if err := tx.Commit(); err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Transfer transfer `json:"transfer"`
	}{Transfer: result[0]})
}
