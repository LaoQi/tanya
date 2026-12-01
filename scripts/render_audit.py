#!/usr/bin/env python3
"""tanya 输出侧渲染审计：内置 mock LLM + pty 驱动 + VT 回放 + 不变量断言。

判定口径（与 docs/design.md《测试》的"pty 目视模板"互补，这里是自动化的那部分）：
  1. overwrite      写入非空白单元格（后面画到前面的文本上）
  2. region_scroll  只在滚动区（DECSTBM 子区）内滚动 —— 子进程留下滚动区的典型症状
  3. cu_clamped     相对上移超过光标所在行（会被视口夹到顶行 → 整块从屏幕顶部重画）
  4. autowrap_off / cursor_hidden / margins_set / alt_screen_on / sgr_open  结束时的终端状态

诊断计数（不断言，仅报告）：cursor_restore —— 光标被终端的保存槽“恢复”且位置确实跳变，
且该槽在本回放中从未被写过（= 陈旧槽值被恢复，裸发 `DECRST 1049` 的典型症状）。被
`DECSC` 或 `1049h` 写过的槽被恢复属预期，不计数。槽按屏索引（xterm `sc[whichBuf]`：主屏
槽 0、备用屏槽 1），故备用屏里发的 `DECSC` 写的是备用屏槽，保护不到只读主屏槽的 `DECRST 1049`。

场景 want 语义：
  clean  全部不变量必须为 0/off（回归门）
  leak   期望出现 expect 列出的违反项（已知缺口或已裁定的行为差异，见 docs/cursor-anchor-follow.md）
  note   只报告不断言（内容层面的已知限制）

DECSTBM 建模按真实终端实测：光标一律被 home 到绝对 (1,1)（区外/区内同，比 xterm 的「夹到上边界」
更狠）。子进程一设区，借出前的锚点位置就丢了。

终端释放序（`ctty` 原语，见 `docs/ctty.md`）：`SaveCursor`（借出前存一次，供复位串里的 `?1049l`
恢复）→ 子进程 → `SaveCursor`（2026-10-10 跟随改动：把归位点改写为子进程留下的位置）→ `ResetModes`
→ `RestoreCursor`；复位串内不自包 DECSC/DECRC（否则会覆盖调用方的存档槽）。回归门：
`clean-alt-screen-exit` / `clean-tty-modes` / `clean-interactive-release` / `clean-interactive-short` /
`clean-interactive-long`——去掉存档、跟随重存或归位任一步即变红。`leak-tty-cup` /
`leak-tty-scrollregion` 是跟随改动的既定代价：子进程只挪光标/设滚动区且不复位时，tanya 会从子进程
留下的位置续写并覆盖屏幕上方内容；收口需 DSR 判据（方案留档、未实施）。

用法：make build && python3 scripts/render_audit.py
      [--only NAME]        只跑一个场景
      [--dump NAME]        打印该场景回放后的屏幕
      [--raw DIR]          把每个场景的原始 pty 抓流写到 DIR（排查断言用）
      [--cols N --rows M]  终端尺寸（默认 100x32）
"""
import argparse
import fcntl
import json
import os
import pty
import re
import select
import shutil
import signal
import socket
import struct
import sys
import tempfile
import termios
import threading
import time
import unicodedata
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

REPO = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
TURN_SEP = "\u2500\u2500\u2500\u2500"

# ---------------------------------------------------------------- VT 回放

def char_width(ch):
    if unicodedata.combining(ch):
        return 0
    return 2 if unicodedata.east_asian_width(ch) in ("W", "F") else 1


def _line_span(line):
    return sum(char_width(ch) for ch in line) + 1


