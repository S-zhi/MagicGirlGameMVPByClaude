// 魔女审判 · 前端交互。纯 vanilla，与 FastAPI 同源，直接 fetch /api/*
const $ = (id) => document.getElementById(id);
const REDUCE = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
const wait = (ms) => new Promise((r) => setTimeout(r, REDUCE ? 0 : ms));

const api = (path, opts) =>
  fetch(path, opts).then(async (r) => {
    const data = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(data.detail || `HTTP ${r.status}`);
    return data;
  });

const S = { sid: null, roundNum: 1, totalRounds: 5, turnsPerRound: 5, turnsLeft: 5, aiName: "对手", busy: false };

// ── 程序生成的几何封印（角色立绘的占位） ──────────────────
function sealSVG(glyph) {
  let ticks = "";
  for (let i = 0; i < 24; i++) {
    const a = (i * 15 * Math.PI) / 180;
    const r1 = 40, r2 = i % 2 ? 43 : 46;
    ticks += `<line x1="${(50 + r1 * Math.cos(a)).toFixed(1)}" y1="${(50 + r1 * Math.sin(a)).toFixed(1)}" x2="${(50 + r2 * Math.cos(a)).toFixed(1)}" y2="${(50 + r2 * Math.sin(a)).toFixed(1)}"/>`;
  }
  return `<svg viewBox="0 0 100 100" fill="none" stroke="currentColor" stroke-width="1">
    <circle cx="50" cy="50" r="47" stroke-opacity=".45"/>
    <g class="ring-spin" stroke-opacity=".8">${ticks}<circle cx="50" cy="50" r="37" stroke-dasharray="2 5" stroke-opacity=".5"/></g>
    <circle cx="50" cy="50" r="29" stroke-opacity=".65"/>
    <text class="glyph" x="50" y="51" text-anchor="middle" dominant-baseline="central" stroke="none" font-size="30">${glyph}</text>
  </svg>`;
}

// ── 开场 ──────────────────────────────────────────────────
async function boot() {
  $("start-seal").innerHTML = sealSVG("审");
  $("end-seal").innerHTML = sealSVG("终");
  try {
    const h = await api("/api/health");
    $("mock-hint").textContent = h.mock_mode
      ? "演武模式：尚未接入模型，对手以启发式策略应战，可直接体验完整审判。"
      : `已唤醒模型：${h.model}`;
  } catch (_) {}
  await refreshAuth();
}

// ── 登录（仅支持 GitHub OAuth）────────────────────────────
async function refreshAuth() {
  let me = { oauth_enabled: false, logged_in: false, user: null };
  try { me = await api("/api/auth/me"); } catch (_) {}

  const needLogin = me.oauth_enabled && !me.logged_in;
  $("btn-login").classList.toggle("hidden", !needLogin);
  $("btn-start").classList.toggle("hidden", needLogin);
  $("user-bar").classList.toggle("hidden", !me.logged_in);
  if (me.logged_in) {
    $("user-avatar").src = me.user.avatar_url;
    $("user-name").textContent = me.user.name || me.user.login;
  }
}
$("btn-logout").onclick = async () => {
  try { await api("/api/auth/logout", { method: "POST" }); } catch (_) {}
  refreshAuth();
};
$("btn-start").onclick = startGame;
$("btn-again").onclick = startGame;

async function startGame() {
  let g;
  try { g = await api("/api/game/new", { method: "POST" }); }
  catch (e) { return toast("开庭失败：" + e.message); }

  S.sid = g.session_id;
  S.totalRounds = g.total_rounds;
  S.turnsPerRound = g.rules.dialogue_turns_per_round;
  S.roundNum = g.round_index + 1;
  S.turnsLeft = g.dialogue_turns_left;
  S.aiName = g.opponent.name;

  $("intro").textContent = g.intro;
  renderCreed(g.rules.payoff);

  $("sigil").innerHTML = sealSVG(g.opponent.name.slice(0, 1));
  $("op-arche").textContent = g.opponent.archetype;
  $("op-name").textContent = g.opponent.name;
  $("op-title").textContent = `「${g.opponent.title}」`;
  $("op-blurb").textContent = g.opponent.blurb;
  $("ai-name-s").textContent = g.opponent.name;
  $("flip-ai-name").textContent = g.opponent.name;
  $("round-total").textContent = S.totalRounds;
  $("score-me").textContent = "0";
  $("score-ai").textContent = "0";

  swap("game");
  newRoundUI();
}

function renderCreed(payoff) {
  // 三条判例按结果差异化呈现：互守=吉、互背=空、相异=对裂
  const tone = { "双方都红（守护）": "good", "双方都蓝（背叛）": "null", "一红一蓝": "split" };
  $("rules").innerHTML = Object.entries(payoff)
    .map(([k, v]) => `<div class="creed-cell ${tone[k] || ""}"><div class="cc-k">${k}</div><div class="cc-v">${v}</div></div>`)
    .join("");
}

// ── 每庭重置 ──────────────────────────────────────────────
function newRoundUI() {
  S.busy = false;
  $("round-num").textContent = S.roundNum;
  $("turns-left").textContent = S.turnsLeft;
  $("chat").innerHTML = "";
  sysMsg(`第 ${S.roundNum} 庭 · 亮牌前可与 ${S.aiName} 陈词 ${S.turnsLeft} 言`);
  $("reveal").classList.add("hidden");
  document.querySelectorAll(".trial-card").forEach((c) => {
    c.disabled = false;
    c.classList.remove("chosen", "dim");
  });
  setChatEnabled(S.turnsLeft > 0);
}

