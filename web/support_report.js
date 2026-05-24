(function () {
  const MAX_ENTRIES = 400;
  const MAX_BODY = 65536;
  const entries = [];
  const pageStarted = Date.now();
  const pageID = "page_" + pageStarted;

  function redactText(text) {
    if (!text || typeof text !== "string") return text;
    return text
      .replace(/("password"|"new_password"|"current_password"|"pass"|"token"|"secret_key")\s*:\s*"[^"]*"/gi, '$1:"***"')
      .replace(/(Authorization:\s*Bearer\s+)\S+/gi, "$1***")
      .replace(/(Cookie:\s*)[^\r\n]*/gi, "$1***");
  }

  function headersToHar(headers) {
    const out = [];
    if (!headers) return out;
    if (headers instanceof Headers) {
      headers.forEach((value, name) => out.push({ name, value: redactText(String(value)) }));
      return out;
    }
    if (Array.isArray(headers)) {
      headers.forEach((row) => {
        if (Array.isArray(row) && row.length >= 2) out.push({ name: String(row[0]), value: redactText(String(row[1])) });
      });
      return out;
    }
    if (typeof headers === "object") {
      Object.keys(headers).forEach((name) => out.push({ name, value: redactText(String(headers[name])) }));
    }
    return out;
  }

  function parseQuery(url) {
    try {
      const u = new URL(url, window.location.origin);
      return [...u.searchParams.entries()].map(([name, value]) => ({ name, value }));
    } catch {
      return [];
    }
  }

  function requestBodyText(init, input) {
    const body = init?.body;
    if (body == null) return "";
    if (typeof body === "string") return redactText(body.slice(0, MAX_BODY));
    if (body instanceof URLSearchParams) return redactText(body.toString().slice(0, MAX_BODY));
    try {
      if (typeof input === "object" && input && "body" in input && typeof input.body === "string") {
        return redactText(input.body.slice(0, MAX_BODY));
      }
    } catch (_) {}
    return "";
  }

  function pushEntry(entry) {
    entries.push(entry);
    if (entries.length > MAX_ENTRIES) entries.shift();
  }

  function recordFetch(url, init, response, started, ended, reqBody, resBody, failed) {
    const method = (init?.method || "GET").toUpperCase();
    const status = failed ? 0 : response.status;
    const statusText = failed ? "Failed" : response.statusText || "";
    pushEntry({
      startedDateTime: new Date(started).toISOString(),
      time: Math.max(0, ended - started),
      request: {
        method,
        url,
        httpVersion: "HTTP/1.1",
        headers: headersToHar(init?.headers),
        queryString: parseQuery(url),
        bodySize: reqBody ? reqBody.length : 0,
        postData: reqBody ? { mimeType: "application/json", text: reqBody } : undefined,
      },
      response: {
        status,
        statusText,
        httpVersion: "HTTP/1.1",
        headers: response ? headersToHar(response.headers) : [],
        content: {
          size: resBody ? resBody.length : 0,
          mimeType: response?.headers?.get?.("content-type") || "",
          text: resBody || "",
        },
        bodySize: resBody ? resBody.length : 0,
        redirectURL: "",
      },
      cache: {},
      timings: { blocked: 0, dns: 0, connect: 0, send: 0, wait: Math.max(0, ended - started), receive: 0, ssl: 0 },
    });
  }

  const nativeFetch = window.fetch.bind(window);
  window.fetch = async function fetchWithHar(input, init) {
    const started = performance.now();
    const reqInit = init || {};
    let url = typeof input === "string" ? input : input?.url || String(input);
    try {
      url = new URL(url, window.location.origin).href;
    } catch (_) {}
    const reqBody = requestBodyText(reqInit, input);
    try {
      const response = await nativeFetch(input, init);
      let resBody = "";
      try {
        const clone = response.clone();
        const ct = clone.headers.get("content-type") || "";
        if (ct.includes("json") || ct.includes("text") || ct.includes("javascript")) {
          resBody = redactText((await clone.text()).slice(0, MAX_BODY));
        }
      } catch (_) {}
      recordFetch(url, reqInit, response, started, performance.now(), reqBody, resBody, false);
      return response;
    } catch (error) {
      recordFetch(url, reqInit, null, started, performance.now(), reqBody, "", true);
      throw error;
    }
  };

  function buildHar() {
    return {
      log: {
        version: "1.2",
        creator: { name: "Installment Go", version: "1" },
        pages: [
          {
            startedDateTime: new Date(pageStarted).toISOString(),
            id: pageID,
            title: document.title,
            pageTimings: { onContentLoad: -1, onLoad: -1 },
          },
        ],
        entries,
      },
    };
  }

  function $(id) {
    return document.getElementById(id);
  }

  function authHeaders() {
    const headers = {};
    try {
      const token = localStorage.getItem("installment_token");
      if (token) headers.Authorization = "Bearer " + token;
    } catch (_) {}
    return headers;
  }

  function openModal() {
    const modal = $("supportReportModal");
    if (!modal) return;
    modal.classList.remove("hidden");
    $("supportReportMessage")?.focus();
    const preview = $("supportReportAttachPreview");
    if (preview) preview.innerHTML = "";
    const input = $("supportReportAttachment");
    if (input) input.value = "";
  }

  function closeModal() {
    $("supportReportModal")?.classList.add("hidden");
    $("supportReportForm")?.reset();
    $("supportReportStatus")?.classList.add("hidden");
  }

  function showStatus(text, kind) {
    const el = $("supportReportStatus");
    if (!el) return;
    el.textContent = text;
    el.className = "support-report-status " + (kind || "");
    el.classList.remove("hidden");
  }

  function renderAttachmentPreview(file) {
    const preview = $("supportReportAttachPreview");
    if (!preview || !file) {
      if (preview) preview.innerHTML = "";
      return;
    }
    const url = URL.createObjectURL(file);
    const isVideo = (file.type || "").startsWith("video/");
    preview.innerHTML = isVideo
      ? `<video src="${url}" controls playsinline class="support-report-preview-media"></video>`
      : `<img src="${url}" alt="Предпросмотр" class="support-report-preview-media" />`;
  }

  async function submitReport(event) {
    event.preventDefault();
    const message = ($("supportReportMessage")?.value || "").trim();
    const file = $("supportReportAttachment")?.files?.[0];
    if (!message) {
      showStatus("Опишите, что пошло не так", "danger");
      return;
    }
    if (!file) {
      showStatus("Прикрепите скриншот или короткое видео ошибки", "danger");
      return;
    }
    const allowed = (file.type || "").startsWith("image/") || (file.type || "").startsWith("video/");
    if (!allowed) {
      showStatus("Можно прикрепить только изображение или видео", "danger");
      return;
    }
    const btn = $("supportReportSubmitBtn");
    if (btn) btn.disabled = true;
    showStatus("Отправляем отчёт с HAR-файлом…", "neutral");
    try {
      const fd = new FormData();
      fd.append("message", message);
      fd.append("page_url", window.location.href);
      fd.append("app_page", window.location.hash.replace(/^#/, "") || "");
      const harBlob = new Blob([JSON.stringify(buildHar(), null, 2)], { type: "application/json" });
      fd.append("har", harBlob, "session.har");
      fd.append("attachment", file, file.name);
      const response = await nativeFetch("/api/public/support/report", {
        method: "POST",
        body: fd,
        credentials: "same-origin",
        headers: authHeaders(),
      });
      const text = await response.text();
      let data = null;
      try {
        data = text ? JSON.parse(text) : null;
      } catch (_) {}
      if (!response.ok) {
        throw new Error(data?.error || data?.message || `HTTP ${response.status}`);
      }
      showStatus(data?.message || "Спасибо! Отчёт отправлен.", "success");
      setTimeout(closeModal, 1800);
    } catch (error) {
      showStatus(error?.message || "Ошибка отправки", "danger");
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  function initSupportReport() {
    $("supportReportBtn")?.addEventListener("click", openModal);
    $("supportReportCloseBtn")?.addEventListener("click", closeModal);
    $("supportReportModal")?.addEventListener("click", (event) => {
      if (event.target?.id === "supportReportModal") closeModal();
    });
    $("supportReportForm")?.addEventListener("submit", submitReport);
    $("supportReportAttachment")?.addEventListener("change", (event) => {
      renderAttachmentPreview(event.target?.files?.[0]);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !$("supportReportModal")?.classList.contains("hidden")) closeModal();
    });
  }

  window.installmentHarCapture = { buildHar };
  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", initSupportReport);
  } else {
    initSupportReport();
  }
})();
