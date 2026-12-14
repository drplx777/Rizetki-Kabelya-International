package httpapi

import (
	"strings"

	"github.com/gofiber/fiber/v3"
)

func (a *API) registerCatalogRoutes(r fiber.Router) {
	r.Get("/departments", a.listDepartments)
	r.Post("/departments", a.createDepartment)
	r.Put("/departments/:id", a.updateDepartment)

	r.Get("/warehouses", a.listWarehouses)
	r.Post("/warehouses", a.createWarehouse)
	r.Put("/warehouses/:id", a.updateWarehouse)

	r.Get("/units", a.listUnits)
	r.Post("/units", a.createUnit)
	r.Put("/units/:id", a.updateUnit)

	r.Get("/groups", a.listGroups)
	r.Post("/groups", a.createGroup)
	r.Put("/groups/:id", a.updateGroup)

	r.Get("/materials", a.listMaterials)
	r.Post("/materials", a.createMaterial)
	r.Put("/materials/:id", a.updateMaterial)
}

func (a *API) listDepartments(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `SELECT id,code,name,is_active FROM departments ORDER BY name`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить подразделения")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var code, name string
		var active bool
		if err := rows.Scan(&id, &code, &name, &active); err != nil {
			return jsonError(c, 500, "Ошибка чтения подразделений")
		}
		items = append(items, fiber.Map{"id": id, "code": code, "name": name, "is_active": active})
	}
	return c.JSON(items)
}