// ── 陈词 ──────────────────────────────────────────────────
$("btn-send").onclick = sendChat;
$("chat-input").addEventListener("keydown", (e) => { if (e.key === "Enter") sendChat(); });

async function sendChat() {
  const input = $("chat-input");
  const msg = input.value.trim();
  if (!msg || S.turnsLeft <= 0 || S.busy) return;
  input.value = "";
  S.busy = true;
  setChatEnabled(false);
  bubble("player", msg);
  const typing = typingBubble();
  try {
    const r = await api(`/api/game/${S.sid}/chat`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ message: msg }),
    });
    typing.remove();
    bubble("ai", r.reply);
    S.turnsLeft = r.dialogue_turns_left;
    $("turns-left").textContent = S.turnsLeft;
  } catch (e) {
    typing.remove();
    toast("陈词未达：" + e.message);
  }
  S.busy = false;
  setChatEnabled(S.turnsLeft > 0);
  if (S.turnsLeft <= 0) sysMsg("言尽于此，请亮牌。");
}

// ── 亮牌 ──────────────────────────────────────────────────
document.querySelectorAll(".trial-card").forEach((c) => {
  c.onclick = () => choose(c.dataset.choice);
});

async function choose(choice) {
  if (S.busy) return;
  S.busy = true;
  document.querySelectorAll(".trial-card").forEach((c) => {
    c.disabled = true;
    c.classList.toggle("chosen", c.dataset.choice === choice);
    c.classList.toggle("dim", c.dataset.choice !== choice);
  });
  setChatEnabled(false);
  try {
    const r = await api(`/api/game/${S.sid}/choose`, {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ choice }),
    });
    await runReveal(r);
  } catch (e) {
    toast("亮牌失败：" + e.message);
    document.querySelectorAll(".trial-card").forEach((c) => { c.disabled = false; c.classList.remove("chosen", "dim"); });
    S.busy = false;
  }
}

// 揭晓序列：翻牌 → 计分 → 对白
async function runReveal(r) {
  setFront("front-me", r.player_choice);
  setFront("front-ai", r.ai_choice);
  $("flip-me").classList.remove("flipped");
  $("flip-ai").classList.remove("flipped");
  $("delta-me").className = "flip-delta";
  $("delta-ai").className = "flip-delta";
  $("ai-line").classList.remove("show");
  $("ai-line").textContent = "";
  $("reveal").classList.remove("hidden");

  await wait(300);
  $("flip-me").classList.add("flipped");
  await wait(380);
  $("flip-ai").classList.add("flipped");
  await wait(720);
  showDelta("delta-me", r.player_delta);
  showDelta("delta-ai", r.ai_delta);
  animateScore("score-me", r.player_total);
  animateScore("score-ai", r.ai_total);
  await wait(360);
  if (r.ai_line) {
    $("ai-line").textContent = `${S.aiName}：「${r.ai_line}」`;
    $("ai-line").classList.add("show");
  }

  if (r.finished) {
    $("btn-next").textContent = "宣读判决";
    $("btn-next").onclick = () => { $("summary").textContent = r.summary; swap("end"); };
  } else {
    $("btn-next").textContent = "进入下一庭";
    $("btn-next").onclick = () => { S.roundNum = r.next_round_index + 1; S.turnsLeft = r.dialogue_turns_left; newRoundUI(); };
  }
}

function setFront(id, choice) {
  const el = $(id);
  el.className = "flip-face front " + choice;
  el.textContent = choice === "red" ? "红" : "蓝";
}
function showDelta(id, n) {
  const el = $(id);
  el.textContent = (n >= 0 ? "+" : "") + n;
  el.className = "flip-delta show " + (n >= 0 ? "plus" : "minus");
}
function animateScore(id, target) {
  const el = $(id);
  const from = parseInt(el.textContent, 10) || 0;
  if (REDUCE || from === target) { el.textContent = target; return; }
  const steps = Math.min(Math.abs(target - from), 14);
  let i = 0;
  const t = setInterval(() => {
    i++;
    el.textContent = Math.round(from + (target - from) * (i / steps));
    if (i >= steps) { el.textContent = target; clearInterval(t); }
  }, 32);
}

// ── 小工具 ────────────────────────────────────────────────
function swap(id) { ["start", "game", "end"].forEach((s) => $(s).classList.toggle("hidden", s !== id)); }

function bubble(who, text) {
  const d = document.createElement("div");
  d.className = `bubble ${who}`;
  d.textContent = text;
  $("chat").appendChild(d);
  scrollChat();
  return d;
}
function sysMsg(text) {
  const d = document.createElement("div");
  d.className = "bubble sys";
  d.textContent = text;
  $("chat").appendChild(d);
  scrollChat();
}
function typingBubble() {
  const d = document.createElement("div");
  d.className = "bubble ai";
  d.innerHTML = `<span class="typing"><i></i><i></i><i></i></span>`;
  $("chat").appendChild(d);
  scrollChat();
  return d;
}
function scrollChat() { const c = $("chat"); c.scrollTop = c.scrollHeight; }

function setChatEnabled(on) {
  $("chat-input").disabled = !on;
  $("btn-send").disabled = !on;
}

let toastT;
function toast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(toastT);
  toastT = setTimeout(() => el.classList.add("hidden"), 2800);
}

boot();
