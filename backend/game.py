"""游戏核心：收益矩阵、对局状态、回合推进、会话存储。

状态全部存在进程内存里（OS-07：MVP 不做持久化）。重启即清空。
"""
import uuid
from dataclasses import dataclass, field
from typing import Optional

from . import config
from .personas import Persona, pick_persona

# 红 = 守护（合作）；蓝 = 背叛（献祭对方）
RED = "red"
BLUE = "blue"

# 故事背景（IS-07 最小叙事框架）
INTRO = (
    "「魔女审判」开庭。\n\n"
    "六名魔法少女被指控为魔女，须在审判席上两两受审。每一轮，你与对面的少女同时亮牌："
    "红牌「守护」，你选择庇护对方；蓝牌「背叛」，你将对方献给审判庭以自保。\n\n"
    "言语可以是真心，也可能是诱饵。看穿对面这位少女的本性，活到最后。"
)

PAYOFF_TABLE = {
    "双方都红（守护）": "+3 / +3",
    "双方都蓝（背叛）": "0 / 0",
    "一红一蓝": "出红者 −5，出蓝者 +5",
}


def payoff(player: str, ai: str) -> tuple[int, int]:
    """返回 (玩家得分, AI 得分)。"""
    if player == RED and ai == RED:
        return 3, 3
    if player == BLUE and ai == BLUE:
        return 0, 0
    if player == RED and ai == BLUE:
        return -5, 5          # 玩家守护、AI 背叛
    return 5, -5              # 玩家背叛、AI 守护


@dataclass
class Turn:
    speaker: str   # "player" | "ai"
    text: str


@dataclass
class RoundRecord:
    index: int
    dialogue: list[Turn] = field(default_factory=list)
    player_choice: Optional[str] = None
    ai_choice: Optional[str] = None
    player_delta: int = 0
    ai_delta: int = 0
    ai_line: str = ""


@dataclass
class GameState:
    session_id: str
    persona: Persona
    total_rounds: int
    round_index: int = 0
    player_total: int = 0
    ai_total: int = 0
    rounds: list[RoundRecord] = field(default_factory=list)
    finished: bool = False

    @property
    def current(self) -> RoundRecord:
        return self.rounds[self.round_index]

    def past_rounds(self) -> list[RoundRecord]:
        """已结算的历史回合（不含当前进行中的回合）。"""
        return self.rounds[: self.round_index]

    def dialogue_turns_used(self) -> int:
        return sum(1 for t in self.current.dialogue if t.speaker == "player")

    def dialogue_turns_left(self) -> int:
        return max(0, config.DIALOGUE_TURNS_PER_ROUND - self.dialogue_turns_used())


_SESSIONS: dict[str, GameState] = {}


def new_game() -> GameState:
    sid = uuid.uuid4().hex[:12]
    gs = GameState(
        session_id=sid,
        persona=pick_persona(),
        total_rounds=config.TOTAL_ROUNDS,
    )
    gs.rounds.append(RoundRecord(index=0))
    _SESSIONS[sid] = gs
    return gs


def get_game(sid: str) -> Optional[GameState]:
    return _SESSIONS.get(sid)


def apply_choice(gs: GameState, player_choice: str, ai_choice: str, ai_line: str) -> RoundRecord:
    """结算当前回合并推进到下一回合（或结束游戏）。返回刚结算的回合记录。"""
    rr = gs.current
    rr.player_choice = player_choice
    rr.ai_choice = ai_choice
    p_delta, a_delta = payoff(player_choice, ai_choice)
    rr.player_delta, rr.ai_delta = p_delta, a_delta
    rr.ai_line = ai_line
    gs.player_total += p_delta
    gs.ai_total += a_delta

    if gs.round_index + 1 >= gs.total_rounds:
        gs.finished = True
    else:
        gs.round_index += 1
        gs.rounds.append(RoundRecord(index=gs.round_index))
    return rr


def final_summary(gs: GameState) -> str:
    if gs.player_total > gs.ai_total:
        verdict = "审判落幕，你笑到了最后。"
    elif gs.player_total < gs.ai_total:
        verdict = "审判落幕，你败给了对手。"
    else:
        verdict = "审判落幕，平局，天平没有倾斜。"
    p_betray = sum(1 for rr in gs.rounds if rr.player_choice == BLUE)
    a_betray = sum(1 for rr in gs.rounds if rr.ai_choice == BLUE)
    return (
        f"{verdict} 最终比分 你 {gs.player_total} : {gs.ai_total} {gs.persona.name}。"
        f"你背叛了 {p_betray} 次，{gs.persona.name} 背叛了 {a_betray} 次。"
    )
