package main

import (
	"context"
	"database/sql"
	"net/http"
)

type location struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type stockRow struct {
	LocationID  int64  `json:"location_id"`
	ProductID   int64  `json:"product_id"`
	SKU         string `json:"sku"`
	ProductName string `json:"product_name"`
	Unit        string `json:"unit"`
	Physical    int64  `json:"physical"`
	Reserved    int64  `json:"reserved"`
	Available   int64  `json:"available"`
}

type stockResult struct {
	Locations []location `json:"locations"`
	Stock     []stockRow `json:"stock"`
}

func (s *server) stock(w http.ResponseWriter, r *http.Request, actor user) {
	result, err := readStock(r.Context(), s.db, actor)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func readStock(ctx context.Context, db *sql.DB, actor user) (stockResult, error) {
	result := stockResult{Locations: []location{}, Stock: []stockRow{}}
	rows, err := db.QueryContext(ctx, `
		SELECT l.id, l.code, l.name, l.kind, p.id, p.sku, p.name, p.unit,
		       coalesce(s.physical, 0), coalesce(s.reserved, 0)
		FROM locations l
		LEFT JOIN products p ON true
		LEFT JOIN stock s ON s.location_id = l.id AND s.product_id = p.id
		WHERE $1 OR l.id = $2
		ORDER BY l.id, p.sku`, actor.Role == warehouseAdmin, actor.LocationID)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var loc location
		var item stockRow
		var productID sql.NullInt64
		var sku, name, unit sql.NullString
		if err := rows.Scan(&loc.ID, &loc.Code, &loc.Name, &loc.Kind, &productID, &sku, &name, &unit, &item.Physical, &item.Reserved); err != nil {
			return result, err
		}
		if len(result.Locations) == 0 || result.Locations[len(result.Locations)-1].ID != loc.ID {
			result.Locations = append(result.Locations, loc)
		}
		if productID.Valid {
			item.LocationID = loc.ID
			item.ProductID = productID.Int64
			item.SKU = sku.String
			item.ProductName = name.String
			item.Unit = unit.String
			item.Available = item.Physical - item.Reserved
			result.Stock = append(result.Stock, item)
		}
	}
	return result, rows.Err()
}
