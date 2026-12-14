package httpapi

import (
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
)

func safeCSVText(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@':
		return "'" + value
	default:
		return value
	}
}

func (a *API) registerReportRoutes(r fiber.Router) {
	r.Get("/dashboard", a.dashboard)
	r.Get("/reports/stocks", a.stockReport)
	r.Get("/reports/stocks.csv", a.stockReportCSV)
}

func (a *API) dashboard(c fiber.Ctx) error {
	ctx := c.RequestCtx()
	var warehouses, materials, positions int
	var totalValue float64
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM warehouses WHERE is_active=TRUE`).Scan(&warehouses); err != nil {
		return jsonError(c, 500, "Не удалось сформировать сводку")
	}
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM materials WHERE is_active=TRUE`).Scan(&materials); err != nil {
		return jsonError(c, 500, "Не удалось сформировать сводку")
	}
	if err := a.db.QueryRow(ctx, `SELECT COUNT(*) FROM stocks WHERE quantity>0`).Scan(&positions); err != nil {
		return jsonError(c, 500, "Не удалось сформировать сводку")
	}
	if err := a.db.QueryRow(ctx, `SELECT COALESCE(SUM(s.quantity*m.purchase_price),0)::float8 FROM stocks s JOIN materials m ON m.id=s.material_id`).Scan(&totalValue); err != nil {
		return jsonError(c, 500, "Не удалось рассчитать стоимость запасов")
	}

	rows, err := a.db.Query(ctx, `SELECT m.id,m.sku,m.name,w.name,s.quantity::float8,m.min_stock::float8,u.short_name FROM stocks s JOIN materials m ON m.id=s.material_id JOIN warehouses w ON w.id=s.warehouse_id JOIN measurement_units u ON u.id=m.unit_id WHERE m.is_active=TRUE AND m.min_stock>0 AND s.quantity<m.min_stock ORDER BY (m.min_stock-s.quantity) DESC LIMIT 8`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить материалы с низким остатком")
	}
	defer rows.Close()
	low := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var sku, name, warehouse, unit string
		var qty, min float64
		if err := rows.Scan(&id, &sku, &name, &warehouse, &qty, &min, &unit); err != nil {
			return jsonError(c, 500, "Ошибка чтения низких остатков")
		}
		low = append(low, fiber.Map{"material_id": id, "sku": sku, "name": name, "warehouse": warehouse, "quantity": qty, "min_stock": min, "unit": unit})
	}

	var movementCount, inventoryCount int
	_ = a.db.QueryRow(ctx, `SELECT COUNT(*) FROM stock_movements WHERE created_at>=date_trunc('month',NOW())`).Scan(&movementCount)
	_ = a.db.QueryRow(ctx, `SELECT COUNT(*) FROM inventory_documents WHERE created_at>=date_trunc('month',NOW())`).Scan(&inventoryCount)
	return c.JSON(fiber.Map{"warehouses": warehouses, "materials": materials, "positions": positions, "total_value": totalValue, "low_stock": low, "movements_this_month": movementCount, "inventories_this_month": inventoryCount})
}

