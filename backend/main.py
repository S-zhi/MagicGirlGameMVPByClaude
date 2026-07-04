"""FastAPI 入口：游戏 API + 托管前端静态页。

运行（项目根目录）：
    uvicorn backend.main:app --reload --port 8000
然后浏览器打开 http://localhost:8000
"""
from fastapi import Depends, FastAPI, HTTPException
from fastapi.staticfiles import StaticFiles

from . import auth, config, game, llm
from .schemas import (
    ChatReq,
    ChatResp,
    ChooseReq,
    NewGameResp,
    OpponentInfo,
    RoundResult,
    Rules,
    StateResp,
    TurnDTO,
)

app = FastAPI(title="魔女审判 · MVP")
app.include_router(auth.router)


def _opponent(gs: game.GameState) -> OpponentInfo:
    p = gs.persona
    return OpponentInfo(id=p.id, name=p.name, title=p.title, archetype=p.archetype, blurb=p.blurb)


@app.get("/api/health")
def health():
    return {"ok": True, "mock_mode": config.USE_MOCK, "model": None if config.USE_MOCK else config.LLM_MODEL}


@app.post("/api/game/new", response_model=NewGameResp)
def new_game(_user: auth.User = Depends(auth.require_user)):
    gs = game.new_game()
    return NewGameResp(
        session_id=gs.session_id,
        opponent=_opponent(gs),
        total_rounds=gs.total_rounds,
        round_index=gs.round_index,
        dialogue_turns_left=gs.dialogue_turns_left(),
        intro=game.INTRO,
        rules=Rules(
            total_rounds=gs.total_rounds,
            dialogue_turns_per_round=config.DIALOGUE_TURNS_PER_ROUND,
            payoff=game.PAYOFF_TABLE,
        ),
    )


@app.get("/api/game/{sid}", response_model=StateResp)
def get_state(sid: str, _user: auth.User = Depends(auth.require_user)):
    gs = game.get_game(sid)
    if not gs:
        raise HTTPException(404, "会话不存在或已过期")
    return StateResp(
        session_id=gs.session_id,
        opponent=_opponent(gs),
        round_index=gs.round_index,
        total_rounds=gs.total_rounds,
        player_total=gs.player_total,
        ai_total=gs.ai_total,
        dialogue_turns_left=gs.dialogue_turns_left(),
        finished=gs.finished,
        dialogue=[TurnDTO(speaker=t.speaker, text=t.text) for t in gs.current.dialogue],
    )


@app.post("/api/game/{sid}/chat", response_model=ChatResp)
def chat(sid: str, body: ChatReq, _user: auth.User = Depends(auth.require_user)):
    gs = game.get_game(sid)
    if not gs:
        raise HTTPException(404, "会话不存在或已过期")
    if gs.finished:
        raise HTTPException(400, "游戏已结束")
    if gs.current.player_choice is not None:
        raise HTTPException(400, "本局已出牌，无法继续对话")
    if gs.dialogue_turns_left() <= 0:
        raise HTTPException(400, "本局对话次数已用完，请出牌")
    msg = (body.message or "").strip()
    if not msg:
        raise HTTPException(400, "消息不能为空")

    gs.current.dialogue.append(game.Turn("player", msg))
    reply = llm.chat_reply(gs)
    gs.current.dialogue.append(game.Turn("ai", reply))
    return ChatResp(reply=reply, dialogue_turns_left=gs.dialogue_turns_left())


@app.post("/api/game/{sid}/choose", response_model=RoundResult)
def choose(sid: str, body: ChooseReq, _user: auth.User = Depends(auth.require_user)):
    gs = game.get_game(sid)
    if not gs:
        raise HTTPException(404, "会话不存在或已过期")
    if gs.finished:
        raise HTTPException(400, "游戏已结束")
    if gs.current.player_choice is not None:
        raise HTTPException(400, "本局已出牌")

    ai_choice, ai_line = llm.decide(gs)
    rr = game.apply_choice(gs, body.choice, ai_choice, ai_line)

    return RoundResult(
        round_index=rr.index,
        player_choice=rr.player_choice,
        ai_choice=rr.ai_choice,
        player_delta=rr.player_delta,
        ai_delta=rr.ai_delta,
        player_total=gs.player_total,
        ai_total=gs.ai_total,
        ai_line=rr.ai_line,
        finished=gs.finished,
        next_round_index=None if gs.finished else gs.round_index,
        dialogue_turns_left=None if gs.finished else gs.dialogue_turns_left(),
        summary=game.final_summary(gs) if gs.finished else None,
    )


# 静态前端挂在根路径（放在所有 /api 路由之后，避免遮蔽）
app.mount("/", StaticFiles(directory=str(config.FRONTEND_DIR), html=True), name="static")
