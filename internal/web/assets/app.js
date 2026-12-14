'use strict';

const root = document.getElementById('root');
const toastRoot = document.getElementById('toast-root');
const state = { user: null, page: 'dashboard', materials: [], groups: [], units: [], warehouses: [], departments: [], inventoryRows: [], stockFilters: {}, materialQuery: '' };
let modalSubmit = null;

const NAV = [
  { label: 'Рабочее место', items: [
    ['dashboard', '⌂', 'Обзор'], ['stocks', '▤', 'Остатки и стоимость'], ['materials', '▧', 'Материалы']
  ]},
  { label: 'Складские операции', items: [
    ['movement', '⇄', 'Перемещение'], ['inventory', '✓', 'Инвентаризация'], ['history', '◷', 'Журнал документов']
  ]},
  { label: 'Настройки учёта', items: [
    ['warehouses', '▦', 'Склады и подразделения'], ['directories', '☷', 'Справочники']
  ]}
];
const PAGE_TITLES = {
  dashboard: ['Обзор', 'Сводная информация по складам и материалам'],
  stocks: ['Остатки и стоимость', 'Сводный отчёт по всем складам'],
  materials: ['Материалы', 'Карточки номенклатуры и группы материалов'],
  movement: ['Внутреннее перемещение', 'Передача материалов между складами'],
  inventory: ['Инвентаризация', 'Сверка фактических и учётных остатков'],
  history: ['Журнал документов', 'История перемещений и инвентаризаций'],
  warehouses: ['Склады и подразделения', 'Организационная структура складского учёта'],
  directories: ['Справочники', 'Номенклатурные группы и единицы измерения']
};

