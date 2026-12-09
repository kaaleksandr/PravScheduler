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
const currentDocument = () => generated.get(documentSelect.value);
let savingDocument;

function renderValue(container, original, doc, row, column) {
  if (!doc?.draft) {
    container.textContent = original;
    return;
  }
  const editor = document.createElement("span");
  editor.className = "cell-editor";
  const field = document.createElement("textarea");
  field.rows = 1;
  field.value = doc.draft[row][column];
  field.readOnly = doc === savingDocument;
  field.setAttribute("aria-label", doc.table.headers[column] + ", " + doc.table.rows[row].cells[0]);
  // The text sizes the field as it wraps and prints in place of the control.
  const mirror = document.createElement("span");
  mirror.setAttribute("aria-hidden", "true");
  mirror.textContent = field.value;
  field.addEventListener("input", () => {
    doc.draft[row][column] = field.value;
    mirror.textContent = field.value;
    const changed = doc.draft.some((values, i) => values.some((value, j) => value !== doc.table.rows[i].cells[j]));
    if (changed !== doc.changed || doc.error) {
      doc.changed = changed;
      doc.error = "";
      updateControls(doc);
    }
  });
  editor.append(mirror, field);
  container.append(editor);
}

function renderRows(rows, doc) {
  const fragment = document.createDocumentFragment();
  for (const [i, { cells, highlight }] of rows.entries()) {
    const row = document.createElement("tr");
    row.classList.toggle("highlight", highlight);
    const dateCell = row.insertCell();
    dateCell.className = "date-cell";
    const number = document.createElement("strong");
    renderValue(number, cells[0], doc, i, 0);
    const day = document.createElement("small");
    renderValue(day, cells[1], doc, i, 1);
    dateCell.append(number, day);
    for (let column = 2; column < cells.length; column++) {
      const cell = row.insertCell();
      renderValue(cell, cells[column], doc, i, column);
    }
    fragment.append(row);
  }
  byId("paper-rows").replaceChildren(fragment);
}
renderRows(sampleRows.map((cells, i) => ({ cells: [...cells, ""], highlight: i === 3 || i === 6 })));

function updateControls(updated = currentDocument()) {
  if (!updated) return;
  updated.option.text = updated.label + (updated.changed ? " (черновик)" : "");
  const doc = currentDocument();
  const editing = Boolean(doc.draft);
  editButton.hidden = editing;
  editButton.disabled = !doc.editId || generatingMonths.has(documentSelect.value);
  saveButton.hidden = cancelEdit.hidden = !editing;
  saveButton.disabled = !doc.changed || Boolean(savingDocument) || settings.disabled;
  cancelEdit.disabled = doc === savingDocument;
  form.querySelector(".generate").disabled = Boolean(savingDocument);
  const state = byId("preview-state");
  state.textContent = doc === savingDocument ? "Сохранение…" : doc.changed ? "Черновик" : editing ? "Редактирование" : "Сохранено";
  state.classList.toggle("ready", !editing);
  const note = byId("preview-note");
  note.dataset.error = String(Boolean(doc.error));
  let message = doc.files.join(" · ");
  if (doc.changed && settings.disabled) message = "Сохранить правки можно после завершения генерации.";
  if (doc.changed && savingDocument && doc !== savingDocument) message = "Дождитесь сохранения расписания «" + savingDocument.label + "».";
  note.textContent = doc.error || message;
}

function showDocument() {
  const doc = currentDocument();
  const { table } = doc;
  byId("paper-title").textContent = table.title;
  byId("paper-month").textContent = table.month.replace(/\.$/, "");
  const headings = byId("paper-headers").cells;
  [0, 2, 3, 4].forEach((column, i) => { headings[i].textContent = table.headers[column]; });
  renderRows(table.rows, doc);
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
  doc.draft = doc.table.rows.map(row => [...row.cells]);
  doc.changed = false;
  renderRows(doc.table.rows, doc);
  updateControls(doc);
  byId("paper-rows").querySelector("textarea")?.focus({ preventScroll: true });
});

function finishEdit(doc) {
  doc.draft = null;
  doc.changed = false;
  doc.error = "";
  updateControls(doc);
  if (doc === currentDocument()) {
    renderRows(doc.table.rows);
    editButton.focus({ preventScroll: true });
  }
}
cancelEdit.addEventListener("click", () => finishEdit(currentDocument()));
saveButton.addEventListener("click", async () => {
  const doc = currentDocument();
  savingDocument = doc;
  doc.error = "";
  updateControls(doc);
  byId("paper-rows").querySelectorAll("textarea").forEach(field => { field.readOnly = true; });
  try {
    const response = await fetch("/api/preview", {
      method: "POST",
      headers: { ...auth, "Content-Type": "application/json" },
      body: JSON.stringify({ editId: doc.editId, rows: doc.draft })
    });
    await checkResponse(response);
    const result = await response.json();
    doc.editId = result.editId;
    doc.table.rows.forEach((row, i) => { row.cells = doc.draft[i]; });
    savingDocument = null;
    finishEdit(doc);
  } catch (error) {
    savingDocument = null;
    doc.error = error instanceof TypeError ? "Не удалось связаться с приложением. Повторите сохранение." : error.message;
    updateControls(doc);
    if (doc === currentDocument()) {
      byId("paper-rows").querySelectorAll("textarea").forEach(field => { field.readOnly = false; });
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
