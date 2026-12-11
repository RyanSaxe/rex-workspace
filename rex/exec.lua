-- Runs a command on the target Rex server and prints JSON {exit_code, stdout, stderr}.
local args = ...
local command = rex.json.decode(args.command_json)
local opts = { command = command }
if args.cwd ~= nil and args.cwd ~= "" then
  opts.cwd = args.cwd
end
if args.stdin_b64 ~= nil and args.stdin_b64 ~= "" then
  opts.stdin = args.stdin_b64
end
local res, err = rex.exec.run(opts)
if err ~= nil then
  error(err, 0)
end
print(rex.json.encode({
  exit_code = res.exit_code or 0,
  stdout = res.stdout or "",
  stderr = res.stderr or "",
}))
