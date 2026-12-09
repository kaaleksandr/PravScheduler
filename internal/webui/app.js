"use strict";

const byId = id => document.getElementById(id);
const form = byId("schedule");
const settings = byId("settings");
const directory = byId("dir");
const statusMessage = byId("status");
const progress = byId("progress");
const auth = { "X-PravScheduler-Token": document.querySelector('meta[name="pravscheduler-token"]').content };

const monthInputs = Array.from(form.querySelectorAll('input[name="month"]'));
const toggleMonths = byId("toggle-months");
function updateMonthToggle() {
  toggleMonths.textContent = monthInputs.every(input => input.checked) ? "Снять выбор" : "Выбрать все";
}
toggleMonths.addEventListener("click", () => {
  const select = !monthInputs.every(input => input.checked);
  monthInputs.forEach(input => { input.checked = select; });
  updateMonthToggle();
});
monthInputs.forEach(input => input.addEventListener("change", updateMonthToggle));
updateMonthToggle();

// A short example from the parish calendar for 1–7 January 2026.
const sampleRows = [
  ["1 янв", "четверг", "Мученик Вонифатий", "Седмица 30-я по Пятидесятнице. Глас 4-й."],
  ["2 янв", "пятница", "Праведный Иоанн Кронштадтский", "Предпразднство Рождества Христова."],
  ["3 янв", "суббота", "Святитель Пётр, митрополит Московский", "Суббота перед Рождеством Христовым."],
  ["4 янв", "воскресенье", "Великомученица Анастасия Узорешительница", "Неделя святых отец. Глас 5-й."],
  ["5 янв", "понедельник", "Десять мучеников Критских", "Седмица 31-я по Пятидесятнице. Глас 5-й."],
  ["6 янв", "вторник", "Преподобномученица Евгения", "Навечерие Рождества Христова."],
  ["7 янв", "среда", "Рождество Христово", "Седмица 31-я по Пятидесятнице. Глас 5-й."]
];

const generated = new Map();
const generatingMonths = new Set();
const documentSelect = byId("document-select");
const editButton = byId("edit-document");
const saveButton = byId("save-document");
const cancelEdit = byId("cancel-edit");
const paperRows = byId("paper-rows");
const paperHeaders = byId("paper-headers");
const addFirstRow = byId("add-first-row");
const addFirstColumn = byId("add-first-column");
const currentDocument = () => generated.get(documentSelect.value);
let savingDocument;

function sameValues(a, b) {
  return a.length === b.length && a.every((value, i) => value === b[i]);
}

function updateDraft(doc, columnsChanged = false) {
  const { headers, columnKinds, rows } = doc.draft;
  const saved = doc.table;
  const changed = !sameValues(headers, saved.headers) || !sameValues(columnKinds, saved.columnKinds) ||
    rows.length !== saved.rows.length || rows.some((row, i) =>
      row.highlight !== saved.rows[i].highlight || !sameValues(row.cells, saved.rows[i].cells)
    );
  if (changed !== doc.changed || doc.error || columnsChanged) {
    doc.changed = changed;
    doc.error = "";
    updateControls(doc);
  }
}

function renderValue(container, values, column, doc, label) {
  if (!doc?.draft) {
    container.textContent = values[column];
    return;
  }
  const editor = document.createElement("span");
  editor.className = "cell-editor";
  const field = document.createElement("textarea");
  field.rows = 1;
  field.value = values[column];
  field.readOnly = doc === savingDocument;
  field.setAttribute("aria-label", label);
  // The text sizes the field as it wraps and prints in place of the control.
  const mirror = document.createElement("span");
  mirror.setAttribute("aria-hidden", "true");
  mirror.textContent = field.value;
  const headingId = "column-name-" + column;
  if (container.tagName === "TH") mirror.id = headingId;
  else field.setAttribute("aria-describedby", headingId);
  field.addEventListener("input", () => {
    values[column] = field.value;
    mirror.textContent = field.value;
    updateDraft(doc);
  });
  editor.append(mirror, field);
  container.append(editor);
}

function editRows(doc, index, action) {
  const { headers, rows } = doc.draft;
  if (action === "delete") {
    rows.splice(index, 1);
  } else {
    if (action === "below") index++;
    rows.splice(index, 0, { cells: headers.map(() => ""), highlight: false });
  }
  updateDraft(doc);
  renderTable(doc);
  const targetRow = paperRows.rows[Math.min(index, rows.length - 1)];
  (targetRow?.querySelector("textarea") || addFirstRow).focus();
}

