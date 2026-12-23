-- Written by khmer-font. `khmer-font uninstall` removes it, `khmer-font update` replaces it.
--
-- Joined Khmer is often wider than the one column Neovim counts for a letter group. This
-- adds the missing columns as virtual text, so wrapping, splits, the cursor and the mouse
-- fit what you see. Your text is not changed. The added characters are the later pieces of
-- the drawn group; khmer-font knows them and draws the first piece itself.
--
-- It works only inside khmer-font. For Neovim on another computer over SSH, copy this file
-- and the table below there and set vim.g.khmer_font = true. false turns it off.

local table_file = "@TABLE@"
local first_piece = 0x100000

local wanted = vim.g.khmer_font
if wanted == nil and (vim.env.KHMER_FONT_ACTIVE or "") ~= "" then
  -- A window keeps the khmer-font it was opened with, also after an update. An older one
  -- does not know the added pieces and would draw letters twice.
  wanted = (vim.env.KHMER_FONT_NVIM or "") ~= "" and vim.env.KHMER_FONT_NVIM == vim.env.KHMER_FONT_PID
  if not wanted then
    vim.api.nvim_create_autocmd("VimEnter", {
      once = true,
      callback = vim.schedule_wrap(function()
        vim.notify("This window runs an older khmer-font. Open a new tab or window for correct Khmer.", vim.log.levels.WARN)
      end),
    })
  end
end
if not wanted or vim.g.loaded_khmer_font or vim.fn.has("nvim-0.11") == 0 then
  return
end
vim.g.loaded_khmer_font = true

local ns = vim.api.nvim_create_namespace("khmer-font")
local KHMER = "\225[\158\159\167]"
local MARGIN = 60 -- lines prepared above and below each window

local groups -- letter group -> { number of its first piece, columns }

local function load_groups()
  groups = {}
  local file = io.open(table_file, "rb")
  if not file then
    return
  end
  local text = file:read("*a")
  file:close()
  local n = first_piece
  for group, cols in text:gmatch("([^\t\n]+)\t(%d)") do
    cols = tonumber(cols)
    groups[group] = { n, cols }
    n = n + cols
  end
end

local function code(s, i)
  local a, b, c = s:byte(i, i + 2)
  if a == 225 and c and (b == 158 or b == 159 or b == 167) then
    return (a - 224) * 4096 + (b - 128) * 64 + c - 128
  end
  if a == 226 and b == 128 and (c == 140 or c == 141) then
    return 0x2000 + c - 128 -- invisible joiners stay inside a group
  end
end

local COENG = 0x17D2
local function is_base(r)
  return r and r >= 0x1780 and r <= 0x17B3
end
local function is_mark(r)
  return r and (r >= 0x17B4 and r <= 0x17D3 or r == 0x17DD or r == 0x200C or r == 0x200D)
end

-- group_end returns the last byte of the letter group that starts at byte i.
local function group_end(s, i)
  local e = i + 2
  if not is_base(code(s, i)) then
    return e
  end
  while true do
    local r = code(s, e + 1)
    if r == COENG and is_base(code(s, e + 4)) then
      e = e + 6
    elseif is_mark(r) then
      e = e + 3
    else
      return e
    end
  end
end

