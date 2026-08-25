const $ = (id) => document.getElementById(id);

async function jsonRequest(url, options = {}) {
  const response = await fetch(url, { headers: { "Content-Type": "application/json" }, ...options });
  const body = await response.json();
  if (!response.ok) throw new Error(body.error || `请求失败（${response.status}）`);
  return body;
}

async function loadHealth() {
  try {
    const body = await jsonRequest("/api/health");
    $("health").textContent = `服务正常 · ${body.batches} 个批次`;
    $("health").classList.add("ok");
  } catch (error) {
    $("health").textContent = error.message;
    $("health").classList.add("error");
  }
}

async function loadBatches() {
  const target = $("batches");
  try {
    const body = await jsonRequest("/api/batches");
    if (!body.items.length) {
      target.className = "empty";
      target.textContent = "还没有批次，请先创建一个。";
      return;
    }
    target.className = "records";
    target.innerHTML = body.items.map((batch) =>
      `<div class="record"><strong>${batch.code}</strong><span>${batch.title}</span><em>${batch.state}</em></div>`
    ).join("");
  } catch (error) {
    target.className = "empty error";
    target.textContent = error.message;
  }
}

$("batch-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = new FormData(event.target);
  const payload = Object.fromEntries(form.entries());
  try {
    const batch = await jsonRequest("/api/batches", { method: "POST", body: JSON.stringify(payload) });
    $("batch-result").textContent = `已创建 ${batch.code}，状态为 ${batch.state}。`;
    await Promise.all([loadHealth(), loadBatches()]);
  } catch (error) {
    $("batch-result").textContent = error.message;
    $("batch-result").className = "hint error";
  }
});

$("refresh").addEventListener("click", () => Promise.all([loadHealth(), loadBatches()]));
loadHealth();
loadBatches();