function editColumns(doc, index, action) {
  const { headers, columnKinds, rows } = doc.draft;
  if (action === "delete") {
    headers.splice(index, 1);
    columnKinds.splice(index, 1);
    rows.forEach(row => row.cells.splice(index, 1));
  } else {
    if (action === "right") index++;
    headers.splice(index, 0, "Новый столбец");
    columnKinds.splice(index, 0, "custom");
    rows.forEach(row => row.cells.splice(index, 0, ""));
  }
  updateDraft(doc, true);
  renderTable(doc);
  const header = paperHeaders.cells[Math.min(index, headers.length - 1)]?.querySelector("textarea");
  (header || addFirstColumn).focus();
  if (header && action !== "delete") header.select();
}

function actionSelect(label, description, options, disabled, onSelect) {
  const select = document.createElement("select");
  select.setAttribute("aria-label", description);
  select.title = description;
  const prompt = new Option(label, "", true, true);
  prompt.disabled = true;
  select.append(prompt);
  for (const [value, text] of options) select.add(new Option(text, value));
  select.disabled = disabled;
  select.addEventListener("change", () => onSelect(select.value));
  return select;
}

addFirstRow.addEventListener("click", () => editRows(currentDocument(), 0, "above"));
addFirstColumn.addEventListener("click", () => editColumns(currentDocument(), 0, "left"));

const rowOptions = [["above", "Вставить выше"], ["below", "Вставить ниже"], ["delete", "Удалить строку"]];
const columnOptions = [["left", "Вставить слева"], ["right", "Вставить справа"], ["delete", "Удалить столбец"]];
const columnWidths = { date: 5.5, weekday: 6, saints: 10, week: 10, service: 8, custom: 8 };

function renderTable(doc) {
  const { headers, columnKinds, rows } = doc.draft || doc.table;
  const editing = Boolean(doc.draft);
  const locked = doc === savingDocument;
  const widths = columnKinds.map(kind => columnWidths[kind]);
  const tableWidth = widths.reduce((total, width) => total + width, 0);
  const minWidth = editing || headers.length > 5 ? tableWidth : 0;
  byId("paper").style.setProperty("--table-width", minWidth + "rem");
  const cols = document.createDocumentFragment();
  const headings = document.createDocumentFragment();
  headers.forEach((_, i) => {
    const col = document.createElement("col");
    col.style.width = (100 * widths[i] / tableWidth) + "%";
    cols.append(col);
    const th = document.createElement("th");
    th.scope = "col";
    renderValue(th, headers, i, doc, "Название столбца " + (i + 1));
    if (editing) {
      const actions = actionSelect("Столбец", "Действия со столбцом " + (i + 1), columnOptions, locked, action => editColumns(doc, i, action));
      actions.className = "column-actions";
      th.append(actions);
    }
    headings.append(th);
  });
  byId("paper-columns").replaceChildren(cols);
  paperHeaders.replaceChildren(headings);
  const fragment = document.createDocumentFragment();
  const visibleRows = headers.length ? rows : [];
  for (const [i, { cells, highlight }] of visibleRows.entries()) {
    const row = document.createElement("tr");
    row.classList.toggle("highlight", highlight);
    for (let column = 0; column < cells.length; column++) {
      const cell = row.insertCell();
      cell.className = columnKinds[column] + "-cell";
      renderValue(cell, cells, column, doc, "Столбец " + (column + 1) + ", строка " + (i + 1));
      if (column === 0 && editing) {
        const actions = actionSelect("Строка", "Действия со строкой " + (i + 1), rowOptions, locked, action => editRows(doc, i, action));
        actions.className = "row-actions";
        cell.append(actions);
      }
    }
    fragment.append(row);
  }
  paperRows.replaceChildren(fragment);
  addFirstRow.hidden = !editing || rows.length > 0 || !headers.length;
  addFirstColumn.hidden = !editing || headers.length > 0;
  addFirstRow.disabled = addFirstColumn.disabled = locked;
}
renderTable({ table: {
  headers: ["Дата", "День недели", "Месяцеслов", "Переходящие праздники", "Богослужение"],
  columnKinds: ["date", "weekday", "saints", "week", "service"],
  rows: sampleRows.map((cells, i) => ({ cells: [...cells, ""], highlight: i === 3 || i === 6 }))
} });