func (a *API) createDepartment(c fiber.Ctx) error {
	var in struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" || len(in.Code) > 32 || len(in.Name) > 160 {
		return jsonError(c, 400, "Код и название обязательны")
	}
	var id int64
	err := a.db.QueryRow(c.RequestCtx(), `INSERT INTO departments(code,name) VALUES($1,$2) RETURNING id`, in.Code, in.Name).Scan(&id)
	if err != nil {
		return jsonError(c, 409, "Подразделение с таким кодом уже существует или данные некорректны")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (a *API) updateDepartment(c fiber.Ctx) error {
	id, err := parseID(c.Params("id"))
	if err != nil {
		return jsonError(c, 400, "Неверный ID")
	}
	var in struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	ct, err := a.db.Exec(c.RequestCtx(), `UPDATE departments SET code=$1,name=$2,is_active=$3,updated_at=NOW() WHERE id=$4`, in.Code, in.Name, active, id)
	if err != nil {
		return jsonError(c, 409, "Не удалось обновить подразделение")
	}
	if ct.RowsAffected() == 0 {
		return jsonError(c, 404, "Подразделение не найдено")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (a *API) listWarehouses(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `SELECT w.id,w.code,w.name,w.department_id,d.name,w.is_active FROM warehouses w JOIN departments d ON d.id=w.department_id ORDER BY w.name`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить склады")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id, depID int64
		var code, name, depName string
		var active bool
		if err := rows.Scan(&id, &code, &name, &depID, &depName, &active); err != nil {
			return jsonError(c, 500, "Ошибка чтения складов")
		}
		items = append(items, fiber.Map{"id": id, "code": code, "name": name, "department_id": depID, "department_name": depName, "is_active": active})
	}
	return c.JSON(items)
}

func (a *API) createWarehouse(c fiber.Ctx) error {
	var in struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		DepartmentID int64  `json:"department_id"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if in.Code == "" || in.Name == "" || in.DepartmentID <= 0 {
		return jsonError(c, 400, "Заполните код, название и подразделение")
	}
	var id int64
	err := a.db.QueryRow(c.RequestCtx(), `INSERT INTO warehouses(code,name,department_id) VALUES($1,$2,$3) RETURNING id`, in.Code, in.Name, in.DepartmentID).Scan(&id)
	if err != nil {
		return jsonError(c, 409, "Не удалось создать склад: проверьте код и подразделение")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (a *API) updateWarehouse(c fiber.Ctx) error {
	id, err := parseID(c.Params("id"))
	if err != nil {
		return jsonError(c, 400, "Неверный ID")
	}
	var in struct {
		Code         string `json:"code"`
		Name         string `json:"name"`
		DepartmentID int64  `json:"department_id"`
		IsActive     *bool  `json:"is_active"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	ct, err := a.db.Exec(c.RequestCtx(), `UPDATE warehouses SET code=$1,name=$2,department_id=$3,is_active=$4,updated_at=NOW() WHERE id=$5`, in.Code, in.Name, in.DepartmentID, active, id)
	if err != nil {
		return jsonError(c, 409, "Не удалось обновить склад")
	}
	if ct.RowsAffected() == 0 {
		return jsonError(c, 404, "Склад не найден")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (a *API) listUnits(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `SELECT id,code,name,short_name FROM measurement_units ORDER BY name`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить единицы измерения")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var code, name, short string
		if err := rows.Scan(&id, &code, &name, &short); err != nil {
			return jsonError(c, 500, "Ошибка чтения единиц измерения")
		}
		items = append(items, fiber.Map{"id": id, "code": code, "name": name, "short_name": short})
	}
	return c.JSON(items)
}

func (a *API) createUnit(c fiber.Ctx) error {
	var in struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.ShortName = strings.TrimSpace(in.ShortName)
	if in.Code == "" || in.Name == "" || in.ShortName == "" {
		return jsonError(c, 400, "Заполните код, название и сокращение")
	}
	var id int64
	err := a.db.QueryRow(c.RequestCtx(), `INSERT INTO measurement_units(code,name,short_name) VALUES($1,$2,$3) RETURNING id`, in.Code, in.Name, in.ShortName).Scan(&id)
	if err != nil {
		return jsonError(c, 409, "Единица с таким кодом уже существует")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (a *API) updateUnit(c fiber.Ctx) error {
	id, err := parseID(c.Params("id"))
	if err != nil {
		return jsonError(c, 400, "Неверный ID")
	}
	var in struct {
		Code      string `json:"code"`
		Name      string `json:"name"`
		ShortName string `json:"short_name"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.ShortName = strings.TrimSpace(in.ShortName)
	ct, err := a.db.Exec(c.RequestCtx(), `UPDATE measurement_units SET code=$1,name=$2,short_name=$3 WHERE id=$4`, in.Code, in.Name, in.ShortName, id)
	if err != nil {
		return jsonError(c, 409, "Не удалось обновить единицу измерения")
	}
	if ct.RowsAffected() == 0 {
		return jsonError(c, 404, "Единица измерения не найдена")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (a *API) listGroups(c fiber.Ctx) error {
	rows, err := a.db.Query(c.RequestCtx(), `SELECT id,name FROM nomenclature_groups ORDER BY name`)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить номенклатурные группы")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return jsonError(c, 500, "Ошибка чтения групп")
		}
		items = append(items, fiber.Map{"id": id, "name": name})
	}
	return c.JSON(items)
}

func (a *API) createGroup(c fiber.Ctx) error {
	var in struct {
		Name string `json:"name"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 120 {
		return jsonError(c, 400, "Название группы обязательно (до 120 символов)")
	}
	var id int64
	err := a.db.QueryRow(c.RequestCtx(), `INSERT INTO nomenclature_groups(name) VALUES($1) RETURNING id`, in.Name).Scan(&id)
	if err != nil {
		return jsonError(c, 409, "Такая номенклатурная группа уже существует")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (a *API) updateGroup(c fiber.Ctx) error {
	id, err := parseID(c.Params("id"))
	if err != nil {
		return jsonError(c, 400, "Неверный ID")
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := bindBody(c, &in); err != nil {
		return err
	}
	in.Name = strings.TrimSpace(in.Name)
	ct, err := a.db.Exec(c.RequestCtx(), `UPDATE nomenclature_groups SET name=$1 WHERE id=$2`, in.Name, id)
	if err != nil {
		return jsonError(c, 409, "Не удалось обновить группу")
	}
	if ct.RowsAffected() == 0 {
		return jsonError(c, 404, "Группа не найдена")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

func (a *API) listMaterials(c fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	groupRaw := c.Query("group_id")
	var groupID any
	if groupRaw != "" {
		id, err := parseID(groupRaw)
		if err != nil {
			return jsonError(c, 400, "Неверный group_id")
		}
		groupID = id
	}
	rows, err := a.db.Query(c.RequestCtx(), `SELECT m.id,m.sku,m.name,COALESCE(m.group_id,0),COALESCE(g.name,''),m.unit_id,u.short_name,m.description,m.purchase_price::float8,m.min_stock::float8,m.is_active FROM materials m JOIN measurement_units u ON u.id=m.unit_id LEFT JOIN nomenclature_groups g ON g.id=m.group_id WHERE ($1::bigint IS NULL OR m.group_id=$1) AND ($2='' OR m.sku ILIKE '%'||$2||'%' OR m.name ILIKE '%'||$2||'%') ORDER BY COALESCE(g.name,''),m.name`, groupID, q)
	if err != nil {
		return jsonError(c, 500, "Не удалось получить материалы")
	}
	defer rows.Close()
	items := make([]fiber.Map, 0)
	for rows.Next() {
		var id, unitID int64
		var groupIDValue int64
		var sku, name, groupName, unit, desc string
		var price, min float64
		var active bool
		if err := rows.Scan(&id, &sku, &name, &groupIDValue, &groupName, &unitID, &unit, &desc, &price, &min, &active); err != nil {
			return jsonError(c, 500, "Ошибка чтения материалов")
		}
		var nullableGroupID any
		if groupIDValue > 0 {
			nullableGroupID = groupIDValue
		}
		items = append(items, fiber.Map{"id": id, "sku": sku, "name": name, "group_id": nullableGroupID, "group_name": groupName, "unit_id": unitID, "unit_short_name": unit, "description": desc, "purchase_price": price, "min_stock": min, "is_active": active})
	}
	return c.JSON(items)
}

type materialInput struct {
	SKU           string  `json:"sku"`
	Name          string  `json:"name"`
	GroupID       *int64  `json:"group_id"`
	UnitID        int64   `json:"unit_id"`
	Description   string  `json:"description"`
	PurchasePrice float64 `json:"purchase_price"`
	MinStock      float64 `json:"min_stock"`
	IsActive      *bool   `json:"is_active"`
}

func validateMaterial(in *materialInput) error {
	in.SKU = strings.TrimSpace(in.SKU)
	in.Name = strings.TrimSpace(in.Name)
	in.Description = strings.TrimSpace(in.Description)
	if in.SKU == "" || in.Name == "" || in.UnitID <= 0 {
		return fiber.NewError(400, "Артикул, название и единица измерения обязательны")
	}
	if len(in.SKU) > 64 || len(in.Name) > 240 || in.PurchasePrice < 0 || in.MinStock < 0 {
		return fiber.NewError(400, "Проверьте длину полей, цену и минимальный остаток")
	}
	if in.GroupID != nil && *in.GroupID <= 0 {
		return fiber.NewError(400, "Неверная номенклатурная группа")
	}
	return nil
}

func (a *API) createMaterial(c fiber.Ctx) error {
	var in materialInput
	if err := bindBody(c, &in); err != nil {
		return err
	}
	if err := validateMaterial(&in); err != nil {
		return err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var id int64
	err := a.db.QueryRow(c.RequestCtx(), `INSERT INTO materials(sku,name,group_id,unit_id,description,purchase_price,min_stock,is_active) VALUES($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`, in.SKU, in.Name, in.GroupID, in.UnitID, in.Description, in.PurchasePrice, in.MinStock, active).Scan(&id)
	if err != nil {
		return jsonError(c, 409, "Не удалось создать материал: проверьте уникальность артикула, группу и единицу")
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (a *API) updateMaterial(c fiber.Ctx) error {
	id, err := parseID(c.Params("id"))
	if err != nil {
		return jsonError(c, 400, "Неверный ID")
	}
	var in materialInput
	if err := bindBody(c, &in); err != nil {
		return err
	}
	if err := validateMaterial(&in); err != nil {
		return err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	ct, err := a.db.Exec(c.RequestCtx(), `UPDATE materials SET sku=$1,name=$2,group_id=$3,unit_id=$4,description=$5,purchase_price=$6,min_stock=$7,is_active=$8,updated_at=NOW() WHERE id=$9`, in.SKU, in.Name, in.GroupID, in.UnitID, in.Description, in.PurchasePrice, in.MinStock, active, id)
	if err != nil {
		return jsonError(c, 409, "Не удалось обновить материал: проверьте артикул и справочники")
	}
	if ct.RowsAffected() == 0 {
		return jsonError(c, 404, "Материал не найден")
	}
	return c.JSON(fiber.Map{"status": "ok"})
}
