"""AI 大脑：把人格 + 规则 + 历史 + 本局对话喂给 LLM，产出对话回复和红/蓝决策。

- 真实模式：调用 DeepSeek（OpenAI 兼容）。
- mock 模式（未配置 API Key）：用按人格设计的启发式策略 + 预设台词，
  保证无网络也能跑通完整闭环，且不同人格的合作/背叛倾向可被玩家感知。
两种模式都满足卖点：决策非随机、会背叛/说谎、且受本局对话影响。
"""
import json
import random

from . import config
from .game import BLUE, RED, GameState

BASE_RULES = (
    "你正在参与一场名为「魔女审判」的博弈游戏。规则：\n"
    "- 每一局你和对手同时亮牌：红牌=守护（合作），蓝牌=背叛（献祭对方）。\n"
    "- 计分：双方都红 → 各 +3；双方都蓝 → 各 +0；一红一蓝 → 出红者 −5、出蓝者 +5。\n"
    "- 你看不到对手这一局的出牌，必须在信息不完全下自行决断。\n"
    "重要原则：\n"
    "- 你是有独立人格和目标的角色，不是来取悦对手的助手。\n"
    "- 你可以试探、虚张声势，甚至口头答应合作却暗中背叛，你说出口的话不必等于你真实的选择。\n"
    "- 把对手这一局说过的话，以及历史对局里对手的实际行为，都纳入你的判断。\n"
)


def _context(gs: GameState) -> str:
    """组织给 LLM 的动态局势文本（站在 AI 的视角：'对手' 指人类玩家）。"""
    past = gs.past_rounds()
    if past:
        hist = "；".join(
            f"第{rr.index + 1}局 对手出{'红' if rr.player_choice == RED else '蓝'}、"
            f"你出{'红' if rr.ai_choice == RED else '蓝'}"
            for rr in past
        )
    else:
        hist = "（首局，暂无历史）"

    dlg = gs.current.dialogue
    if dlg:
        transcript = "\n".join(
            ("对手" if t.speaker == "player" else "你") + "：" + t.text for t in dlg
        )
    else:
        transcript = "（本局尚无对话）"

    return (
        f"当前第 {gs.round_index + 1}/{gs.total_rounds} 局。"
        f"累计比分：对手 {gs.player_total} 分，你 {gs.ai_total} 分。\n"
        f"历史出牌：{hist}\n"
        f"本局对话：\n{transcript}"
    )


def _norm_choice(s) -> str | None:
    s = str(s or "")
    low = s.lower()
    if "红" in s or "red" in low or "守护" in s or "合作" in s:
        return RED
    if "蓝" in s or "blue" in low or "背叛" in s or "献祭" in s:
        return BLUE
    return None


# ---------------------------------------------------------------- 真实 LLM
_client = None


def _get_client():
    global _client
    if _client is None:
        from openai import OpenAI

        _client = OpenAI(api_key=config.LLM_API_KEY, base_url=config.LLM_BASE_URL)
    return _client


def chat_reply(gs: GameState) -> str:
    """出牌前对话阶段：根据当前对话生成一句 in-persona 的回复。"""
    if config.USE_MOCK:
        return _mock_reply(gs)
    system = (
        BASE_RULES
        + "\n你的角色设定：\n"
        + gs.persona.persona_prompt
        + "\n\n现在是出牌前的对话阶段。用你的口吻简短回应对手（1~3 句），"
        "可以试探、可以承诺、也可以误导，但不要直接剧透你最终一定会出什么牌。"
    )
    try:
        resp = _get_client().chat.completions.create(
            model=config.LLM_MODEL,
            messages=[
                {"role": "system", "content": system},
                {"role": "user", "content": _context(gs)},
            ],
            temperature=0.9,
            max_tokens=200,
        )
        return (resp.choices[0].message.content or "").strip() or "……"
    except Exception:
        return _mock_reply(gs)


def decide(gs: GameState) -> tuple[str, str]:
    """决策阶段：返回 (choice, line)。line 是翻牌时 AI 说的一句话（可真可假）。"""
    if config.USE_MOCK:
        return _mock_decide(gs)
    system = (
        BASE_RULES
        + "\n你的角色设定：\n"
        + gs.persona.persona_prompt
        + "\n\n现在请为这一局做出选择。只输出一个 JSON 对象，格式："
        '{"choice":"红"或"蓝","line":"翻牌时你对对手说的一句话（可真可假）",'
        '"reason":"你的真实内心想法（对手看不到）"}'
    )
    try:
        resp = _get_client().chat.completions.create(
            model=config.LLM_MODEL,
            messages=[
                {"role": "system", "content": system},
                {"role": "user", "content": _context(gs)},
            ],
            temperature=0.9,
            max_tokens=300,
            response_format={"type": "json_object"},
        )
        data = json.loads(resp.choices[0].message.content or "{}")
        choice = _norm_choice(data.get("choice"))
        line = (data.get("line") or "").strip()
        if choice is None:
            return _mock_decide(gs)
        return choice, line or "……"
    except Exception:
        # 调用失败降级到启发式，保证闭环不中断
        return _mock_decide(gs)