function updateControls(updated = currentDocument()) {
  if (!updated) return;
  updated.option.text = updated.label + (updated.changed ? " (черновик)" : "");
  const doc = currentDocument();
  const editing = Boolean(doc.draft);
  editButton.hidden = editing;
  editButton.disabled = !doc.editId || generatingMonths.has(documentSelect.value);
  saveButton.hidden = cancelEdit.hidden = !editing;
  saveButton.disabled = !doc.changed || !doc.draft?.headers.length || Boolean(savingDocument) || settings.disabled;
  cancelEdit.disabled = doc === savingDocument;
  form.querySelector(".generate").disabled = Boolean(savingDocument);
  const state = byId("preview-state");
  state.textContent = doc === savingDocument ? "Сохранение…" : doc.changed ? "Черновик" : editing ? "Редактирование" : "Сохранено";
  state.classList.toggle("ready", !editing);
  const note = byId("preview-note");
  note.dataset.error = String(Boolean(doc.error));
  let message = doc.files.join(" · ");
  if (editing && !doc.draft.headers.length) message = "Добавьте столбец, чтобы сохранить таблицу.";
  if (doc.changed && settings.disabled) message = "Сохранить правки можно после завершения генерации.";
  if (doc.changed && savingDocument && doc !== savingDocument) message = "Дождитесь сохранения расписания «" + savingDocument.label + "».";
  note.textContent = doc.error || message;
}

function showDocument() {
  const doc = currentDocument();
  const { table } = doc;
  byId("paper-title").textContent = table.title;
  byId("paper-month").textContent = table.month.replace(/\.$/, "");
  renderTable(doc);
  updateControls(doc);
  byId("document-toolbar").hidden = false;
  byId("canvas").scrollTo(0, 0);
}

function addDocument(doc, editId, select) {
  const key = doc.year + "-" + doc.month;
  const monthName = monthInputs.find(input => Number(input.value) === doc.month).getAttribute("aria-label");
  doc.label = monthName + " " + doc.year;
  doc.editId = editId;
  doc.option = generated.get(key)?.option || new Option(doc.label, key);
  if (!generated.has(key)) documentSelect.add(doc.option);
  generated.set(key, doc);
  generatingMonths.delete(key);
  if (select && !currentDocument()?.draft) documentSelect.value = key;
  if (documentSelect.value === key) showDocument();
}
documentSelect.addEventListener("change", showDocument);
byId("print").addEventListener("click", () => window.print());

editButton.addEventListener("click", () => {
  const doc = currentDocument();
  doc.draft = structuredClone(doc.table);
  doc.changed = false;
  renderTable(doc);
  updateControls(doc);
  (paperRows.querySelector("textarea") || addFirstRow).focus({ preventScroll: true });
});

function finishEdit(doc) {
  doc.draft = null;
  doc.changed = false;
  doc.error = "";
  updateControls(doc);
  if (doc === currentDocument()) {
    renderTable(doc);
    editButton.focus({ preventScroll: true });
  }
}
cancelEdit.addEventListener("click", () => finishEdit(currentDocument()));
saveButton.addEventListener("click", async () => {
  const doc = currentDocument();
  savingDocument = doc;
  doc.error = "";
  updateControls(doc);
  renderTable(doc);
  try {
    const response = await fetch("/api/preview", {
      method: "POST",
      headers: { ...auth, "Content-Type": "application/json" },
      body: JSON.stringify({ editId: doc.editId, headers: doc.draft.headers, columnKinds: doc.draft.columnKinds, tableRows: doc.draft.rows })
    });
    await checkResponse(response);
    const result = await response.json();
    doc.editId = result.editId;
    doc.table = doc.draft;
    savingDocument = null;
    finishEdit(doc);
  } catch (error) {
    savingDocument = null;
    doc.error = error instanceof TypeError ? "Не удалось связаться с приложением. Повторите сохранение." : error.message;
    updateControls(doc);
    if (doc === currentDocument()) {
      renderTable(doc);
    }
  }
});

window.addEventListener("beforeunload", event => {
  if (Array.from(generated.values()).some(doc => doc.changed)) {
    event.preventDefault();
    event.returnValue = true;
  }
});

const viewer = byId("viewer");
const expand = byId("expand");
function setExpanded(expanded) {
  const label = expanded ? "Свернуть предпросмотр" : "Развернуть предпросмотр";
  expand.setAttribute("aria-label", label);
  expand.title = label;
  expand.querySelector("use").setAttribute("href", expanded ? "#i-close" : "#i-expand");
}
expand.addEventListener("click", () => {
  if (viewer.open) {
    viewer.close();
    return;
  }
  viewer.append(byId("preview"));
  setExpanded(true);
  viewer.showModal();
  expand.focus();
});
viewer.addEventListener("close", () => {
  byId("preview-slot").append(byId("preview"));
  setExpanded(false);
  expand.focus();
});
byId("help").addEventListener("click", () => byId("guide").showModal());
byId("close-help").addEventListener("click", () => byId("guide").close());

