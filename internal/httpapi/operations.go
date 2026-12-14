package httpapi

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
)

func (a *API) registerOperationRoutes(r fiber.Router) {
	r.Get("/inventory/stock", a.inventoryStock)
	r.Post("/inventory", a.createInventory)
	r.Get("/inventory", a.listInventories)
	r.Post("/movements", a.createMovement)
	r.Get("/movements", a.listMovements)
}

func decimal(value float64) string {
	return strconv.FormatFloat(value, 'f', 3, 64)
}

func documentNumber(prefix string) string {
	return fmt.Sprintf("%s-%s-%09d", prefix, time.Now().Format("20060102-150405"), time.Now().UnixNano()%1_000_000_000)
}

type operationItem struct {
	MaterialID int64   `json:"material_id"`
	Quantity   float64 `json:"quantity"`
}

type movementInput struct {
	SourceWarehouseID      int64           `json:"source_warehouse_id"`
	DestinationWarehouseID int64           `json:"destination_warehouse_id"`
	Comment                string          `json:"comment"`
	Items                  []operationItem `json:"items"`
}

type inventoryItemInput struct {
	MaterialID     int64   `json:"material_id"`
	ActualQuantity float64 `json:"actual_quantity"`
}

type inventoryInput struct {
	WarehouseID int64                `json:"warehouse_id"`
	Comment     string               `json:"comment"`
	Items       []inventoryItemInput `json:"items"`
}

