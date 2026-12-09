"use strict";

const byId = id => document.getElementById(id);
const form = byId("schedule");
const directory = byId("dir");
const statusMessage = byId("status");
const progress = byId("progress");
const auth = { "X-PravScheduler-Token": document.querySelector('meta[name="pravscheduler-token"]').content };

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
  while (true) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += value;
    const lines = buffer.split("\n");
    buffer = lines.pop();
    for (const line of lines) {
      const event = JSON.parse(line);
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
