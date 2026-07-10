// Package service 服务层：对 Core 层核心服务的编排。
//
// 职责：面向用例组织流程（发送对话、提交选择、结算回合、推进阶段等）——
// 持有多个 core/agent 的 TurnLoop 实例完成多 Agent 间的消息编排（广播、
// 回合推进、「谁该知道什么」），并调用 core/game 的规则模块完成结算。
// handler 层只做协议转换与基础校验，业务流程一律收敛到本层。
//
// 当前为占位：GameService 各用例的编排实现将陆续落在这里。
package service