function showStatus(message, failed = false) {
  statusMessage.textContent = message;
  statusMessage.dataset.error = String(failed);
}

async function checkResponse(response) {
  if (!response.ok) throw new Error((await response.text()).trim() || "Ошибка сервера.");
}

async function readProgress(response) {
  const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
  let buffer = "";
  let finished = false;
  let firstDocument = true;
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += value;
    const lines = buffer.split("\n");
    buffer = lines.pop();
    for (const line of lines) {
      const event = JSON.parse(line);
      if (event.document) {
        addDocument(event.document, event.editId, firstDocument);
        firstDocument = false;
      }
      if (event.message) showStatus(event.message, event.failed);
      if (event.percent < 0) progress.removeAttribute("value");
      else progress.value = event.percent;
      progress.hidden = Boolean(event.done);
      finished = Boolean(event.done);
    }
  }
  if (!finished) throw new Error("Связь с приложением прервалась до завершения.");
}

form.addEventListener("submit", async event => {
  event.preventDefault();
  if (settings.disabled || savingDocument) return;
  const data = new URLSearchParams(new FormData(form));
  if (!data.has("month")) {
    showStatus("Выберите хотя бы один месяц.", true);
    form.querySelector('input[name="month"]').focus();
    return;
  }
  if (!data.has("format")) {
    showStatus("Выберите хотя бы один формат сохранения.", true);
    form.querySelector('input[name="format"]').focus();
    return;
  }
  const months = data.getAll("month").map(month => data.get("year") + "-" + month);
  const openEditors = months.map(key => generated.get(key)).filter(doc => doc?.draft);
  const unsaved = openEditors.find(doc => doc.changed);
  if (unsaved) {
    showStatus("Сохраните или отмените правки в расписании «" + unsaved.label + "», затем создайте его заново.", true);
    documentSelect.value = unsaved.option.value;
    showDocument();
    return;
  }
  openEditors.forEach(finishEdit);
  months.forEach(key => generatingMonths.add(key));
  settings.disabled = true;
  updateControls();
  progress.hidden = false;
  progress.removeAttribute("value");
  showStatus("Начинаем создание расписания…");
  try {
    const response = await fetch(form.action, { method: "POST", headers: auth, body: data });
    await checkResponse(response);
    await readProgress(response);
  } catch (error) {
    showStatus(error.message, true);
  } finally {
    generatingMonths.clear();
    progress.hidden = true;
    settings.disabled = false;
    updateControls();
  }
});

const picker = byId("picker");
const folderStatus = byId("folder-status");
const folders = byId("folders");
const up = byId("up");
const choose = byId("choose");
let openedFolder;
let requestNumber = 0;

async function openFolder(path) {
  const request = ++requestNumber;
  choose.disabled = true;
  up.disabled = true;
  folders.replaceChildren();
  byId("location").textContent = path;
  folderStatus.textContent = "Загружаем папки…";
  folderStatus.dataset.error = "false";
  try {
    const response = await fetch("/api/folders?" + new URLSearchParams({ path }), { headers: auth });
    await checkResponse(response);
    const result = await response.json();
    if (request !== requestNumber) return;
    openedFolder = result;
    byId("location").textContent = result.path;
    folderStatus.textContent = result.folders.length ? "" : "Вложенных папок нет.";
    for (const folder of result.folders) {
      const entry = document.createElement("li");
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = folder.name;
      button.addEventListener("click", () => openFolder(folder.path));
      entry.appendChild(button);
      folders.appendChild(entry);
    }
    up.disabled = result.parent === result.path;
    choose.disabled = false;
  } catch (error) {
    if (request !== requestNumber) return;
    folderStatus.textContent = error.message;
    folderStatus.dataset.error = "true";
  }
}

byId("browse").addEventListener("click", () => {
  picker.showModal();
  openFolder(directory.value);
});
up.addEventListener("click", () => openFolder(openedFolder.parent));
choose.addEventListener("click", () => {
  directory.value = openedFolder.path;
  picker.close();
});
byId("cancel").addEventListener("click", () => picker.close());