class VT:
    def __init__(self, cols, rows):
        self.cols, self.rows = cols, rows
        self.grid = [[" "] * cols for _ in range(rows)]
        self.row = self.col = 0
        self.scrollback = []
        self.top, self.bottom = 0, rows - 1
        self.wrap_pending = False
        self.autowrap = True
        self.cursor_visible = True
        self.alt = False
        self.saved_alt = None
        self.saved_slots = [(0, 0, False), (0, 0, False)]
        self.slot_owner = [None, None]
        self.sgr_open = False
        self.prev_was_erase = False
        self.events = {"overwrite": 0, "region_scroll": 0, "cu_clamped": 0}
        self.samples = []

    def note(self, kind, detail=""):
        self.events[kind] = self.events.get(kind, 0) + 1
        if len(self.samples) < 40:
            self.samples.append((kind, detail, self.row, self.col))

    def _blank(self, r):
        self.grid[r] = [" "] * self.cols

    def _scroll(self):
        if self.top == 0 and self.bottom == self.rows - 1:
            self.scrollback.append("".join(self.grid[0]).rstrip())
            self.grid.pop(0)
            self.grid.append([" "] * self.cols)
            return
        self.note("region_scroll", "rows %d-%d" % (self.top, self.bottom))
        self.grid.pop(self.top)
        self.grid.insert(self.bottom, [" "] * self.cols)

    def _down(self):
        if self.row >= self.bottom:
            self._scroll()
        elif self.row + 1 < self.rows:
            self.row += 1

    def put(self, ch):
        w = char_width(ch)
        if w == 0:
            return
        if self.wrap_pending:
            self.col = 0
            self._down()
            self.wrap_pending = False
        if not self.autowrap and self.col + w > self.cols:
            self.note("overwrite", "无自动换行时超宽写入 %r" % ch)
            self.col = self.cols - w
        if self.col + w > self.cols:
            self.col = 0
            self._down()
        if self.grid[self.row][self.col] != " ":
            self.note("overwrite", "row=%d col=%d %r → %r" % (self.row, self.col, self.grid[self.row][self.col], ch))
        self.grid[self.row][self.col] = ch
        for k in range(1, w):
            if self.col + k < self.cols:
                self.grid[self.row][self.col + k] = ""
        if self.col + w >= self.cols:
            self.wrap_pending = self.autowrap
            if not self.autowrap:
                self.col = self.cols - w
            else:
                self.col = self.cols - w
        else:
            self.col += w

    def erase_line(self, mode):
        if mode == 0:
            for c in range(self.col, self.cols):
                self.grid[self.row][c] = " "
        elif mode == 1:
            for c in range(0, self.col + 1):
                self.grid[self.row][c] = " "
        else:
            self._blank(self.row)

    def erase_display(self, mode):
        if mode == 0:
            self.erase_line(0)
            for r in range(self.row + 1, self.rows):
                self._blank(r)
        elif mode == 1:
            for r in range(0, self.row):
                self._blank(r)
            self.erase_line(1)
        else:
            for r in range(self.rows):
                self._blank(r)

    def slot_index(self):
        return 1 if self.alt else 0

    def save_slot(self, owner):
        idx = self.slot_index()
        self.saved_slots[idx] = (self.row, self.col, self.sgr_open)
        self.slot_owner[idx] = owner

    def restore_slot(self):
        idx = self.slot_index()
        r, c, sgr = self.saved_slots[idx]
        r, c = min(self.rows - 1, max(0, r)), min(self.cols - 1, max(0, c))
        if (r, c) != (self.row, self.col) and self.slot_owner[idx] is None:
            self.note("cursor_restore", "(%d,%d) → (%d,%d)" % (self.row, self.col, r, c))
        self.row, self.col, self.sgr_open = r, c, sgr
        self.wrap_pending = False

    def _switch_alt(self, on, save_cursor, restore_cursor):
        if on and not self.alt:
            self.saved_alt = ([list(r) for r in self.grid], self.row, self.col)
            if save_cursor:
                self.save_slot("1049")
            self.alt = True
            for r in range(self.rows):
                self._blank(r)
            self.row = self.col = 0
        elif not on:
            if self.alt and self.saved_alt:
                grid, r, c = self.saved_alt
                self.grid = grid
                self.row, self.col = r, c
                self.saved_alt = None
            self.alt = False
            if restore_cursor:
                self.restore_slot()

    CSI_RE = re.compile(r"\x1b\[([0-9;?]*)([ -/]*)([@-~])")

    def feed(self, data):
        i, n = 0, len(data)
        while i < n:
            ch = data[i]
            if ch == "\x1b":
                m = self.CSI_RE.match(data, i)
                if m:
                    params, inter, final = m.group(1), m.group(2), m.group(3)
                    self.csi(params, final)
                    # 紧跟在擦除之后的相对上移属于「逐行擦到顶」的收尾动作：读到顶行即停，
                    # 被夹到 (0,0) 是预期行为，不算 cu_clamped（那条判据针对的是「上移量算错、
                    # 整块从屏幕顶部重画」）。
                    self.prev_was_erase = final in ("J", "K")
                    i = m.end()
                    continue
                m2 = re.match(r"\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)", data[i:])
                if m2:
                    i += m2.end()
                    continue
                m3 = re.match(r"\x1b[()][0-9A-Za-z]", data[i:])
                if m3:
                    i += m3.end()
                    continue
                if i + 1 < n and data[i + 1] in "78":
                    if data[i + 1] == "7":
                        self.save_slot("decsc")
                    else:
                        self.restore_slot()
                    self.wrap_pending = False
                i += 2
                continue
            if ch == "\r":
                self.col = 0
                self.wrap_pending = False
                self.prev_was_erase = False
            elif ch == "\n":
                self._down()
                self.wrap_pending = False
            elif ch == "\b":
                self.col = max(0, self.col - 1)
                self.wrap_pending = False
            elif ch == "\t":
                self.col = min(self.cols - 1, (self.col // 8 + 1) * 8)
                self.wrap_pending = False
            elif ch in ("\x07", "\x00"):
                pass
            elif ch < " " or ch == "\x7f":
                pass
            elif ch == "\x0b" or ch == "\x0c":
                self._down()
            else:
                self.put(ch)
                self.prev_was_erase = False
            i += 1

    def csi(self, params, final):
        nums = [int(p) for p in params.lstrip("?").split(";") if p.isdigit()]
        first = nums[0] if nums else 0
        if final == "A":
            k = first or 1
            if k > self.row and not self.prev_was_erase:
                self.note("cu_clamped", "上移 %d 行但光标在 %d 行" % (k, self.row))
            self.row = max(0, self.row - k)
            self.wrap_pending = False
        elif final == "B":
            self.row = min(self.rows - 1, self.row + (first or 1))
            self.wrap_pending = False
        elif final == "C":
            self.col = min(self.cols - 1, self.col + (first or 1))
            self.wrap_pending = False
        elif final == "D":
            self.col = max(0, self.col - (first or 1))
            self.wrap_pending = False
        elif final == "E":
            self.col = 0
            self.row = min(self.rows - 1, self.row + (first or 1))
        elif final == "F":
            self.col = 0
            self.row = max(0, self.row - (first or 1))
        elif final == "G":
            self.col = min(self.cols - 1, max(0, (first or 1) - 1))
        elif final == "H" or final == "f":
            r = (nums[0] if len(nums) > 0 else 1) - 1
            c = (nums[1] if len(nums) > 1 else 1) - 1
            self.row, self.col = min(self.rows - 1, max(0, r)), min(self.cols - 1, max(0, c))
            self.wrap_pending = False
        elif final == "J":
            self.erase_display(first)
        elif final == "K":
            self.erase_line(first)
        elif final == "r":
            t = (nums[0] if len(nums) > 0 else 1) - 1
            b = (nums[1] if len(nums) > 1 else self.rows) - 1
            if 0 <= t < b < self.rows:
                self.top, self.bottom = t, b
            else:
                self.top, self.bottom = 0, self.rows - 1
            # DECSTBM 把光标 home 到绝对 (1,1)：2026-09-16 在真实终端（51x75 SSH、
            # DA1 ?64;…）用 DSR 逐点实测，光标在区外下方(51)、区内(22)、区外上方(5) 三种
            # 起点设区后一律读到 1;1（xterm 的「夹到上边界」也比这温和）。取实测行为建模——
            # 子进程一设区，锚点前的光标位置就没了，这正是「块体从顶部覆盖」的成因。
            self.row, self.col = 0, 0
            self.wrap_pending = False
        elif final == "h" or final == "l":
            on = final == "h"
            if params.startswith("?"):
                for p in nums:
                    if p == 7:
                        self.autowrap = on
                    elif p == 25:
                        self.cursor_visible = on
                    elif p == 47 or p == 1047:
                        self._switch_alt(on, False, False)
                    elif p == 1049:
                        self._switch_alt(on, True, True)
        elif final == "m":
            seq = nums or [0]
            if 0 in seq and len(seq) == 1:
                self.sgr_open = False
            else:
                self.sgr_open = True

    def resize(self, cols, rows):
        """按新尺寸重排整屏，模拟会重排已排版内容的终端（tmux / xterm 系 / kitty / VTE…）。

        模型：scrollback + 屏上各行去掉尾部空白后按新列宽重新折行，取末尾 rows 行进屏幕、
        其余进 scrollback（= 真实终端「内容整体上移、底部补空行」）。光标用「光标前的显示
        列数」这一单调量换算新坐标，重排前后指向同一处文本。

        刻意只建模「会重排」这一支：本审计断言的是重排终端上的干净程度（tmux/iTerm2/kitty/
        WezTerm/VTE 系/Windows Terminal 均如此）；不重排的终端上变窄会多擦掉块上方 1–2 行，
        属已裁定代价，见 docs/design.md《终端输入》。
        """
        if cols <= 0 or rows <= 0 or (cols == self.cols and rows == self.rows):
            return
        screen = ["".join(c for c in r if c != "") for r in self.grid]
        logical = [l.rstrip() for l in list(self.scrollback) + screen]
        # 光标前累计的显示列（每行之间 +1 计换行）
        cursor_cells = sum(_line_span(l) for l in logical[: self.row])
        cursor_cells += sum(char_width(ch) for ch in screen[self.row][: self.col])
        reflowed = []
        for line in logical:
            buf, w = "", 0
            for ch in line:
                cw = char_width(ch)
                if w + cw > cols and buf:
                    reflowed.append(buf)
                    buf, w = "", 0
                buf += ch
                w += cw
            reflowed.append(buf)
        # 光标落在重排后的哪一行哪一列
        new_row, new_col, off = 0, 0, 0
        for idx, line in enumerate(reflowed):
            width = sum(char_width(ch) for ch in line)
            if off <= cursor_cells <= off + width:
                acc, col = off, 0
                for ch in line:
                    if acc >= cursor_cells:
                        break
                    acc += char_width(ch)
                    col += char_width(ch)
                new_row, new_col = idx, min(cols - 1, col)
                break
            off += _line_span(line)
        else:
            new_row = max(0, len(reflowed) - 1)
            new_col = max(0, min(cols - 1, cols - 1))
        shift = max(0, len(reflowed) - rows)
        self.cols, self.rows = cols, rows
        self.grid = [[" "] * cols for _ in range(rows)]
        self.scrollback = reflowed[:shift]
        for r, line in enumerate(reflowed[shift:]):
            for c, ch in enumerate(line[:cols]):
                self.grid[r][c] = ch
        self.row = max(0, min(rows - 1, new_row - shift))
        self.col = new_col
        self.top, self.bottom = 0, rows - 1
        self.wrap_pending = False

    def dump(self, tail_only=False):
        lines = [] if tail_only else list(self.scrollback)
        for r in self.grid:
            lines.append("".join(c for c in r if c != "").rstrip())
        return "\n".join(lines)

    def state(self):
        return {
            "autowrap_off": not self.autowrap,
            "cursor_hidden": not self.cursor_visible,
            "margins_set": not (self.top == 0 and self.bottom == self.rows - 1),
            "alt_screen_on": self.alt,
            "sgr_open": self.sgr_open,
        }

# ---------------------------------------------------------------- mock LLM

class MockLLM:
    def __init__(self, steps):
        self.steps = list(steps)
        self.requests = []
        outer = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *a):
                pass

            def do_POST(self):
                length = int(self.headers.get("Content-Length", 0))
                body = self.rfile.read(length)
                try:
                    outer.requests.append(json.loads(body or b"{}"))
                except ValueError:
                    outer.requests.append({})
                if not self.path.endswith("/responses") or not outer.steps:
                    self.send_error(500, "no more steps")
                    return
                step = outer.steps.pop(0)
                self.send_response(200)
                self.send_header("Content-Type", "text/event-stream")
                self.send_header("Connection", "close")
                self.end_headers()
                for chunk in outer.sse(step):
                    self.wfile.write(chunk.encode())
                    self.wfile.flush()
                    d = step.get("delay", SSE_DELAY)
                    if d > 0:
                        time.sleep(d)
                self.wfile.write(b"data: [DONE]\n\n")
                self.wfile.flush()

            do_GET = do_POST

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.port = self.server.socket.getsockname()[1]
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()

    @staticmethod
    def sse(step):
        out = []

        def send(event, payload):
            payload["type"] = event
            out.append("event: %s\ndata: %s\n\n" % (event, json.dumps(payload, ensure_ascii=False)))

        if step.get("reasoning"):
            send("response.reasoning_text.delta", {"delta": step["reasoning"]})
        for piece in step.get("reasoning_deltas") or []:
            send("response.reasoning_text.delta", {"delta": piece})
        for piece in step.get("chunks") or ([step["content"]] if step.get("content") else []):
            send("response.output_text.delta", {"delta": piece})
        output = []
        if step.get("content"):
            output.append({"type": "message", "role": "assistant",
                           "content": [{"type": "output_text", "text": step["content"]}]})
        for idx, call in enumerate(step.get("tool_calls") or []):
            call_id = call.get("id") or "call_%d" % (idx + 1)
            args = call["args"]
            send("response.output_item.added", {"item": {
                "type": "function_call", "id": "fc_" + call_id, "call_id": call_id,
                "name": call["name"], "arguments": ""}})
            for i in range(0, len(args), 24):
                send("response.function_call_arguments.delta", {
                    "item_id": "fc_" + call_id, "delta": args[i:i + 24]})
            output.append({"type": "function_call", "id": "fc_" + call_id, "call_id": call_id,
                           "name": call["name"], "arguments": args})
        send("response.completed", {"response": {"output": output, "status": "completed",
              "usage": {"input_tokens": 100, "output_tokens": 20, "total_tokens": 120}}})
        return out

SSE_DELAY = 0.0

# ---------------------------------------------------------------- pty 驱动

def run_inputs(fd, inputs, buf, cols, rows):
    """逐步执行输入脚本，记下每次改尺寸时已捕获输出的字节偏移。

    返回 marks = [(byte_offset, cols, rows)]。**不切分输出流**：在任意字节位置切分会把
    多字节字符与转义序列劈断，回放时按整条流 + 偏移标记处理（见 replay_stream）。

    改尺寸前先把已产出的字节排空，使标记尽量落在「上一个输出完整收尾」的位置。
    """
    marks = []
    for item in inputs:
        if "resize" in item:
            drain_idle(fd, buf)
            c, r = item["resize"]
            marks.append((len(buf), c, r))
            fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", r, c, 0, 0))
            time.sleep(item.get("wait", 0.8))
        else:
            os.write(fd, item["data"].encode())
            time.sleep(item.get("wait", 0.6))
    return marks


def drain_idle(fd, buf, idle=0.12, cap=0.8):
    """把当前可读的输出读进 buf，直到连续 idle 秒无输出或累计 cap 秒。"""
    end = time.time() + cap
    last = time.time()
    while time.time() < end:
        rr, _, _ = select.select([fd], [], [], 0.05)
        if not rr:
            if time.time() - last >= idle:
                return
            continue
        try:
            data = os.read(fd, 65536)
        except OSError:
            return
        if not data:
            return
        buf += data
        last = time.time()


def drive(binary, cfg_path, cwd, cols, rows, prompts, timeout, inputs=None):
    pid, fd = pty.fork()
    if pid == 0:
        os.chdir(cwd)
        os.environ["TERM"] = "xterm-256color"
        os.environ.pop("NO_COLOR", None)
        os.execv(binary, [binary, "-n", "-c", cfg_path])
        os._exit(127)
    fcntl.ioctl(fd, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    buf = bytearray()
    sent = 0
    mark = 0
    deadline = time.time() + timeout
    last_out = time.time()
    if inputs is not None:
        time.sleep(0.7)
        marks = run_inputs(fd, inputs, buf, cols, rows)
        while time.time() < deadline:
            r, _, _ = select.select([fd], [], [], 0.1)
            if not r:
                if time.time() - last_out > 1.5:
                    break
                continue
            try:
                data = os.read(fd, 65536)
            except OSError:
                break
            if not data:
                break
            buf += data
            last_out = time.time()
        try:
            os.write(fd, b"exit\n")
        except OSError:
            pass
        time.sleep(0.4)
        try:
            while True:
                r, _, _ = select.select([fd], [], [], 0.2)
                if not r:
                    break
                if not os.read(fd, 65536):
                    break
        except OSError:
            pass
        try:
            os.kill(pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        os.waitpid(pid, 0)
        os.close(fd)
        return bytes(buf), marks
    while time.time() < deadline:
        r, _, _ = select.select([fd], [], [], 0.1)
        if r:
            try:
                data = os.read(fd, 65536)
            except OSError:
                break
            if not data:
                break
            buf += data
            last_out = time.time()
        text = buf.decode("utf-8", "replace")
        quiet = time.time() - last_out
        if sent < len(prompts):
            ready = quiet > 0.35 if sent == 0 else (TURN_SEP in text[mark:] and quiet > 0.3)
            if ready:
                os.write(fd, prompts[sent].encode())
                sent += 1
                mark = len(text)
        elif quiet > 0.6:
            break
    try:
        os.write(fd, b"exit\n")
    except OSError:
        pass
    end = time.time() + 3
    while time.time() < end:
        r, _, _ = select.select([fd], [], [], 0.1)
        if not r:
            continue
        try:
            data = os.read(fd, 65536)
        except OSError:
            break
        if not data:
            break
        buf += data
    try:
        os.kill(pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    os.waitpid(pid, 0)
    os.close(fd)
    return bytes(buf), []

# ---------------------------------------------------------------- 场景

def sh(command):
    return json.dumps({"command": command}, ensure_ascii=False)


def shi(command):
    return json.dumps({"command": command, "interactive": True}, ensure_ascii=False)


def sh_raw(command):
    """构造内层含真控制字符的 arguments：模拟模型把含 ANSI 的内容原样嵌进工具参数（不经内层 JSON 转义）。"""
    return '{"command": "%s"}' % command


SCENARIOS = [
    {
        "name": "clean-markdown",
        "want": "clean",
        "prompt": "输出一段 markdown：二级标题 + 两项列表 + 一段 go 代码块\n",
        "steps": [{"content": "## 标题\n\n- 第一项\n- 第二项\n\n```go\nfmt.Println(\"hi\")\n```\n"}],
        "screen_has": ["标题", "第一项", "第二项", "fmt.Println"],
    },
    {
        "name": "clean-tool-timeout",
        "want": "clean",
        "prompt": "用 run_shell 跑一条命令并显式指定超时\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell",
                             "args": json.dumps({"command": "echo timeout-demo", "timeout": 90}, ensure_ascii=False)}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["▸ vbash$", "timeout: 90s", "timeout-demo"],
    },
    {
        "name": "clean-tool-short",
        "want": "clean",
        "prompt": "用 run_shell 跑一条两条 echo 的命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": sh("echo alpha; echo beta")}]},
            {"content": "命令输出 alpha 与 beta 两行。\n"},
        ],
        "screen_has": ["▸ vbash$", "alpha", "beta", "exit 0"],
    },
    {
        "name": "clean-tool-builtin-args",
        "want": "clean",
        "prompt": "用 get_env 取几个环境变量，再用 calc 算一道题\n",
        "steps": [
            {"tool_calls": [{"name": "get_env", "args": json.dumps({"names": ["HOME", "PATH"]}, ensure_ascii=False)}]},
            {"tool_calls": [{"name": "calc", "args": json.dumps({"expression": "(1+2)*3/4"}, ensure_ascii=False)}]},
            {"content": "环境变量与计算结果如上。\n"},
        ],
        "screen_has": ["▸ get_env names: HOME, PATH", "▸ calc expression: (1+2)*3/4"],
    },
    {
        "name": "clean-tool-longlines",
        "want": "clean",
        "prompt": "用 run_shell 跑一条输出很多行的命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": sh("seq 1 30; printf 'L%.0s' $(seq 1 300); echo")}]},
            {"content": "输出被截断显示，状态行给出总行数。\n"},
        ],
        "screen_has": ["▸ vbash$", "共 31 行", "exit 0"],
    },
    {
        "name": "leak-tty-scrollregion",
        "want": "leak",
        "expect": ["overwrite"],
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell",
                             "args": sh("printf '\\033[20;24r' > /dev/tty; seq 1 12")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["exit 0"],
    },
    {
        "name": "clean-tty-modes",
        "want": "clean",
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": sh("printf '\\033[?7l\\033[?25l' > /dev/tty")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["▸ vbash$"],
    },
    {
        "name": "clean-reasoning-toggle",
        "want": "clean",
        "inputs": [
            {"data": "你好\n", "wait": 1.0},
            {"data": "\x0f", "wait": 1.2},
            {"data": "exit\n", "wait": 0.5},
        ],
        "steps": [
            {"reasoning_deltas": ["先想一步", "再想两步", "然后归纳", "得出结论"],
             "delay": 0.25, "content": "回答完毕。\n"},
        ],
        "screen_has": ["─── 思考", "先想一步", "得出结论", "思考结束", "回答完毕"],
    },
    {
        "name": "clean-interactive-short",
        "want": "clean",
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": shi("seq 1 5")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["▸ vbash$", "exit 0", "5 行"],
    },
    {
        "name": "clean-interactive-long",
        "want": "clean",
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": shi("seq 1 60")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["▸ vbash$", "exit 0", "共 60 行"],
    },
    {
        "name": "clean-interactive-release",
        "want": "clean",
        "inputs": [
            {"data": "用 run_shell 跑一条需要输入密码的命令（interactive）\n", "wait": 2.5},
            {"data": "s3cretpw\n", "wait": 1.0},
        ],
        "steps": [
            {"tool_calls": [{"name": "run_shell",
                             "args": shi("read -s -p 'Password: ' pw; echo \"len=${#pw}\"")}]},
            {"content": "已收到输入。\n"},
        ],
        # vbash 的 read 只支持 -r，其余选项（含其操作数）按既定语义静默丢弃：
        # 行被赋给首变量名 pw 之外的 'Password: '，pw 为空，恒为 len=0。
        # 本场景验证的是输入能否到达 read 与终端释放序，不是 read 的选项语义。
        "screen_has": ["▸ vbash$", "等待终端输入", "len=0", "exit 0"],
    },
    {
        "name": "clean-history-escape",
        "want": "clean",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": sh_raw("echo X\x1b[2JY")}]},
            {"content": "完成。\n"},
        ],
        "inputs": [
            {"data": "用 run_shell 跑一条命令\n", "wait": 3.5},
            {"data": "/history 2\n", "wait": 1.5},
            {"data": "exit\n", "wait": 0.5},
        ],
        "screen_has": ["→ run_shell", "echo XY"],
    },
    {
        "name": "clean-picker-escape",
        "want": "clean",
        "sessions": 3,
        "session_evil": True,
        "inputs": [
            {"data": "/load\n", "wait": 1.5},
            {"data": "q", "wait": 1.0},
        ],
        "screen_has": ["选择会话", "会话 0 标题"],
    },
    {
        "name": "clean-picker-paged",
        "want": "clean",
        "sessions": 40,
        "inputs": [
            {"data": "/load\n", "wait": 1.5},
            {"data": "\x1b[B", "wait": 0.5},
            {"data": "\x1b[B", "wait": 0.5},
            {"data": "q", "wait": 1.0},
        ],
        "screen_has": ["选择会话", "3/40", "会话 39"],
    },
    {
        "name": "clean-alt-screen-exit",
        "want": "clean",
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell",
                             "args": sh("printf '\\033[?47h\\033[3;3HALT-SCREEN' > /dev/tty; echo done")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["done"],
    },
    {
        "name": "leak-tty-cup",
        "want": "leak",
        "expect": ["overwrite"],
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell",
                             "args": sh("printf '\\033[3;7H' > /dev/tty; echo done")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["done"],
    },
    {
        # 输入行在会话内缩放后必须整体重排、不留旧块：变窄使折行行数变多时，按旧行数
        # 上移会擦不到新增的行，屏上留一份旧提示符（修复前实测 2 份，与 bash 的 1 份对照）。
        "name": "clean-resize-input",
        "want": "clean",
        "inputs": [
            {"data": "/" + "a" * 250, "wait": 0.8},
            {"resize": (56, 32), "wait": 1.2},
            {"data": "b", "wait": 0.5},
            {"data": "\n", "wait": 1.0},
            {"data": "/exit\n", "wait": 0.5},
        ],
        "steps": [
            {"content": "回答完成。"},
        ],
        # 缩放到 56 列后：旧块按新宽度重排为 5 行，必须原地擦干净再重绘——
        # 屏上只该剩一份提示符前缀；修复前会留两份（实测「两份提示符块」）。
        # 锚点取提示符固定部分 + 输入首字符，不带用量估算：`~1.8k` 这类数字随 system prompt
        # 与工作区内容增长（本仓 AGENTS.md 变长后实测已是 `~2.3k`），拿它当锚点会随内容过期，
        # 与「缩放宽度的擦除行为」这个被测对象无关。
        "screen_count": {"> /a": 1},
        "screen_has": ["回答完成"],
    },
    {
        # 选择器在会话内缩放：改尺寸时按「旧块在新宽度下的重排高度」擦除再重绘。
        # 修复前走的是「放弃锚点另起一块」，旧块留在屏上（实测两份菜单）。
        "name": "clean-resize-picker",
        "want": "clean",
        "sessions": 12,
        "inputs": [
            {"data": "/load\n", "wait": 1.5},
            {"resize": (62, 24), "wait": 1.2},
            {"data": "\x1b[B", "wait": 0.5},
            {"data": "q", "wait": 0.8},
            {"data": "exit\n", "wait": 0.5},
        ],
        # 只该剩一份菜单：修复前（放弃锚点另起一块）屏上会留两份「选择会话」标题。
        "screen_count": {"选择会话": 1},
        "screen_has": ["20260901-"],
    },
    {
        "name": "note-partial-line",
        "want": "note",
        "prompt": "用 run_shell 跑一条命令\n",
        "steps": [
            {"tool_calls": [{"name": "run_shell", "args": sh("printf 'LEAK-PARTIAL' > /dev/tty")}]},
            {"content": "命令已执行。\n"},
        ],
        "screen_has": ["LEAK-PARTIAL"],
    },
]

