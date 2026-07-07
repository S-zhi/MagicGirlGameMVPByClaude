# 魔法少女的魔女审判 · MVP 骨架

博弈型 AI 角色扮演游戏的最小核心闭环：**1 名真人 vs 1 个有人格的 AI**，进行多轮「囚徒困境」博弈。卖点是 AI 有独立人格、会背叛/说谎、不一味讨好玩家，且**玩家的对话能真实影响 AI 的红/蓝选择**。

> 这是「核心闭环骨架」切片。暂未包含：6 人轮转配对、反转奖券、积分淘汰、音效/立绘、持久化（已在代码结构中预留扩展位）。

## 玩法

- 红牌 = **守护（合作）**，蓝牌 = **背叛（献祭对方）**。
- 收益矩阵：双红 `+3/+3`、双蓝 `0/0`、一红一蓝 → 出红者 `−5`、出蓝者 `+5`。
- 每局出牌前可与对手对话（默认 ≤5 句），对话内容会进入 AI 的决策。
- 默认 5 局，结束后看比分与背叛次数总结。

## 技术栈

- 后端：Python + FastAPI（同时托管前端静态页）
- 前端：vanilla HTML/CSS/JS（单页）
- LLM：DeepSeek（`deepseek-chat`，OpenAI 兼容）。`backend/config.py` 三个变量即可切换 provider。
- **mock 模式**：未配置 API Key 时自动启用，用按人格设计的启发式策略 + 预设台词跑通完整闭环，无需联网。

## 运行

```bash
cd /Users/wenzhengfeng/code/agent/MagicGrilGame

python3 -m venv .venv && source .venv/bin/activate
pip install -r backend/requirements.txt

# 可选：配置真实模型（不配则自动 mock 模式）
cp .env.example .env   # 然后把 DeepSeek 的 LLM_API_KEY 填进去
source .venv/bin/activate
uvicorn backend.main:app --reload --port 8000
```

浏览器打开 http://localhost:8000

## 目录

```
backend/
  main.py       FastAPI 路由 + 托管前端
  game.py       收益矩阵、对局状态、回合推进（内存存储）
  llm.py        AI 决策与对话：DeepSeek 调用 + mock 启发式降级
  personas.py   5 个魔法少女人格（合作/背叛/摇摆/报复/多疑型）
  schemas.py    API 请求/响应模型
  config.py     .env 配置
frontend/       index.html / style.css / app.js
```

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/game/new` | 新建对局，返回对手与叙事 |
| POST | `/api/game/{sid}/chat` | 出牌前对话（受轮次上限约束） |
| POST | `/api/game/{sid}/choose` | 出牌并结算本局，返回翻牌结果 |
| GET  | `/api/game/{sid}` | 当前对局状态 |
| GET  | `/api/health` | 健康检查 / 是否 mock 模式 |

## 设计备注

- **红/蓝语义以收益矩阵为准**（红=合作）。PRD 中 REQ-N01 的叙事示例「红=坦白/蓝=沉默」方向写反了，本实现采用 红=守护/合作、蓝=背叛。
- 对局状态存进程内存（OS-07：MVP 不做持久化），服务重启即清空。
