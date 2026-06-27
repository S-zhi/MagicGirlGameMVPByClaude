"""集中配置：从项目根目录的 .env 读取，提供给各模块使用。"""
import os
from pathlib import Path

from dotenv import load_dotenv

BASE_DIR = Path(__file__).resolve().parent        # backend/
PROJECT_DIR = BASE_DIR.parent                      # 仓库根目录
FRONTEND_DIR = PROJECT_DIR / "frontend"

load_dotenv(PROJECT_DIR / ".env")

# LLM（默认 DeepSeek，OpenAI 兼容接口；换 provider 只需改这三个值）
LLM_API_KEY = os.getenv("LLM_API_KEY", "").strip()
LLM_BASE_URL = os.getenv("LLM_BASE_URL", "https://api.deepseek.com").strip()
LLM_MODEL = os.getenv("LLM_MODEL", "deepseek-chat").strip()

# 没有配置 API Key 时自动进入 mock 模式：无需联网即可跑通完整闭环
# （AI 用按人格设计的启发式策略 + 预设台词，连背叛/合作倾向都能体现）
USE_MOCK = not bool(LLM_API_KEY)

# 单场对局的局数；每局出牌前的对话轮次上限（REQ-D01：最多五轮）
TOTAL_ROUNDS = int(os.getenv("TOTAL_ROUNDS", "5"))
DIALOGUE_TURNS_PER_ROUND = int(os.getenv("DIALOGUE_TURNS_PER_ROUND", "5"))