func validateItems(items []operationItem) (map[int64]float64, []int64, error) {
	quantities := make(map[int64]float64)
	for _, item := range items {
		if item.MaterialID <= 0 || item.Quantity <= 0 || math.IsNaN(item.Quantity) || math.IsInf(item.Quantity, 0) {
			return nil, nil, fiber.NewError(400, "Количество должно быть больше нуля")
		}
		if math.Abs(item.Quantity*1000-math.Round(item.Quantity*1000)) > 0.000001 {
			return nil, nil, fiber.NewError(400, "Количество должно содержать не более трёх знаков после запятой")
		}
		quantities[item.MaterialID] += item.Quantity
		if quantities[item.MaterialID] > 99999999999.999 {
			return nil, nil, fiber.NewError(400, "Слишком большое количество материала")
		}
	}
	if len(quantities) == 0 {
		return nil, nil, fiber.NewError(400, "Добавьте хотя бы одну позицию")
	}
	ids := make([]int64, 0, len(quantities))
	for id := range quantities {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return quantities, ids, nil
}

func (a *API) createMovement(c fiber.Ctx) error {
	var in movementInput
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if in.SourceWarehouseID <= 0 || in.DestinationWarehouseID <= 0 || in.SourceWarehouseID == in.DestinationWarehouseID {
		return jsonError(c, 400, "Выберите разные склады отправления и получения")
	}
	quantities, ids, err := validateItems(in.Items)
	if err != nil {
		return err
	}

	ctx := c.RequestCtx()
	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return jsonError(c, 500, "Не удалось начать перемещение")
	}
	defer tx.Rollback(ctx)

	warehouseIDs := []int64{in.SourceWarehouseID, in.DestinationWarehouseID}
	sort.Slice(warehouseIDs, func(i, j int) bool { return warehouseIDs[i] < warehouseIDs[j] })
	for _, warehouseID := range warehouseIDs {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT is_active FROM warehouses WHERE id=$1 FOR UPDATE`, warehouseID).Scan(&active); err != nil || !active {
			return jsonError(c, 400, "Один из складов не найден или отключён")
		}
	}

	number := documentNumber("MOV")
	var movementID int64
	userID := c.Locals("userID").(int64)
	if err := tx.QueryRow(ctx, `INSERT INTO stock_movements(number,source_warehouse_id,destination_warehouse_id,created_by,comment) VALUES($1,$2,$3,$4,$5) RETURNING id`, number, in.SourceWarehouseID, in.DestinationWarehouseID, userID, in.Comment).Scan(&movementID); err != nil {
		return jsonError(c, 500, "Не удалось создать документ перемещения")
	}

	for _, materialID := range ids {
		var available float64
		err := tx.QueryRow(ctx, `SELECT quantity::float8 FROM stocks WHERE warehouse_id=$1 AND material_id=$2 FOR UPDATE`, in.SourceWarehouseID, materialID).Scan(&available)
		if err != nil && err != pgx.ErrNoRows {
			return jsonError(c, 500, "Не удалось проверить остаток материала")
		}
		qty := quantities[materialID]
		if available+0.0000001 < qty {
			return jsonError(c, 409, fmt.Sprintf("Недостаточно материала ID %d на складе-отправителе. Доступно: %.3f, требуется: %.3f", materialID, available, qty))
		}
		if _, err := tx.Exec(ctx, `UPDATE stocks SET quantity=quantity-$1::numeric, updated_at=NOW() WHERE warehouse_id=$2 AND material_id=$3`, decimal(qty), in.SourceWarehouseID, materialID); err != nil {
			return jsonError(c, 500, "Не удалось списать материал со склада-отправителя")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO stocks(warehouse_id,material_id,quantity) VALUES($1,$2,$3::numeric) ON CONFLICT(warehouse_id,material_id) DO UPDATE SET quantity=stocks.quantity+EXCLUDED.quantity,updated_at=NOW()`, in.DestinationWarehouseID, materialID, decimal(qty)); err != nil {
			return jsonError(c, 500, "Не удалось оприходовать материал на склад-получатель")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO movement_items(movement_id,material_id,quantity) VALUES($1,$2,$3::numeric)`, movementID, materialID, decimal(qty)); err != nil {
			return jsonError(c, 500, "Не удалось сохранить состав перемещения")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return jsonError(c, 500, "Не удалось провести перемещение")
	}
	return c.Status(201).JSON(fiber.Map{"id": movementID, "number": number, "status": "posted"})
}

func (a *API) listMovements(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `
		SELECT sm.id,sm.number,sm.created_at,sw.name,dw.name,u.username,sm.comment,
		       COUNT(mi.material_id)::int
		FROM stock_movements sm
		JOIN warehouses sw ON sw.id=sm.source_warehouse_id
		JOIN warehouses dw ON dw.id=sm.destination_warehouse_id
		JOIN users u ON u.id=sm.created_by
		LEFT JOIN movement_items mi ON mi.movement_id=sm.id
		GROUP BY sm.id,sw.name,dw.name,u.username
		ORDER BY sm.created_at DESC LIMIT 100`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить журнал перемещений")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var number, source, dest, user, comment string
		var created time.Time
		var count int
		if err := rows.Scan(&id, &number, &created, &source, &dest, &user, &comment, &count); err != nil {
			return jsonError(c, 500, "Ошибка чтения журнала перемещений")
		}
		items = append(items, fiber.Map{"id": id, "number": number, "created_at": created, "source_warehouse": source, "destination_warehouse": dest, "created_by": user, "comment": comment, "items_count": count})
	}
	return c.JSON(items)
}

func (a *API) inventoryStock(c fiber.Ctx) error {
	warehouseID, err := parseID(c.Query("warehouse_id"))
	if err != nil {
		return jsonError(c, 400, "Выберите склад")
	}
	rows, err := a.db.Query(c.RequestCtx(), `
		SELECT m.id,m.sku,m.name,u.short_name,COALESCE(g.name,''),COALESCE(s.quantity,0)::float8
		FROM materials m
		JOIN measurement_units u ON u.id=m.unit_id
		LEFT JOIN nomenclature_groups g ON g.id=m.group_id
		LEFT JOIN stocks s ON s.material_id=m.id AND s.warehouse_id=$1
		WHERE m.is_active=TRUE
		ORDER BY COALESCE(g.name,''),m.name`, warehouseID)
	if err != nil {
		return jsonError(c, 500, "Не удалось загрузить материалы для инвентаризации")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var sku, name, unit, group string
		var qty float64
		if err := rows.Scan(&id, &sku, &name, &unit, &group, &qty); err != nil {
			return jsonError(c, 500, "Ошибка чтения остатков")
		}
		items = append(items, fiber.Map{"material_id": id, "sku": sku, "name": name, "unit": unit, "group_name": group, "system_quantity": qty})
	}
	return c.JSON(items)
}

func (a *API) createInventory(c fiber.Ctx) error {
	var in inventoryInput
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Comment = strings.TrimSpace(in.Comment)
	if in.WarehouseID <= 0 {
		return jsonError(c, 400, "Выберите склад")
	}
	if len(in.Items) == 0 {
		return jsonError(c, 400, "В инвентаризации должна быть хотя бы одна позиция")
	}
	actual := make(map[int64]float64)
	ids := make([]int64, 0, len(in.Items))
	for _, item := range in.Items {
		if item.MaterialID <= 0 || item.ActualQuantity < 0 || math.IsNaN(item.ActualQuantity) || math.IsInf(item.ActualQuantity, 0) {
			return jsonError(c, 400, "Фактические остатки не могут быть отрицательными")
		}
		if math.Abs(item.ActualQuantity*1000-math.Round(item.ActualQuantity*1000)) > 0.000001 {
			return jsonError(c, 400, "Фактическое количество должно содержать не более трёх знаков после запятой")
		}
		if _, ok := actual[item.MaterialID]; !ok {
			ids = append(ids, item.MaterialID)
		}
		actual[item.MaterialID] = item.ActualQuantity
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	ctx := c.RequestCtx()
	tx, err := a.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return jsonError(c, 500, "Не удалось начать инвентаризацию")
	}
	defer tx.Rollback(ctx)
	var active bool
	if err := tx.QueryRow(ctx, `SELECT is_active FROM warehouses WHERE id=$1 FOR UPDATE`, in.WarehouseID).Scan(&active); err != nil || !active {
		return jsonError(c, 400, "Склад не найден или отключён")
	}
	number := documentNumber("INV")
	userID := c.Locals("userID").(int64)
	var inventoryID int64
	if err := tx.QueryRow(ctx, `INSERT INTO inventory_documents(number,warehouse_id,created_by,comment) VALUES($1,$2,$3,$4) RETURNING id`, number, in.WarehouseID, userID, in.Comment).Scan(&inventoryID); err != nil {
		return jsonError(c, 500, "Не удалось создать документ инвентаризации")
	}
	for _, materialID := range ids {
		var system float64
		err := tx.QueryRow(ctx, `SELECT quantity::float8 FROM stocks WHERE warehouse_id=$1 AND material_id=$2 FOR UPDATE`, in.WarehouseID, materialID).Scan(&system)
		if err != nil && err != pgx.ErrNoRows {
			return jsonError(c, 500, "Не удалось прочитать системный остаток")
		}
		actualQty := actual[materialID]
		diff := actualQty - system
		if _, err := tx.Exec(ctx, `INSERT INTO stocks(warehouse_id,material_id,quantity) VALUES($1,$2,$3::numeric) ON CONFLICT(warehouse_id,material_id) DO UPDATE SET quantity=EXCLUDED.quantity,updated_at=NOW()`, in.WarehouseID, materialID, decimal(actualQty)); err != nil {
			return jsonError(c, 400, "Проверьте список материалов инвентаризации")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO inventory_items(inventory_id,material_id,system_quantity,actual_quantity,difference) VALUES($1,$2,$3::numeric,$4::numeric,$5::numeric)`, inventoryID, materialID, decimal(system), decimal(actualQty), decimal(diff)); err != nil {
			return jsonError(c, 500, "Не удалось сохранить результаты пересчёта")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return jsonError(c, 500, "Не удалось провести инвентаризацию")
	}
	return c.Status(201).JSON(fiber.Map{"id": inventoryID, "number": number, "status": "posted"})
}

