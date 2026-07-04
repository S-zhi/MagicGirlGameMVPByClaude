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

# GitHub OAuth 登录（唯一登录方式）。两个值都配置后才启用登录门槛，
# 未配置时不设登录（等价于开发/mock 体验）。
# GitHub → Settings → Developer settings → OAuth Apps 创建应用，
# 回调地址填 http://localhost:<端口>/api/auth/github/callback
GITHUB_CLIENT_ID = os.getenv("GITHUB_CLIENT_ID", "").strip()
GITHUB_CLIENT_SECRET = os.getenv("GITHUB_CLIENT_SECRET", "").strip()
GITHUB_OAUTH_ENABLED = bool(GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET)

# 单场对局的局数；每局出牌前的对话轮次上限（REQ-D01：最多五轮）
TOTAL_ROUNDS = int(os.getenv("TOTAL_ROUNDS", "5"))
DIALOGUE_TURNS_PER_ROUND = int(os.getenv("DIALOGUE_TURNS_PER_ROUND", "5"))
