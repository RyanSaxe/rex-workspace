-- Drop-in Rex Lua module for rws: floating popups, native command-palette
-- pickers (`rws_go` and `rws_agents`), reusable float helpers (`float_of`,
-- `open_float`, `pick_json`), and opt-in keybindings.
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
local DEFAULT_BOUNDS = { 0.08, 0.08, 0.84, 0.84 }

---@type table<string, boolean>
local VALID_PICKERS = {
  go = true,
  worktrees = true,
  agents = true,
  sessions = true,
  files = true,
  keys = true,
}

---@type table<string, boolean>
local PALETTE_ACTIONS = {
  rws_go = true,
  rws_agents = true,
}

local function find_float(view, block_id)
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

local function focused_float()
  local view = rex.session.view({})
  for _, window in ipairs(view and view.windows or {}) do
    if window.window_id == view.active_window_id and window.focused_block_id ~= nil then
      return find_float(view, window.focused_block_id)
    end
  end
  return nil, ""
end

function M.float_of(block_id)
  return find_float(rex.session.view({}), block_id)
end

-- Opens command in a floating Rex layer that closes itself on exit.
-- If the focused floating layer already has the same label, closes it instead
-- (toggle-close on repeat keybind).
function M.open_float(label, command, cwd, bounds)
  local existing, existing_label = focused_float()
  if existing ~= nil and existing_label == label then
    rex.session.close_layer({ layer_id = existing })
    return
  end
  local closing = { "/bin/sh", "-c", '"$@"; rex --autostart=false do close_float', "float" }
  for _, arg in ipairs(command) do
    table.insert(closing, arg)
  end
  local _, err = rex.session.new_layer({
    bounds = bounds or DEFAULT_BOUNDS,
    focus = true,
    layout = rex.layout.block({ flavor = SHELL, label = label, options = { command = closing, cwd = cwd } }),
  })
  if err ~= nil then
    error(err, 0)
  end
end

function M.pick_json(binary, name)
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
      local target = binary .. ":" .. args.name
      local layer, label = M.float_of(ctx.block_id)
      if layer ~= nil and label == target then
        rex.session.close_layer({ layer_id = layer })
        return
      end
      if layer ~= nil and label:sub(1, #binary + 1) == binary .. ":" then
        rex.session.close_layer({ layer_id = layer })
      end
      local process = rex.block.call(TERMINAL, "process", { block_id = ctx.block_id })
      local cwd = process and ((process.foreground and process.foreground.cwd) or process.cwd) or nil
      local command = { binary, "pick", args.name }
      if ctx.client_id ~= nil then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      M.open_float(target, command, cwd, bounds)
    end,
  })
end

local function register_palette_actions(binary)
  rex.action({
    name = "rws_go",
    title = "Workspace: Go to Folder or Worktree",
    run = function(ctx)
      local items = M.pick_json(binary, "go")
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
      local items = M.pick_json(binary, "agents")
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

local function bind_keybinds(keybinds)
  for name, key in pairs(keybinds or {}) do
    if not VALID_PICKERS[name] and not PALETTE_ACTIONS[name] then
      error(
        "rws.setup: unknown keybind target "
          .. tostring(name)
          .. " (expected go, worktrees, sessions, agents, files, keys, rws_go, or rws_agents)",
        0
      )
    end
    if key ~= false and key ~= "" then
      if VALID_PICKERS[name] then
        rex.bind(key, "rws_pick", { name = name })
      else
        rex.bind(key, name)
      end
    end
  end
end

function M.setup(opts)
  opts = opts or {}
  local binary = opts.binary or "rws"
  local bounds = opts.bounds or DEFAULT_BOUNDS

  rex.action({
    name = "close_float",
    title = "Close This Float",
    run = function(ctx)
      local layer = M.float_of(ctx.block_id)
      if layer ~= nil then
        rex.session.close_layer({ layer_id = layer })
      end
    end,
  })

  register_pick_action(binary, bounds)
  register_palette_actions(binary)
  bind_keybinds(opts.keybinds)
end

return M