DIAGNOSTIC = ("cursor_restore",)

# ---------------------------------------------------------------- 主流程

def replay(text, cols, rows):
    vt = VT(cols, rows)
    vt.feed(text)
    return vt


def replay_stream(raw, marks, cols, rows):
    """按整条原始流回放，并在 marks 指定的字节偏移处插入尺寸变化。

    偏移处先对 VT 重排（模拟终端的 reflow），再继续 feed 后续字节——顺序与真实终端一致。
    按整条流处理是有意的：在字节层切分会劈断多字节字符与 SGR 序列。
    """
    vt = VT(cols, rows)
    pos = 0
    for offset, c, r in marks:
        if offset > pos:
            vt.feed(raw[pos:offset].decode("utf-8", "replace"))
            pos = offset
        vt.resize(c, r)
    vt.feed(raw[pos:].decode("utf-8", "replace"))
    return vt


def seed_sessions(tmp, count, evil=False):
    sess = os.path.join(tmp, ".tanya", "sessions")
    os.makedirs(sess, exist_ok=True)
    for i in range(count):
        name = "20260901-%06d.jsonl" % (i * 7)
        summary = "会话 %d\x1b[2J 标题" % i if evil else "会话 %d 的测试标题" % i
        with open(os.path.join(sess, name), "w", encoding="utf-8") as f:
            f.write(json.dumps({"role": "user", "content": summary}, ensure_ascii=False) + "\n")
            f.write(json.dumps({"role": "assistant", "content": "ok"}, ensure_ascii=False) + "\n")


