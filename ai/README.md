# Luban AI Agent 规范与 Skill 包

本工具面向 **AI Coding Agent** 设计，提供开箱即用的规范文档与 Skill，帮助 Agent 零失误地完成查表、建表、填表、校验与代码/数据生成。

## 文件说明

- [`../AGENTS.md`](../AGENTS.md)：仓库级 Agent 强制操作规范（Codex / Claude Code / Antigravity / Cursor 自动识别）
- [`skills/luban/SKILL.md`](./skills/luban/SKILL.md)：可复制到任意业务项目使用的独立 Skill 包

## 在业务项目中接入（供 Agent 使用）

1. 将编译好的单文件可执行程序 `luban`（或 `luban.exe`）放入业务项目工具目录或加入系统 `PATH`。
2. 选择以下任一方式将使用规范提供给业务项目中的 Agent：
   - **Skill 方式（推荐）**：将 `ai/skills/luban/` 整个目录复制到业务项目或全局目录：
     - `.agents/skills/luban/`（Codex / Antigravity / 通用）
     - `.claude/skills/luban/`（Claude Code）
     - `.cursor/skills/luban/`（Cursor）
   - **规则文档方式**：将根目录的 [`AGENTS.md`](../AGENTS.md) 复制或摘录到业务项目的 `AGENTS.md` / `CLAUDE.md` 中。
