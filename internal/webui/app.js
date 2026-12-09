"use strict";

const byId = id => document.getElementById(id);
const form = byId("schedule");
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

function renderRows(rows) {
  const fragment = document.createDocumentFragment();
  for (const { cells, highlight } of rows) {
    const row = document.createElement("tr");
    row.classList.toggle("highlight", highlight);
    const [date, weekday, ...entries] = cells;
    const dateCell = row.insertCell();
    dateCell.className = "date-cell";
    const number = document.createElement("strong");
    number.textContent = date;
    const day = document.createElement("small");
    day.textContent = weekday;
    dateCell.append(number, day);
    for (const entry of entries) {
      const cell = row.insertCell();
      cell.textContent = entry;
      cell.classList.toggle("empty", !entry);
    }
    fragment.append(row);
  }
  byId("paper-rows").replaceChildren(fragment);
}
renderRows(sampleRows.map((cells, i) => ({ cells: [...cells, ""], highlight: i === 3 || i === 6 })));

const generated = new Map();
const documentSelect = byId("document-select");

function showDocument() {
  const { table, files } = generated.get(documentSelect.value);
  byId("paper-title").textContent = table.title;
  byId("paper-month").textContent = table.month.replace(/\.$/, "");
  const headings = byId("paper-headers").cells;
  [0, 2, 3, 4].forEach((column, i) => { headings[i].textContent = table.headers[column]; });
  renderRows(table.rows);
  const state = byId("preview-state");
  state.textContent = "Сохранено";
  state.classList.add("ready");
  byId("preview-note").textContent = files.join(" · ");
  byId("document-toolbar").hidden = false;
  byId("canvas").scrollTo(0, 0);
}

function addDocument(doc, select) {
  const key = doc.year + "-" + doc.month;
  if (!generated.has(key)) {
    const monthName = monthInputs.find(input => Number(input.value) === doc.month).getAttribute("aria-label");
    documentSelect.add(new Option(monthName + " " + doc.year, key));
  }
  generated.set(key, doc);
  if (select) documentSelect.value = key;
  if (documentSelect.value === key) showDocument();
}
documentSelect.addEventListener("change", showDocument);
byId("print").addEventListener("click", () => window.print());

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
        addDocument(event.document, firstDocument);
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
  const settings = byId("settings");
  if (settings.disabled) return;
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
  settings.disabled = true;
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
    progress.hidden = true;
    settings.disabled = false;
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