def run_case(binary, case, cols, rows, timeout, dump, raw_dir=""):
    steps = [dict(s) for s in case.get("steps", [])]
    llm = MockLLM(steps)
    tmp = tempfile.mkdtemp(prefix="tanya-audit-")
    if case.get("sessions"):
        seed_sessions(tmp, case["sessions"], evil=case.get("session_evil", False))
    cfg = os.path.join(tmp, "config.yaml")
    with open(cfg, "w", encoding="utf-8") as f:
        f.write("base_url: http://127.0.0.1:%d/v1\napi_key: probe\napi_protocol: responses\n"
                "model: probe\ncolors: auto\nsession_mode: local\n" % llm.port)
    try:
        raw_bytes, marks = drive(binary, cfg, tmp, cols, rows, [case.get("prompt", "")], timeout,
                                 inputs=case.get("inputs"))
    finally:
        llm.close()
        shutil.rmtree(tmp, ignore_errors=True)
    raw = raw_bytes.decode("utf-8", "replace")
    if raw_dir:
        os.makedirs(raw_dir, exist_ok=True)
        with open(os.path.join(raw_dir, case["name"] + ".raw"), "w", encoding="utf-8") as f:
            f.write(raw)
    vt = replay_stream(raw_bytes, marks, cols, rows)
    state = vt.state()
    viol = {k: v for k, v in vt.events.items() if v and k not in DIAGNOSTIC}
    diag = {k: v for k, v in vt.events.items() if v and k in DIAGNOSTIC}
    viol.update({k: v for k, v in state.items() if v})
    screen = vt.dump()
    missing = [s for s in case.get("screen_has", []) if s not in screen]
    for needle, want in case.get("screen_count", {}).items():
        got = screen.count(needle)
        if got != want:
            missing.append("%r 出现 %d 次（应为 %d）" % (needle, got, want))
    if dump:
        print("=" * 20, case["name"], "=" * 20)
        print(vt.dump())
    ok, why = verdict(case, viol, missing, raw)
    return ok, viol, missing, len(raw), why, vt.samples, diag


