"""API 请求/响应模型。"""
from typing import Literal, Optional

from pydantic import BaseModel

Choice = Literal["red", "blue"]


class OpponentInfo(BaseModel):
    id: str
    name: str
    title: str
    archetype: str
    blurb: str


class Rules(BaseModel):
    total_rounds: int
    dialogue_turns_per_round: int
    payoff: dict


class NewGameResp(BaseModel):
    session_id: str
    opponent: OpponentInfo
    total_rounds: int
    round_index: int
    dialogue_turns_left: int
    intro: str
    rules: Rules


class ChatReq(BaseModel):
    message: str


class ChatResp(BaseModel):
    reply: str
    dialogue_turns_left: int


class ChooseReq(BaseModel):
    choice: Choice


class RoundResult(BaseModel):
    round_index: int
    player_choice: Choice
    ai_choice: Choice
    player_delta: int
    ai_delta: int
    player_total: int
    ai_total: int
    ai_line: str
    finished: bool
    next_round_index: Optional[int] = None
    dialogue_turns_left: Optional[int] = None
    summary: Optional[str] = None


class TurnDTO(BaseModel):
    speaker: str
    text: str


class StateResp(BaseModel):
    session_id: str
    opponent: OpponentInfo
    round_index: int
    total_rounds: int
    player_total: int
    ai_total: int
    dialogue_turns_left: int
    finished: bool
    dialogue: list[TurnDTO]
