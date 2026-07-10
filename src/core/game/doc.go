// Package game Core 层·游戏侧：游戏领域模型与规则的生产。
//
// 与 core/agent（Agent 对话实例的生产）相区分：本包及子包只关心游戏本身——
// 角色阵容（roster）、以及后续的 Match / Phase / Rule / RoundResult 等
// 核心业务规则；不关心模型调用与对话循环的实现细节。
package game
