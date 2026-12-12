-- Drop-in Rex Lua module for rws: floating popups, native command-palette
-- pickers (`rws_go` and `rws_agents`), and opt-in keybindings.
--
-- Usage in ~/.config/rex/init.lua:
--   require("rws").setup({
--     keybinds = {
--       go = "alt+o",
--       worktrees = "alt+w",
--       sessions = "alt+s",
--       agents = "alt+a",
--       keys = "alt+/",
--     },
--   })
--
-- No keys are bound unless you pass them in `keybinds`.

local M = {}

local SHELL = "com.superlogical.terminal.shell"
local TERMINAL = "com.superlogical.terminal"

local function float_of(block_id)
  local view = rex.session.view({})
  for _, window in ipairs(view and view.windows or {}) do
    for _, layer in ipairs(window.layers) do
      for _, block in ipairs(layer.kind == "floating" and layer.blocks or {}) do
        if block.block_id == block_id then
          return layer.layer_id, block.label or ""
        end
      end
    end
  end
  return nil, ""
end

local function open_float(label, command, cwd, bounds)
  local closing = { "/bin/sh", "-c", '"$@"; rex --autostart=false do close_float', "float" }
  for _, arg in ipairs(command) do
    table.insert(closing, arg)
  end
  local _, err = rex.session.new_layer({
    bounds = bounds,
    focus = true,
    layout = rex.layout.block({ flavor = SHELL, label = label, options = { command = closing, cwd = cwd } }),
  })
  if err ~= nil then
    error(err, 0)
  end
end

local function pick_json(binary, name)
  local res, err = rex.exec({ binary, "pick", name, "--json" })
  if res == nil then
    error(err, 0)
  end
  if not res.ok then
    error(res.stderr ~= "" and res.stderr or (binary .. " pick " .. name .. " failed"), 0)
  end
  return rex.json.decode(res.stdout) or {}
end

local function register_pick_action(binary, bounds)
  rex.action({
    name = "rws_pick",
    title = "Open Workspace Popup",
    args = { name = "string" },
    run = function(ctx, args)
      local process = rex.block.call(TERMINAL, "process", { block_id = ctx.block_id })
      local cwd = process and ((process.foreground and process.foreground.cwd) or process.cwd) or nil
      local layer, label = float_of(ctx.block_id)
      if layer ~= nil and label:sub(1, #binary + 1) == binary .. ":" then
        rex.session.close_layer({ layer_id = layer })
      end
      local command = { binary, "pick", args.name }
      if ctx.client_id ~= nil then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      open_float(binary .. ":" .. args.name, command, cwd, bounds)
    end,
  })
end

local function register_palette_actions(binary)
  rex.action({
    name = "rws_go",
    title = "Workspace: Go to Folder or Worktree",
    run = function(ctx)
      local items = pick_json(binary, "go")
      local dir = rex.ui.pick({ title = "Go", placeholder = "Jump to folder or worktree…", items = items })
      if dir == nil then
        return
      end
      local command = { binary, "open", dir }
      if ctx.client_id ~= nil then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      local res, err = rex.exec(command)
      if res == nil then
        error(err, 0)
      end
      if not res.ok then
        error(res.stderr ~= "" and res.stderr or (binary .. " open failed"), 0)
      end
    end,
  })

  rex.action({
    name = "rws_agents",
    title = "Workspace: Go to Agent",
    run = function(ctx)
      local items = pick_json(binary, "agents")
      local chosen = rex.ui.pick({ title = "Agents", placeholder = "Jump to agent…", items = items })
      if chosen == nil then
        return
      end
      for _, item in ipairs(items) do
        if item.id == chosen then
          rex.session.focus_block({ session_id = item.session_id, block_id = item.block_id })
          if ctx.client_id ~= nil then
            rex.client.queue("session.select", { session_id = item.session_id, window_id = item.window_id })
          end
          return
        end
      end
    end,
  })
end

function M.setup(opts)
  opts = opts or {}
  local binary = opts.binary or "rws"
  local bounds = opts.bounds or { 0.08, 0.08, 0.84, 0.84 }

  rex.action({
    name = "close_float",
    title = "Close This Float",
    run = function(ctx)
      local layer = float_of(ctx.block_id)
      if layer ~= nil then
        rex.session.close_layer({ layer_id = layer })
      end
    end,
  })

  register_pick_action(binary, bounds)
  register_palette_actions(binary)

  for name, key in pairs(opts.keybinds or {}) do
    if key ~= false and key ~= "" then
      rex.bind(key, "rws_pick", { name = name })
    end
  end
end

return M