func (a *API) stockReport(c fiber.Ctx) error {
	warehouseRaw := strings.TrimSpace(c.Query("warehouse_id"))
	groupRaw := strings.TrimSpace(c.Query("group_id"))
	q := strings.TrimSpace(c.Query("q"))
	var warehouseID, groupID any
	if warehouseRaw != "" {
		id, err := parseID(warehouseRaw)
		if err != nil {
			return jsonError(c, 400, "Неверный ID склада")
		}
		warehouseID = id
	}
	if groupRaw != "" {
		id, err := parseID(groupRaw)
		if err != nil {
			return jsonError(c, 400, "Неверный ID группы")
		}
		groupID = id
	}
	rows, err := a.db.Query(c.RequestCtx(), `
		SELECT w.id,w.code,w.name,d.name,m.id,m.sku,m.name,COALESCE(g.name,''),u.short_name,
		       s.quantity::float8,m.purchase_price::float8,(s.quantity*m.purchase_price)::float8,m.min_stock::float8
		FROM stocks s
		JOIN warehouses w ON w.id=s.warehouse_id
		JOIN departments d ON d.id=w.department_id
		JOIN materials m ON m.id=s.material_id
		JOIN measurement_units u ON u.id=m.unit_id
		LEFT JOIN nomenclature_groups g ON g.id=m.group_id
		WHERE ($1::bigint IS NULL OR w.id=$1)
		  AND ($2::bigint IS NULL OR m.group_id=$2)
		  AND ($3='' OR m.sku ILIKE '%'||$3||'%' OR m.name ILIKE '%'||$3||'%')
		ORDER BY w.name,COALESCE(g.name,''),m.name`, warehouseID, groupID, q)
	if err != nil {
		return jsonError(c, 500, "Не удалось сформировать отчёт по остаткам")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	var totalValue float64
	materialSet := make(map[int64]struct{})
	warehouseSet := make(map[int64]struct{})
	for rows.Next() {
		var whID, matID int64
		var whCode, whName, depName, sku, name, group, unit string
		var qty, price, value, min float64
		if err := rows.Scan(&whID, &whCode, &whName, &depName, &matID, &sku, &name, &group, &unit, &qty, &price, &value, &min); err != nil {
			return jsonError(c, 500, "Ошибка чтения отчёта")
		}
		items = append(items, fiber.Map{"warehouse_id": whID, "warehouse_code": whCode, "warehouse_name": whName, "department_name": depName, "material_id": matID, "sku": sku, "material_name": name, "group_name": group, "unit": unit, "quantity": qty, "purchase_price": price, "total_value": value, "min_stock": min, "is_low": min > 0 && qty < min})
		materialSet[matID] = struct{}{}
		warehouseSet[whID] = struct{}{}
		totalValue += value
	}
	return c.JSON(fiber.Map{"items": items, "summary": fiber.Map{"lines": len(items), "materials": len(materialSet), "warehouses": len(warehouseSet), "total_value": totalValue}})
}

func (a *API) stockReportCSV(c fiber.Ctx) error {
	warehouseRaw := strings.TrimSpace(c.Query("warehouse_id"))
	groupRaw := strings.TrimSpace(c.Query("group_id"))
	q := strings.TrimSpace(c.Query("q"))
	var warehouseID, groupID any
	if warehouseRaw != "" {
		id, err := parseID(warehouseRaw)
		if err != nil {
			return jsonError(c, 400, "Неверный ID склада")
		}
		warehouseID = id
	}
	if groupRaw != "" {
		id, err := parseID(groupRaw)
		if err != nil {
			return jsonError(c, 400, "Неверный ID группы")
		}
		groupID = id
	}
	rows, err := a.db.Query(c.RequestCtx(), `SELECT w.name,m.sku,m.name,COALESCE(g.name,''),u.short_name,s.quantity::float8,m.purchase_price::float8,(s.quantity*m.purchase_price)::float8 FROM stocks s JOIN warehouses w ON w.id=s.warehouse_id JOIN materials m ON m.id=s.material_id JOIN measurement_units u ON u.id=m.unit_id LEFT JOIN nomenclature_groups g ON g.id=m.group_id WHERE ($1::bigint IS NULL OR w.id=$1) AND ($2::bigint IS NULL OR m.group_id=$2) AND ($3='' OR m.sku ILIKE '%'||$3||'%' OR m.name ILIKE '%'||$3||'%') ORDER BY w.name,m.name`, warehouseID, groupID, q)
	if err != nil {
		return jsonError(c, 500, "Не удалось экспортировать отчёт")
	}
	defer rows.Close()
	var builder strings.Builder
	writer := csv.NewWriter(&builder)
	writer.Comma = ';'
	_ = writer.Write([]string{"Склад", "Артикул", "Материал", "Группа", "Ед. изм.", "Количество", "Цена за единицу", "Стоимость"})
	for rows.Next() {
		var wh, sku, name, group, unit string
		var qty, price, value float64
		if err := rows.Scan(&wh, &sku, &name, &group, &unit, &qty, &price, &value); err != nil {
			return jsonError(c, 500, "Ошибка формирования CSV")
		}
		_ = writer.Write([]string{safeCSVText(wh), safeCSVText(sku), safeCSVText(name), safeCSVText(group), safeCSVText(unit), fmt.Sprintf("%.3f", qty), fmt.Sprintf("%.2f", price), fmt.Sprintf("%.2f", value)})
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return jsonError(c, 500, "Ошибка формирования CSV")
	}
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=stocks-%s.csv", time.Now().Format("20060102")))
	return c.SendString("\xEF\xBB\xBF" + builder.String())
}
