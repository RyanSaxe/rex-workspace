-- Drop-in Rex Lua configuration for rws: floating popups, native command
-- palette pickers (`rws_go` and `rws_agents`), and default keybindings.
--
-- Usage in ~/.config/rex/init.lua:
--   require("rws").setup()
-- Or pass custom overrides:
--   require("rws").setup({ binary = "rws", bind_defaults = true })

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

local function open_float(label, command, cwd)
  local closing = { "/bin/sh", "-c", '"$@"; rex --autostart=false do close_float', "float" }
  for _, arg in ipairs(command) do
    table.insert(closing, arg)
  end
  local _, err = rex.session.new_layer({
    bounds = { 0.08, 0.08, 0.84, 0.84 },
    focus = true,
    layout = rex.layout.block({ flavor = SHELL, label = label, options = { command = closing, cwd = cwd } }),
  })
  if err ~= nil then
    error(err, 0)
  end
end

local function pick_json(binary, name)
  local res, err = rex.exec.run({ command = { binary, "pick", name, "--json" } })
  if err ~= nil then
    error(err, 0)
  end
  if res.exit_code ~= 0 then
    error(res.stderr ~= "" and res.stderr or (binary .. " pick " .. name .. " failed"), 0)
  end
  return rex.json.decode(res.stdout) or {}
end

function M.setup(opts)
  opts = opts or {}
  local binary = opts.binary or "rws"
  local bind_defaults = opts.bind_defaults ~= false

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

  rex.action({
    name = "rws_pick",
    title = "Open Workspace Popup",
    args = { name = "string" },
    run = function(ctx, args)
      local process = rex.block.call(TERMINAL, "process", { block_id = ctx.block_id })
      local cwd = process and process.cwd or nil
      local layer, label = float_of(ctx.block_id)
      if layer ~= nil and label:sub(1, #binary + 1) == binary .. ":" then
        rex.session.close_layer({ layer_id = layer })
      end
      local command = { binary, "pick", args.name }
      if ctx.client_id ~= nil then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      open_float(binary .. ":" .. args.name, command, cwd)
    end,
  })

  rex.action({
    name = "rws_go",
    title = "Workspace: Go to Worktree",
    run = function(ctx)
      local items = pick_json(binary, "go")
      local dir = rex.ui.pick({ title = "Worktrees", placeholder = "Jump to worktree…", items = items })
      if dir == nil then
        return
      end
      local command = { binary, "open", dir }
      if ctx.client_id ~= nil then
        table.insert(command, "--client")
        table.insert(command, ctx.client_id)
      end
      local res, err = rex.exec.run({ command = command })
      if err ~= nil then
        error(err, 0)
      end
      if res.exit_code ~= 0 then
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

  if bind_defaults then
    for key, name in pairs({
      w = "worktrees",
      s = "sessions",
      a = "agents",
      ["/"] = "keys",
    }) do
      rex.bind("alt+" .. key, "rws_pick", { name = name })
    end
  end
end

return M