def verdict(case, viol, missing, raw):
    want = case["want"]
    if missing:
        return False, "屏幕缺少预期文本: %s" % missing
    if want == "clean":
        if viol:
            return False, "违反不变量: %s" % viol
        return True, "干净"
    if want == "leak":
        absent = [k for k in case.get("expect", []) if not viol.get(k)]
        if absent:
            return False, "未复现已知缺口: %s（全部计数 %s）" % (absent, viol or "无")
        return True, "已复现已知缺口: %s" % {k: viol[k] for k in case.get("expect", [])}
    return True, "仅报告: %s" % (viol or "无异常")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--bin", default=os.path.join(REPO, "tanya"))
    ap.add_argument("--only", default="")
    ap.add_argument("--dump", default="")
    ap.add_argument("--cols", type=int, default=100)
    ap.add_argument("--rows", type=int, default=32)
    ap.add_argument("--timeout", type=float, default=40)
    ap.add_argument("--raw", default="", metavar="DIR", help="把每个场景的原始 pty 抓流写入该目录")
    ap.add_argument("--sse-delay", type=float, default=0, help="每个 SSE chunk 之间的间隔秒数（模拟流式节奏）")
    args = ap.parse_args()

    global SSE_DELAY
    SSE_DELAY = args.sse_delay

    if not os.path.exists(args.bin):
        sys.exit("缺少 %s，先 make build" % args.bin)

    cases = [c for c in SCENARIOS if not args.only or c["name"] == args.only]
    if not cases:
        sys.exit("没有匹配的场景: %s" % args.only)
    fails = []
    print("tanya 输出侧渲染审计  %dx%d  %s" % (args.cols, args.rows, args.bin))
    for case in cases:
        ok, viol, missing, nbytes, why, samples, diag = run_case(
            args.bin, case, args.cols, args.rows, args.timeout, args.dump == case["name"], args.raw)
        tag = {"clean": "clean", "leak": "leak", "note": "note "}[case["want"]]
        print("  %-22s %-5s %s  %s" % (case["name"], tag, "PASS" if ok else "FAIL", why))
        if not ok:
            fails.append(case["name"])
        if viol:
            print("       不变量: %s" % viol)
            for kind, detail, row, col in samples[:3]:
                print("         · %s @row=%d col=%d %s" % (kind, row, col, detail))
        if diag:
            print("       诊断: %s" % diag)
    if fails:
        print("失败: %s" % ", ".join(fails))
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