function esc(value) {
  return String(value ?? '').replace(/[&<>"']/g, ch => ({ '&':'&amp;', '<':'&lt;', '>':'&gt;', '"':'&quot;', "'":'&#39;' }[ch]));
}
function num(value, digits = 3) {
  return new Intl.NumberFormat('ru-RU', { minimumFractionDigits: 0, maximumFractionDigits: digits }).format(Number(value || 0));
}
function money(value) {
  return new Intl.NumberFormat('ru-RU', { style: 'currency', currency: 'RUB', maximumFractionDigits: 2 }).format(Number(value || 0));
}
function dateTime(value) {
  if (!value) return '—';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? '—' : new Intl.DateTimeFormat('ru-RU', { dateStyle: 'short', timeStyle: 'short' }).format(date);
}
function toast(message, error = false) {
  const el = document.createElement('div');
  el.className = `toast${error ? ' error' : ''}`;
  el.textContent = message;
  toastRoot.appendChild(el);
  setTimeout(() => el.remove(), 3600);
}
async function api(url, options = {}) {
  const headers = new Headers(options.headers || {});
  if (options.body && !(options.body instanceof FormData)) headers.set('Content-Type', 'application/json');
  const response = await fetch(url, { ...options, headers, credentials: 'same-origin' });
  const contentType = response.headers.get('content-type') || '';
  if (!response.ok) {
    let message = `Ошибка запроса (${response.status})`;
    if (contentType.includes('application/json')) {
      const payload = await response.json().catch(() => ({}));
      message = payload.error || message;
    }
    if (response.status === 401 && state.user) {
      state.user = null;
      renderLogin();
    }
    throw new Error(message);
  }
  if (contentType.includes('application/json')) return response.json();
  return response;
}
function qs(form) { return Object.fromEntries(new FormData(form).entries()); }
function selected(value, current) { return String(value) === String(current) ? 'selected' : ''; }
function navButton(item) {
  return `<button class="nav-btn ${state.page === item[0] ? 'active' : ''}" data-page="${item[0]}"><span class="nav-icon">${item[1]}</span><span>${item[2]}</span></button>`;
}

function renderLogin(message = '') {
  root.innerHTML = `
    <div class="login-wrap">
      <section class="login-brand">
        <div class="brand-mark">RK</div>
        <h1>Порядок<br>в каждом метре.</h1>
        <p>Единая система контроля материалов, складских остатков и внутренних перемещений компании.</p>
        <div class="login-foot">Складской контур · Внутренний учёт</div>
      </section>
      <section class="login-panel">
        <form class="login-card" id="login-form">
          <h2>Вход в систему</h2>
          <p>Введите учётные данные сотрудника.</p>
          ${message ? `<div class="notice">${esc(message)}</div>` : ''}
          <div class="field"><label for="username">Логин</label><input id="username" name="username" autocomplete="username" required placeholder="Например, admin"></div>
          <div class="field"><label for="password">Пароль</label><input id="password" name="password" type="password" autocomplete="current-password" required placeholder="Введите пароль"></div>
          <button class="btn btn-primary" type="submit">Войти в систему <span>→</span></button>
          <div class="login-foot" style="color:#98a3b2;margin-top:24px;font-size:11px">Ризетки-Кабеля-Интернейшонал</div>
        </form>
      </section>
    </div>`;
}

function renderShell() {
  const nav = NAV.map(group => `<div class="nav-label">${group.label}</div><div class="nav-list">${group.items.map(navButton).join('')}</div>`).join('');
  const date = new Intl.DateTimeFormat('ru-RU', { dateStyle: 'long' }).format(new Date());
  root.innerHTML = `
    <div class="app-shell">
      <aside class="sidebar" id="sidebar">
        <div class="side-brand"><div class="brand-mark">RK</div><div><strong>Ризетки-Кабеля-<br>Интернейшонал</strong><small>WAREHOUSE SYSTEM</small></div></div>
        ${nav}
        <div class="sidebar-spacer"></div>
        <div class="side-user"><div class="avatar">${esc((state.user?.username || 'U').slice(0,1).toUpperCase())}</div><div><strong>${esc(state.user?.username || 'Пользователь')}</strong><small>Сотрудник системы</small></div><button class="logout-btn" data-action="change-password" title="Сменить пароль">⌑</button><button class="logout-btn" data-action="logout" title="Выйти">↗</button></div>
      </aside>
      <div class="mobile-overlay" id="mobile-overlay"></div>
      <main class="main-area">
        <header class="topbar">
          <button class="mobile-menu" data-action="menu" aria-label="Меню">☰</button>
          <div><h1 id="top-title">${PAGE_TITLES[state.page][0]}</h1><p id="top-subtitle">${PAGE_TITLES[state.page][1]}</p></div>
          <div class="top-actions"><span class="top-date">${date}</span><div class="avatar">${esc((state.user?.username || 'U').slice(0,1).toUpperCase())}</div></div>
        </header>
        <section class="page-content" id="page-content"><div class="empty-state"><div class="loader" style="margin:0 auto 12px"></div>Загрузка данных</div></section>
      </main>
    </div>
    <div id="modal-root"></div>`;
}

async function init() {
  try {
    const data = await api('/api/me');
    state.user = data.user;
    renderShell();
    await showPage('dashboard');
  } catch (error) {
    state.user = null;
    renderLogin();
  }
}

async function showPage(page) {
  state.page = page;
  const titles = PAGE_TITLES[page] || PAGE_TITLES.dashboard;
  const title = document.getElementById('top-title');
  const subtitle = document.getElementById('top-subtitle');
  if (title) title.textContent = titles[0];
  if (subtitle) subtitle.textContent = titles[1];
  document.querySelectorAll('.nav-btn').forEach(button => button.classList.toggle('active', button.dataset.page === page));
  const content = document.getElementById('page-content');
  if (!content) return;
  content.innerHTML = '<div class="empty-state"><div class="loader" style="margin:0 auto 12px"></div>Загрузка данных</div>';
  try {
    switch (page) {
      case 'dashboard': await renderDashboard(content); break;
      case 'stocks': await renderStocks(content); break;
      case 'materials': await renderMaterials(content); break;
      case 'movement': await renderMovement(content); break;
      case 'inventory': await renderInventory(content); break;
      case 'history': await renderHistory(content); break;
      case 'warehouses': await renderWarehouses(content); break;
      case 'directories': await renderDirectories(content); break;
      default: await renderDashboard(content);
    }
  } catch (error) {
    content.innerHTML = `<div class="panel"><div class="empty-state"><b>Не удалось загрузить раздел</b>${esc(error.message)}<div style="margin-top:14px"><button class="btn btn-soft" data-action="refresh">Повторить</button></div></div></div>`;
  }
}

function pageHead(title, description, actions = '') {
  return `<div class="page-head"><div><h2>${title}</h2><p>${description}</p></div><div class="page-actions">${actions}</div></div>`;
}
function statCard(label, value, note, icon) {
  return `<article class="stat-card"><div class="stat-top"><span>${label}</span><span class="stat-icon">${icon}</span></div><div class="stat-value">${value}</div><div class="stat-note">${note}</div></article>`;
}
function emptyRows(cols, message = 'Записей пока нет') {
  return `<tr><td colspan="${cols}" class="empty-state">${message}</td></tr>`;
}
function groupOptions(groups, selectedID = '') {
  return `<option value="">Все группы</option>${groups.map(g => `<option value="${g.id}" ${selected(g.id, selectedID)}>${esc(g.name)}</option>`).join('')}`;
}
function warehouseOptions(warehouses, selectedID = '', activeOnly = false) {
  const list = activeOnly ? warehouses.filter(w => w.is_active) : warehouses;
  return list.map(w => `<option value="${w.id}" ${selected(w.id, selectedID)}>${esc(w.name)} · ${esc(w.code)}</option>`).join('');
}

async function renderDashboard(container) {
  const data = await api('/api/dashboard');
  container.innerHTML = `
    ${pageHead('Сводка по компании', 'Ключевые показатели складского контура и состояние запасов', '<button class="btn btn-soft" data-action="refresh">↻ Обновить данные</button>')}
    <div class="grid stats-grid">
      ${statCard('Активные склады', num(data.warehouses,0), 'В системе учёта', '▦')}
      ${statCard('Номенклатура', num(data.materials,0), 'Активные карточки материалов', '▧')}
      ${statCard('Позиции с остатком', num(data.positions,0), 'Складские записи больше нуля', '▤')}
      ${statCard('Стоимость запасов', money(data.total_value), 'По учётной цене материалов', '₽')}
    </div>
    <div class="grid dashboard-grid">
      <section class="panel"><div class="panel-head"><div><h3>Быстрые действия</h3><p>Основные операции учёта</p></div></div><div class="panel-body"><div class="quick-grid">
        <button class="quick-card" data-page="movement"><span>⇄</span><strong>Переместить материал</strong><small>Оформить передачу между складами</small></button>
        <button class="quick-card" data-page="inventory"><span>✓</span><strong>Провести инвентаризацию</strong><small>Сверить фактические количества</small></button>
        <button class="quick-card" data-page="materials"><span>＋</span><strong>Добавить материал</strong><small>Создать карточку номенклатуры</small></button>
        <button class="quick-card" data-page="stocks"><span>▤</span><strong>Открыть остатки</strong><small>Посмотреть количество и стоимость</small></button>
      </div></div></section>
      <section class="panel"><div class="panel-head"><div><h3>Требуют внимания</h3><p>Материалы ниже минимального остатка</p></div><span class="tag ${data.low_stock?.length ? 'tag-red' : 'tag-green'}">${data.low_stock?.length ? `Найдено: ${data.low_stock.length}` : 'В норме'}</span></div><div class="panel-body"><div class="low-list">
        ${(data.low_stock || []).map(x => `<div class="low-item"><div><strong>${esc(x.name)}</strong><small>${esc(x.sku)} · ${esc(x.warehouse)}</small></div><div class="low-qty"><strong>${num(x.quantity)} ${esc(x.unit)}</strong><small>минимум ${num(x.min_stock)}</small></div></div>`).join('') || '<div class="empty-state"><b>Критичных остатков нет</b>Материалы не опускаются ниже заданного минимума.</div>'}
      </div></div></section>
    </div>
    <div class="grid" style="grid-template-columns:repeat(2,minmax(0,1fr));margin-top:16px">
      <section class="panel"><div class="panel-body"><div class="stat-top"><span>Перемещения в текущем месяце</span><span class="stat-icon">⇄</span></div><div class="stat-value">${num(data.movements_this_month,0)}</div><div class="stat-note">Проведённые документы перемещения</div></div></section>
      <section class="panel"><div class="panel-body"><div class="stat-top"><span>Инвентаризации в текущем месяце</span><span class="stat-icon">✓</span></div><div class="stat-value">${num(data.inventories_this_month,0)}</div><div class="stat-note">Документы фактической сверки остатков</div></div></section>
    </div>`;
}

async function renderStocks(container) {
  const [warehouses, groups] = await Promise.all([api('/api/warehouses'), api('/api/groups')]);
  state.warehouses = warehouses; state.groups = groups;
  const filters = state.stockFilters;
  const params = new URLSearchParams();
  if (filters.warehouse_id) params.set('warehouse_id', filters.warehouse_id);
  if (filters.group_id) params.set('group_id', filters.group_id);
  if (filters.q) params.set('q', filters.q);
  const report = await api(`/api/reports/stocks?${params.toString()}`);
  const rows = report.items || [];
  container.innerHTML = `
    ${pageHead('Остатки материалов', 'Общий отчёт по всем складам с оценкой запасов', '<a class="btn btn-soft" href="/api/reports/stocks.csv" id="csv-export">↓ Экспорт CSV</a>')}
    <form class="toolbar" id="stock-filter">
      <div class="control"><select name="warehouse_id"><option value="">Все склады</option>${warehouseOptions(warehouses,filters.warehouse_id)}</select></div>
      <div class="control"><select name="group_id">${groupOptions(groups,filters.group_id)}</select></div>
      <div class="control search-control"><input name="q" value="${esc(filters.q || '')}" placeholder="Поиск по артикулу или названию"></div>
      <button class="btn btn-primary" type="submit">Применить</button><button class="btn btn-soft" type="button" data-action="clear-stock-filter">Сбросить</button>
    </form>
    <div class="grid stats-grid" style="grid-template-columns:repeat(3,minmax(0,1fr));margin-bottom:15px">
      ${statCard('Строк отчёта',num(report.summary.lines,0),'С учётом заданных фильтров','▤')}
      ${statCard('Материалов в отчёте',num(report.summary.materials,0),'Уникальных карточек номенклатуры','▧')}
      ${statCard('Общая стоимость',money(report.summary.total_value),'Количество × учётная цена','₽')}
    </div>
    <section class="panel"><div class="table-wrap"><table><thead><tr><th>Склад / подразделение</th><th>Материал</th><th>Группа</th><th>Остаток</th><th>Цена</th><th>Стоимость</th><th>Контроль</th></tr></thead><tbody>
      ${rows.map(x => `<tr><td><div class="td-main">${esc(x.warehouse_name)}</div><div class="td-sub">${esc(x.department_name)} · ${esc(x.warehouse_code)}</div></td><td><div class="td-main">${esc(x.material_name)}</div><div class="td-sub">${esc(x.sku)}</div></td><td>${esc(x.group_name || 'Без группы')}</td><td class="number">${num(x.quantity)} ${esc(x.unit)}</td><td class="number">${money(x.purchase_price)}</td><td class="money number">${money(x.total_value)}</td><td>${x.is_low ? '<span class="tag tag-red">Ниже минимума</span>' : '<span class="tag tag-green">Норма</span>'}</td></tr>`).join('') || emptyRows(7,'По заданным условиям остатки не найдены')}
    </tbody></table></div><div class="table-footer"><span>Показано строк: ${rows.length}</span><span>Цены указаны в рублях</span></div></section>`;
  const link = document.getElementById('csv-export');
  if (link) link.href = `/api/reports/stocks.csv?${params.toString()}`;
}

async function renderMaterials(container) {
  const [materials, groups, units] = await Promise.all([
    api(`/api/materials?q=${encodeURIComponent(state.materialQuery || '')}`), api('/api/groups'), api('/api/units')
  ]);
  state.materials = materials; state.groups = groups; state.units = units;
  container.innerHTML = `
    ${pageHead('Карточки материалов', 'Номенклатура сгруппирована по видам материалов', '<button class="btn btn-primary" data-action="new-material">＋ Новый материал</button>')}
    <form class="toolbar" id="material-filter"><div class="control search-control"><input name="q" value="${esc(state.materialQuery)}" placeholder="Поиск по артикулу или названию"></div><button class="btn btn-primary" type="submit">Найти</button><button class="btn btn-soft" type="button" data-action="clear-material-filter">Сбросить</button></form>
    <section class="panel"><div class="table-wrap"><table><thead><tr><th>Артикул / наименование</th><th>Номенклатурная группа</th><th>Ед. изм.</th><th>Учётная цена</th><th>Мин. остаток</th><th>Состояние</th><th></th></tr></thead><tbody>
      ${materials.map(x => `<tr><td><div class="td-main">${esc(x.name)}</div><div class="td-sub">${esc(x.sku)}</div></td><td>${esc(x.group_name || 'Без группы')}</td><td>${esc(x.unit_short_name)}</td><td class="number">${money(x.purchase_price)}</td><td class="number">${num(x.min_stock)} ${esc(x.unit_short_name)}</td><td>${x.is_active ? '<span class="tag tag-green">Активен</span>' : '<span class="tag">Архив</span>'}</td><td><button class="icon-btn" data-action="edit-material" data-id="${x.id}" title="Редактировать">✎</button></td></tr>`).join('') || emptyRows(7,'Материалы ещё не добавлены')}
    </tbody></table></div><div class="table-footer"><span>Карточек: ${materials.length}</span><span>Изменения сохраняются в PostgreSQL</span></div></section>`;
}

function materialModal(material = null) {
  const m = material || { sku:'', name:'', group_id:'', unit_id: state.units[0]?.id || '', description:'', purchase_price:0, min_stock:0, is_active:true };
  openModal(material ? 'Редактирование материала' : 'Новая карточка материала', `
    <div class="form-grid">
      <div class="field"><label>Артикул *</label><input name="sku" required maxlength="64" value="${esc(m.sku)}" placeholder="CAB-0001"></div>
      <div class="field"><label>Наименование *</label><input name="name" required maxlength="240" value="${esc(m.name)}" placeholder="Кабель силовой ВВГнг"></div>
      <div class="field"><label>Номенклатурная группа</label><select name="group_id"><option value="">Без группы</option>${state.groups.map(g=>`<option value="${g.id}" ${selected(g.id,m.group_id)}>${esc(g.name)}</option>`).join('')}</select></div>
      <div class="field"><label>Единица измерения *</label><select name="unit_id" required>${state.units.map(u=>`<option value="${u.id}" ${selected(u.id,m.unit_id)}>${esc(u.name)} (${esc(u.short_name)})</option>`).join('')}</select></div>
      <div class="field"><label>Учётная цена, ₽</label><input name="purchase_price" type="number" min="0" step="0.01" required value="${esc(m.purchase_price)}"></div>
      <div class="field"><label>Минимальный остаток</label><input name="min_stock" type="number" min="0" step="0.001" required value="${esc(m.min_stock)}"></div>
      <div class="field wide"><label>Описание</label><textarea name="description" rows="3" placeholder="Характеристики или примечание">${esc(m.description)}</textarea></div>
      <label class="field wide" style="flex-direction:row;align-items:center"><input style="width:16px;min-height:16px" type="checkbox" name="is_active" ${m.is_active ? 'checked' : ''}> <span>Материал активен</span></label>
    </div>`, async form => {
      const data = qs(form);
      const payload = { sku:data.sku, name:data.name, group_id:data.group_id ? Number(data.group_id) : null, unit_id:Number(data.unit_id), description:data.description || '', purchase_price:Number(data.purchase_price), min_stock:Number(data.min_stock), is_active:form.elements.is_active.checked };
      await api(material ? `/api/materials/${material.id}` : '/api/materials', { method: material ? 'PUT' : 'POST', body: JSON.stringify(payload) });
      closeModal(); toast(material ? 'Карточка материала обновлена' : 'Материал добавлен'); await showPage('materials');
    }, material ? 'Сохранить' : 'Создать карточку');
}

async function renderMovement(container) {
  const [warehouses, materials] = await Promise.all([api('/api/warehouses'), api('/api/materials')]);
  state.warehouses = warehouses; state.materials = materials.filter(x => x.is_active);
  const opts = state.materials.map(m=>`<option value="${m.id}">${esc(m.sku)} — ${esc(m.name)} (${esc(m.unit_short_name)})</option>`).join('');
  container.innerHTML = `
    ${pageHead('Новое перемещение', 'Количество будет списано со склада-отправителя и зачислено на склад-получатель')}
    <div class="notice"><strong>Важно.</strong> Документ проводится атомарно: если хотя бы по одной позиции недостаточно остатка, все изменения отменяются. Повторное ручное списание не требуется.</div>
    <form id="movement-form" class="panel">
      <div class="panel-head"><div><h3>Параметры документа</h3><p>Выберите направление движения материалов</p></div><span class="tag tag-blue">Новый документ</span></div>
      <div class="panel-body">
        <div class="form-grid">
          <div class="field"><label>Склад-отправитель *</label><select name="source_warehouse_id" required><option value="">Выберите склад</option>${warehouseOptions(warehouses, '', true)}</select></div>
          <div class="field"><label>Склад-получатель *</label><select name="destination_warehouse_id" required><option value="">Выберите склад</option>${warehouseOptions(warehouses, '', true)}</select></div>
          <div class="field wide"><label>Комментарий</label><input name="comment" maxlength="500" placeholder="Причина или основание перемещения"></div>
        </div>
        <div style="display:flex;align-items:center;justify-content:space-between;margin:25px 0 12px"><div><strong>Состав перемещения</strong><div class="td-sub">Укажите материал и количество</div></div><button class="btn btn-soft btn-small" type="button" data-action="add-move-row">＋ Добавить позицию</button></div>
        <div class="row-list" id="move-items">${movementRow(opts)}</div>
        <div class="operation-summary"><span>Количество строк: <b id="move-count">1</b></span><span>Проверка остатков выполняется при проведении</span></div>
        <div style="display:flex;justify-content:flex-end"><button class="btn btn-primary" type="submit">Провести перемещение →</button></div>
      </div>
    </form>`;
}
function movementRow(options) {
  return `<div class="operation-row"><div class="field"><label>Материал</label><select name="material_id" required><option value="">Выберите материал</option>${options}</select></div><div class="field"><label>Количество</label><input name="quantity" type="number" min="0.001" step="0.001" required placeholder="0.000"></div><button type="button" class="icon-btn" data-action="remove-move-row" title="Удалить позицию">×</button></div>`;
}

async function renderInventory(container) {
  const warehouses = await api('/api/warehouses'); state.warehouses = warehouses;
  container.innerHTML = `
    ${pageHead('Инвентаризация склада', 'Введите фактическое количество по каждой активной карточке материала')}
    <div class="notice"><strong>Порядок проведения.</strong> Сначала загрузите позиции выбранного склада. Система подставит учётные остатки. После корректировки фактических количеств проведение документа приведёт складские остатки к введённым значениям.</div>
    <section class="panel"><div class="panel-head"><div><h3>Выбор склада</h3><p>Загрузка текущих остатков и номенклатуры</p></div></div><div class="panel-body"><form id="inventory-load-form" class="toolbar" style="margin:0;padding:0;border:0">
      <div class="control"><select name="warehouse_id" required><option value="">Выберите склад</option>${warehouseOptions(warehouses, '', true)}</select></div><button class="btn btn-primary" type="submit">Загрузить позиции</button>
    </form></div></section>
    <div id="inventory-workspace" style="margin-top:16px"></div>`;
}
async function loadInventoryWorkspace(warehouseID) {
  const rows = await api(`/api/inventory/stock?warehouse_id=${encodeURIComponent(warehouseID)}`);
  state.inventoryRows = rows; state.inventoryWarehouseID = warehouseID;
  const target = document.getElementById('inventory-workspace'); if (!target) return;
  target.innerHTML = `<form id="inventory-form" class="panel"><div class="panel-head"><div><h3>Фактические остатки</h3><p>Позиций загружено: ${rows.length}</p></div><span class="tag tag-blue">Сверка</span></div><div class="panel-body">
    <div class="field" style="margin-bottom:16px"><label>Комментарий к инвентаризации</label><input name="comment" maxlength="500" placeholder="Например, плановая инвентаризация"></div>
    <div class="table-wrap"><table><thead><tr><th>Артикул / материал</th><th>Группа</th><th>Учётный остаток</th><th>Фактический остаток</th></tr></thead><tbody>
      ${rows.map(x=>`<tr><td><div class="td-main">${esc(x.name)}</div><div class="td-sub">${esc(x.sku)}</div></td><td>${esc(x.group_name || 'Без группы')}</td><td class="number">${num(x.system_quantity)} ${esc(x.unit)}</td><td style="min-width:145px"><input class="actual-qty" data-material-id="${x.material_id}" type="number" min="0" step="0.001" required value="${esc(x.system_quantity)}" aria-label="Фактический остаток"></td></tr>`).join('') || emptyRows(4,'В справочнике нет активных материалов')}
    </tbody></table></div>
    <div style="display:flex;justify-content:space-between;align-items:center;gap:12px;margin-top:18px"><span class="muted" style="font-size:11px">Будет создан документ с фиксацией расхождений и корректировкой остатков.</span><button class="btn btn-primary" type="submit" ${rows.length ? '' : 'disabled'}>Провести инвентаризацию →</button></div>
  </div></form>`;
}

async function renderHistory(container) {
  const [movements, inventories] = await Promise.all([api('/api/movements'), api('/api/inventory')]);
  container.innerHTML = `
    ${pageHead('Журнал документов', 'Последние перемещения и проведённые инвентаризации', '<button class="btn btn-soft" data-action="refresh">↻ Обновить</button>')}
    <section class="panel" style="margin-bottom:16px"><div class="panel-head"><div><h3>Перемещения</h3><p>До 100 последних документов</p></div><span class="tag">${movements.length} документов</span></div><div class="table-wrap"><table><thead><tr><th>Номер / дата</th><th>Откуда</th><th>Куда</th><th>Позиций</th><th>Оформил</th></tr></thead><tbody>
      ${movements.map(x=>`<tr><td><div class="td-main">${esc(x.number)}</div><div class="td-sub">${dateTime(x.created_at)}</div></td><td>${esc(x.source_warehouse)}</td><td>${esc(x.destination_warehouse)}</td><td>${x.items_count}</td><td>${esc(x.created_by)}</td></tr>`).join('') || emptyRows(5)}
    </tbody></table></div></section>
    <section class="panel"><div class="panel-head"><div><h3>Инвентаризации</h3><p>История сверки фактических остатков</p></div><span class="tag">${inventories.length} документов</span></div><div class="table-wrap"><table><thead><tr><th>Номер / дата</th><th>Склад</th><th>Позиций</th><th>Позиций с расхождением</th><th>Оформил</th></tr></thead><tbody>
      ${inventories.map(x=>`<tr><td><div class="td-main">${esc(x.number)}</div><div class="td-sub">${dateTime(x.created_at)}</div></td><td>${esc(x.warehouse)}</td><td>${x.items_count}</td><td class="number">${x.items_with_difference}</td><td>${esc(x.created_by)}</td></tr>`).join('') || emptyRows(5)}
    </tbody></table></div></section>`;
}

async function renderWarehouses(container) {
  const [warehouses, departments] = await Promise.all([api('/api/warehouses'), api('/api/departments')]);
  state.warehouses=warehouses;state.departments=departments;
  container.innerHTML = `
    ${pageHead('Склады и подразделения', 'Связь складов с организационными подразделениями', '<button class="btn btn-soft" data-action="new-department">＋ Подразделение</button><button class="btn btn-primary" data-action="new-warehouse">＋ Новый склад</button>')}
    <section class="panel" style="margin-bottom:16px"><div class="panel-head"><div><h3>Склады</h3><p>Склад относится к одному подразделению</p></div><span class="tag">${warehouses.length} складов</span></div><div class="table-wrap"><table><thead><tr><th>Код</th><th>Наименование</th><th>Подразделение</th><th>Состояние</th></tr></thead><tbody>
      ${warehouses.map(w=>`<tr><td><span class="tag">${esc(w.code)}</span></td><td class="td-main">${esc(w.name)}</td><td>${esc(w.department_name)}</td><td>${w.is_active?'<span class="tag tag-green">Активен</span>':'<span class="tag">Отключён</span>'}</td></tr>`).join('')||emptyRows(4)}
    </tbody></table></div></section>
    <section class="panel"><div class="panel-head"><div><h3>Подразделения</h3><p>Организационные единицы предприятия</p></div><span class="tag">${departments.length} подразделений</span></div><div class="table-wrap"><table><thead><tr><th>Код</th><th>Наименование</th><th>Состояние</th></tr></thead><tbody>
      ${departments.map(d=>`<tr><td><span class="tag">${esc(d.code)}</span></td><td class="td-main">${esc(d.name)}</td><td>${d.is_active?'<span class="tag tag-green">Активно</span>':'<span class="tag">Отключено</span>'}</td></tr>`).join('')||emptyRows(3)}
    </tbody></table></div></section>`;
}

async function renderDirectories(container) {
  const [groups, units] = await Promise.all([api('/api/groups'), api('/api/units')]); state.groups=groups;state.units=units;
  container.innerHTML = `
    ${pageHead('Справочники', 'Списки для классификации материалов и выбора единиц учёта')}
    <div class="grid" style="grid-template-columns:repeat(2,minmax(0,1fr));gap:16px">
      <section class="panel"><div class="panel-head"><div><h3>Номенклатурные группы</h3><p>Классификация карточек материалов</p></div><button class="btn btn-primary btn-small" data-action="new-group">＋ Добавить</button></div><div class="table-wrap"><table><thead><tr><th>Наименование группы</th></tr></thead><tbody>${groups.map(g=>`<tr><td class="td-main">${esc(g.name)}</td></tr>`).join('')||emptyRows(1)}</tbody></table></div></section>
      <section class="panel"><div class="panel-head"><div><h3>Единицы измерения</h3><p>Количество материалов в учёте</p></div><button class="btn btn-primary btn-small" data-action="new-unit">＋ Добавить</button></div><div class="table-wrap"><table><thead><tr><th>Код</th><th>Название</th><th>Обозначение</th></tr></thead><tbody>${units.map(u=>`<tr><td><span class="tag">${esc(u.code)}</span></td><td class="td-main">${esc(u.name)}</td><td>${esc(u.short_name)}</td></tr>`).join('')||emptyRows(3)}</tbody></table></div></section>
    </div>`;
}

function openModal(title, body, submit, submitLabel = 'Сохранить') {
  modalSubmit = submit;
  const modalRoot = document.getElementById('modal-root'); if (!modalRoot) return;
  modalRoot.innerHTML = `<div class="modal-backdrop" data-action="backdrop-close"><div class="modal" role="dialog" aria-modal="true"><div class="modal-head"><h3>${title}</h3><button class="modal-close" type="button" data-action="close-modal">×</button></div><form id="modal-form"><div class="modal-body">${body}</div><div class="modal-foot"><button type="button" class="btn btn-soft" data-action="close-modal">Отмена</button><button type="submit" class="btn btn-primary">${submitLabel}</button></div></form></div></div>`;
  const first = modalRoot.querySelector('input,select,textarea'); if (first) first.focus();
}
function closeModal() { const node=document.getElementById('modal-root'); if(node)node.innerHTML=''; modalSubmit=null; }

function simpleField(label, name, value = '', placeholder = '') {
  return `<div class="field"><label>${label}</label><input name="${name}" required value="${esc(value)}" placeholder="${esc(placeholder)}"></div>`;
}
function departmentModal() {
  openModal('Новое подразделение', `<div class="form-grid">${simpleField('Код подразделения *','code','','DEP-01')}${simpleField('Название *','name','','Служба снабжения')}</div>`, async form=>{const d=qs(form);await api('/api/departments',{method:'POST',body:JSON.stringify(d)});closeModal();toast('Подразделение добавлено');await showPage('warehouses');},'Создать');
}
function warehouseModal() {
  if (!state.departments.length) { toast('Сначала создайте подразделение',true); return; }
  openModal('Новый склад', `<div class="form-grid">${simpleField('Код склада *','code','','WH-002')}${simpleField('Название *','name','','Склад комплектующих')}<div class="field wide"><label>Подразделение *</label><select name="department_id" required>${state.departments.filter(d=>d.is_active).map(d=>`<option value="${d.id}">${esc(d.name)}</option>`).join('')}</select></div></div>`, async form=>{const d=qs(form);d.department_id=Number(d.department_id);await api('/api/warehouses',{method:'POST',body:JSON.stringify(d)});closeModal();toast('Склад добавлен');await showPage('warehouses');},'Создать склад');
}
function groupModal() {
  openModal('Номенклатурная группа', `<div class="form-grid">${simpleField('Название группы *','name','','Кабели силовые')}</div>`, async form=>{await api('/api/groups',{method:'POST',body:JSON.stringify(qs(form))});closeModal();toast('Группа добавлена');await showPage('directories');},'Добавить');
}
function unitModal() {
  openModal('Единица измерения', `<div class="form-grid">${simpleField('Код *','code','','M')}${simpleField('Название *','name','','Метр')}${simpleField('Сокращение *','short_name','','м')}</div>`, async form=>{await api('/api/units',{method:'POST',body:JSON.stringify(qs(form))});closeModal();toast('Единица измерения добавлена');await showPage('directories');},'Добавить');
}

async function handleSubmit(event) {
  const form = event.target;
  if (!(form instanceof HTMLFormElement)) return;
  if (form.id === 'login-form') {
    event.preventDefault();
    try { const data=qs(form);const result=await api('/api/login',{method:'POST',body:JSON.stringify(data)});state.user=result.user;renderShell();await showPage('dashboard');toast('Вход выполнен'); }
    catch(error){renderLogin(error.message);}
    return;
  }
  if (form.id === 'modal-form') {
    event.preventDefault();
    const submit=form.querySelector('button[type="submit"]');if(submit)submit.disabled=true;
    try { if(modalSubmit)await modalSubmit(form); }
    catch(error){toast(error.message,true);if(submit)submit.disabled=false;}
    return;
  }
  if (form.id === 'material-filter') { event.preventDefault();state.materialQuery=qs(form).q||'';await showPage('materials');return; }
  if (form.id === 'stock-filter') { event.preventDefault();state.stockFilters=qs(form);await showPage('stocks');return; }
  if (form.id === 'movement-form') {
    event.preventDefault();
    const data=qs(form);const items=[...form.querySelectorAll('.operation-row')].map(row=>({material_id:Number(row.querySelector('[name="material_id"]').value),quantity:Number(row.querySelector('[name="quantity"]').value)}));
    const button=form.querySelector('button[type="submit"]');button.disabled=true;
    try {const result=await api('/api/movements',{method:'POST',body:JSON.stringify({source_warehouse_id:Number(data.source_warehouse_id),destination_warehouse_id:Number(data.destination_warehouse_id),comment:data.comment||'',items})});toast(`Перемещение ${result.number} проведено`);await showPage('history');}
    catch(error){toast(error.message,true);button.disabled=false;}
    return;
  }
  if (form.id === 'inventory-load-form') {
    event.preventDefault();const warehouseID=qs(form).warehouse_id;if(!warehouseID)return;
    const target=document.getElementById('inventory-workspace');target.innerHTML='<div class="panel"><div class="empty-state">Загрузка позиций…</div></div>';
    try{await loadInventoryWorkspace(warehouseID);}catch(error){target.innerHTML=`<div class="notice">${esc(error.message)}</div>`;}return;
  }
  if (form.id === 'inventory-form') {
    event.preventDefault();const items=[...form.querySelectorAll('.actual-qty')].map(input=>({material_id:Number(input.dataset.materialId),actual_quantity:Number(input.value)}));const comment=form.elements.comment.value;
    if(items.some(x=>!Number.isFinite(x.actual_quantity)||x.actual_quantity<0)){toast('Проверьте фактические количества',true);return;}
    const button=form.querySelector('button[type="submit"]');button.disabled=true;
    try{const result=await api('/api/inventory',{method:'POST',body:JSON.stringify({warehouse_id:Number(state.inventoryWarehouseID),comment,items})});toast(`Инвентаризация ${result.number} проведена`);await showPage('history');}
    catch(error){toast(error.message,true);button.disabled=false;}
    return;
  }
}

async function handleClick(event) {
  const button=event.target.closest('button,a'); if(!button)return;
  if(button.dataset.page){event.preventDefault();closeMobile();await showPage(button.dataset.page);return;}
  const action=button.dataset.action;
  if(!action)return;
  if(action==='logout'){try{await api('/api/logout',{method:'POST',body:'{}'});}catch{}state.user=null;renderLogin();return;}
  if(action==='refresh'){await showPage(state.page);return;}
  if(action==='menu'){document.getElementById('sidebar')?.classList.toggle('open');document.getElementById('mobile-overlay')?.classList.toggle('show');return;}
  if(action==='clear-stock-filter'){state.stockFilters={};await showPage('stocks');return;}
  if(action==='clear-material-filter'){state.materialQuery='';await showPage('materials');return;}
  if(action==='new-material'){if(!state.units.length){const [groups,units]=await Promise.all([api('/api/groups'),api('/api/units')]);state.groups=groups;state.units=units;}materialModal();return;}
  if(action==='edit-material'){const material=state.materials.find(x=>String(x.id)===button.dataset.id);if(material)materialModal(material);return;}
  if(action==='new-department'){departmentModal();return;}
  if(action==='new-warehouse'){warehouseModal();return;}
  if(action==='new-group'){groupModal();return;}
  if(action==='new-unit'){unitModal();return;}
  if(action==='change-password'){
    openModal('Смена пароля', `<div class=\"form-grid\"><div class=\"field wide\"><label>Текущий пароль</label><input name=\"current_password\" type=\"password\" required autocomplete=\"current-password\"></div><div class=\"field wide\"><label>Новый пароль (не менее 12 символов)</label><input name=\"new_password\" type=\"password\" minlength=\"12\" required autocomplete=\"new-password\"></div><div class=\"field wide\"><label>Подтвердите новый пароль</label><input name=\"confirm_password\" type=\"password\" minlength=\"12\" required autocomplete=\"new-password\"></div></div>`, async form=>{const d=qs(form);if(d.new_password!==d.confirm_password)throw new Error('Новые пароли не совпадают');await api('/api/account/password',{method:'POST',body:JSON.stringify({current_password:d.current_password,new_password:d.new_password})});closeModal();toast('Пароль изменён');},'Сменить пароль');
    return;
  }
  if(action==='add-move-row'){
    const list=document.getElementById('move-items');if(!list)return;const options=state.materials.map(m=>`<option value="${m.id}">${esc(m.sku)} — ${esc(m.name)} (${esc(m.unit_short_name)})</option>`).join('');list.insertAdjacentHTML('beforeend',movementRow(options));document.getElementById('move-count').textContent=list.children.length;return;
  }
  if(action==='remove-move-row'){const row=button.closest('.operation-row');const list=document.getElementById('move-items');if(row&&list.children.length>1)row.remove();document.getElementById('move-count').textContent=list?.children.length||0;return;}
  if(action==='close-modal'){closeModal();return;}
  if(action==='backdrop-close' && event.target.classList.contains('modal-backdrop')){closeModal();return;}
}
function closeMobile(){document.getElementById('sidebar')?.classList.remove('open');document.getElementById('mobile-overlay')?.classList.remove('show');}

root.addEventListener('click', handleClick);
root.addEventListener('submit', handleSubmit);
root.addEventListener('click', event=>{if(event.target.id==='mobile-overlay')closeMobile();});
document.addEventListener('keydown',event=>{if(event.key==='Escape')closeModal();});
init();
