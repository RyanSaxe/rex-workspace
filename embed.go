// Package rexworkspace embeds the Rex Lua plugin and Agent Skill shipped with rws.
package rexworkspace

import _ "embed"

//go:embed lua/rws.lua
var LuaPlugin string

//go:embed skills/rws/SKILL.md
var SkillDoc string