-- ordered sorts subscripts and marks into the usual spelling order.
local function ordered(list)
  local units, i = {}, 2
  while i <= #list do
    local r, unit, rank = code(list[i], 1), list[i], 5
    if r == COENG and list[i + 1] then
      unit = unit .. list[i + 1]
      rank = code(list[i + 1], 1) == 0x179A and 2 or 1
      i = i + 1
    elseif r == 0x17C9 or r == 0x17CA then
      rank = 3
    elseif r >= 0x17B6 and r <= 0x17C5 then
      rank = 4
    end
    units[#units + 1] = { rank, #units, unit }
    i = i + 1
  end
  table.sort(units, function(a, b)
    if a[1] ~= b[1] then
      return a[1] < b[1]
    end
    return a[2] < b[2]
  end)
  local out = list[1]
  for _, u in ipairs(units) do
    out = out .. u[3]
  end
  return out
end

-- rest returns the pieces that Neovim has no column for, the same ones khmer-font uses.
-- Neovim 0.13 counts two columns for some groups, older versions always one.
local function rest(group)
  local list = {}
  for i = 1, #group, 3 do
    local r = code(group, i)
    if r ~= 0x200C and r ~= 0x200D and r ~= 0x17B4 and r ~= 0x17B5 then
      list[#list + 1] = group:sub(i, i + 2)
    end
  end
  local out = {}
  while #list > 0 do
    local n = #list
    local p = groups[table.concat(list)] or groups[ordered(list)]
    while not p and n > 1 do -- unknown group: the longest known start, then the rest
      n = n - 1
      p = groups[table.concat(list, "", 1, n)]
    end
    if not p then
      return ""
    end
    for c = 0, p[2] - 1 do
      out[#out + 1] = vim.fn.nr2char(p[1] + c)
    end
    list = vim.list_slice(list, n + 1)
  end
  return table.concat(out, "", vim.api.nvim_strwidth(group) + 1)
end

local known = setmetatable({}, {
  __index = function(t, group)
    if not groups then
      load_groups()
    end
    local r = rest(group)
    t[group] = r
    return r
  end,
})

local buffers = {} -- buffer -> list of lines, true when a line is up to date

local function prepare(buf, done, from, to)
  while from < to and done[from + 1] do
    from = from + 1
  end
  while to > from and done[to] do
    to = to - 1
  end
  if from >= to then
    return
  end
  for i, line in ipairs(vim.api.nvim_buf_get_lines(buf, from, to, false)) do
    local row = from + i - 1
    if not done[row + 1] then
      done[row + 1] = true
      vim.api.nvim_buf_clear_namespace(buf, ns, row, row + 1)
      local at = line:find(KHMER)
      while at do
        local e = group_end(line, at)
        local pieces = known[line:sub(at, e)]
        if pieces ~= "" then
          vim.api.nvim_buf_set_extmark(buf, ns, row, e, {
            virt_text = { { pieces } },
            virt_text_pos = "inline",
            hl_mode = "combine",
            right_gravity = false,
            undo_restore = false,
          })
        end
        at = line:find(KHMER, e + 1)
      end
    end
  end
end

local function attach(buf)
  if vim.bo[buf].buftype == "terminal" then
    return false
  end
  local count = vim.api.nvim_buf_line_count(buf)
  local done = {}
  for i = 1, count do
    done[i] = false
  end
  local ok = vim.api.nvim_buf_attach(buf, false, {
    on_lines = function(_, _, _, first, last, new_last)
      local d = buffers[buf]
      if not d then
        return true
      end
      local n, move = #d, new_last - last
      if move ~= 0 then
        table.move(d, last + 1, n, new_last + 1)
        for i = n + move + 1, n do
          d[i] = nil
        end
      end
      -- one more line: the marks of deleted lines move there
      for i = first + 1, math.min(new_last + 1, n + move) do
        d[i] = false
      end
    end,
    on_reload = function()
      buffers[buf] = nil
      return true
    end,
    on_detach = function()
      buffers[buf] = nil
    end,
  })
  return ok and done or false
end

-- Only the terminal needs this; graphical Neovims join Khmer themselves.
local in_terminal
local function check_ui()
  in_terminal = false
  for _, ui in ipairs(vim.api.nvim_list_uis()) do
    in_terminal = in_terminal or ui.stdout_tty == true
  end
end
local events = vim.api.nvim_create_augroup("khmer-font", {})
vim.api.nvim_create_autocmd({ "UIEnter", "UILeave" }, { group = events, callback = check_ui })

-- Neovim turns on counting by letter groups when the terminal says that it can. It does not ask
-- Apple's Terminal, and on a busy computer it draws before the answer comes. khmer-font can
-- always do it, so turn it on now and draw what is already there again.
vim.api.nvim_create_autocmd({ "UIEnter", "VimResume" }, {
  group = events,
  callback = function()
    if not in_terminal then
      return
    end
    if vim.api.nvim_ui_send then
      vim.api.nvim_ui_send("\27[?2027h")
    else
      vim.fn.chansend(vim.v.stderr, "\27[?2027h")
    end
    vim.schedule(function()
      vim.cmd("mode")
    end)
  end,
})

-- When a stacked letter arrives quickly in the command line, Neovim first sends its parts as
-- columns of their own, and nothing can tell them from one joined group. Draw all again;
-- khmer-font sends only what really changed, so this does not flicker.
vim.api.nvim_create_autocmd("CmdlineChanged", {
  group = events,
  callback = function()
    if in_terminal and vim.fn.getcmdline():find("\225\159\146") then
      vim.schedule(function()
        if vim.fn.getcmdtype() ~= "" then
          vim.cmd("mode")
        end
      end)
    end
  end,
})

vim.api.nvim_set_decoration_provider(ns, {
  on_start = function()
    if in_terminal == nil then
      check_ui()
    end
    if not in_terminal then
      return false
    end
    for _, win in ipairs(vim.api.nvim_tabpage_list_wins(0)) do
      local buf = vim.api.nvim_win_get_buf(win)
      local done = buffers[buf]
      if done == nil then
        done = attach(buf)
        buffers[buf] = done
      end
      if done then
        local top, bottom = vim.fn.line("w0", win), vim.fn.line("w$", win)
        bottom = math.max(bottom, top + vim.api.nvim_win_get_height(win))
        prepare(buf, done, math.max(top - 1 - MARGIN, 0), math.min(bottom + MARGIN, #done))
      end
    end
    return false
  end,
})