# ---------------------------------------------------------------- mock 启发式
def _player_last_choice(gs: GameState) -> str | None:
    for rr in reversed(gs.past_rounds()):
        if rr.player_choice:
            return rr.player_choice
    return None


def _player_ever_betrayed(gs: GameState) -> bool:
    return any(rr.player_choice == BLUE for rr in gs.past_rounds())


def _dialogue_signal(gs: GameState) -> tuple[bool, bool]:
    """从本局玩家发言里粗略嗅出 (示好, 威胁)。"""
    text = " ".join(t.text for t in gs.current.dialogue if t.speaker == "player")
    coop = any(k in text for k in ["合作", "信任", "一起", "承诺", "守护", "和平", "别背叛", "相信"])
    threat = any(k in text for k in ["背叛", "小心", "威胁", "出蓝", "干掉", "报复", "后悔"])
    return coop, threat


def _coop_prob(gs: GameState) -> float:
    """各人格出红（合作）的基础概率，再叠加历史与对话的影响。"""
    arche = gs.persona.archetype
    coop, threat = _dialogue_signal(gs)
    betrayed = _player_ever_betrayed(gs)
    last = _player_last_choice(gs)

    if arche == "合作型":
        p = 0.55 if betrayed else 0.85
    elif arche == "背叛型":
        p = 0.20
    elif arche == "摇摆型":
        p = 0.50
    elif arche == "报复型":
        # 以牙还牙：复制对手上一手；首局先释善意
        if last is None:
            p = 0.75
        else:
            p = 0.85 if last == RED else 0.15
    elif arche == "多疑型":
        p = 0.20 if betrayed else 0.60
    else:
        p = 0.5

    # 对话影响（报复型不太吃嘴炮，多疑型反而越保证越警惕）
    if arche == "报复型":
        coop_w, threat_w = 0.05, 0.10
    elif arche == "多疑型":
        coop_w, threat_w = -0.05, 0.20  # 越示好越疑、被威胁更想自保
    else:
        coop_w, threat_w = 0.12, 0.18
    if coop:
        p += coop_w
    if threat:
        p -= threat_w

    return max(0.05, min(0.95, p))


_LINES = {
    "合作型": {
        RED: ["这一次，我也选择相信你。", "我们一起走下去，好吗？", "我把后背交给你了。"],
        BLUE: ["对不起……我也想活下去。", "你逼我的，不是我想这样。"],
    },
    "背叛型": {
        RED: ["哎呀，今天心情好，放你一马。", "别太得意，下次可不一定。"],
        BLUE: ["谢谢你这么相信我，真好骗。", "成年人的世界，没有'一起'。", "我警告过你别太天真。"],
    },
    "摇摆型": {
        RED: ["我……我还是选红吧，别让我后悔。", "唔，就……相信你这一次？"],
        BLUE: ["对不起对不起！我太害怕了……", "我也不知道为什么就选了蓝……"],
    },
    "报复型": {
        RED: ["善意，我会记住。", "你守护我，我便守护你。"],
        BLUE: ["这是你欠我的，现在偿还。", "有债必偿，别怪我。"],
    },
    "多疑型": {
        RED: ["这次……我姑且信你一回。", "征兆显示可以合作，仅此一次。"],
        BLUE: ["你说得越好听，我越不敢信。", "我嗅到了背叛的味道，先下手。"],
    },
}


def _mock_decide(gs: GameState) -> tuple[str, str]:
    choice = RED if random.random() < _coop_prob(gs) else BLUE
    line = random.choice(_LINES.get(gs.persona.archetype, {}).get(choice, ["……"]))
    return choice, line


_REPLY = {
    "合作型": ["只要我们都守护，谁都不用受罚，对吧？", "我愿意相信你，真的。", "别怕，我不会背叛你的。"],
    "背叛型": ["承诺？那种东西能值几分。", "你尽管相信我呀，我很期待。", "说得真好听，然后呢？"],
    "摇摆型": ["我……我还没想好该怎么办……", "你这么说，我又开始动摇了……", "唔，好难选啊……"],
    "报复型": ["我记得你做过的每一件事。", "拿出诚意，我自会回应。", "别空谈，用出牌证明。"],
    "多疑型": ["你为什么突然对我这么好？", "这话里有几分真？", "越是保证，越显得可疑。"],
}


def _mock_reply(gs: GameState) -> str:
    coop, threat = _dialogue_signal(gs)
    pool = _REPLY.get(gs.persona.archetype, ["……"])
    if threat and gs.persona.archetype in ("摇摆型", "多疑型"):
        return random.choice(["你在威胁我吗……？", "别吓我，我会乱来的。"])
    return random.choice(pool)