func (a *API) listInventories(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `SELECT i.id,i.number,i.created_at,w.name,u.username,i.comment,COUNT(ii.material_id)::int,COUNT(ii.material_id) FILTER (WHERE ii.difference<>0)::int FROM inventory_documents i JOIN warehouses w ON w.id=i.warehouse_id JOIN users u ON u.id=i.created_by LEFT JOIN inventory_items ii ON ii.inventory_id=i.id GROUP BY i.id,w.name,u.username ORDER BY i.created_at DESC LIMIT 100`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить журнал инвентаризаций")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var number, warehouse, user, comment string
		var created time.Time
		var count int
		var differences int
		if err := rows.Scan(&id, &number, &created, &warehouse, &user, &comment, &count, &differences); err != nil {
			return jsonError(c, 500, "Ошибка чтения инвентаризаций")
		}
		items = append(items, fiber.Map{"id": id, "number": number, "created_at": created, "warehouse": warehouse, "created_by": user, "comment": comment, "items_count": count, "items_with_difference": differences})
	}
	return c.JSON(items)
}

func (a *API) parseWarehouseQuery(c fiber.Ctx) (any, error) {
	raw := strings.TrimSpace(c.Query("warehouse_id"))
	if raw == "" {
		return nil, nil
	}
	id, err := parseID(raw)
	if err != nil {
		return nil, err
	}
	return id, nil
}
