// Copyright 2011 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE-Go file.

//go:build !coraza.disabled_operators.rx

package operators

import (
	"math"
	"regexp"
	"regexp/syntax"
	"strings"
	"sync"
	"unicode/utf8"
)

// 仅为 @rx 的字符串查询实现 Go 1.27.5 src/regexp/exec.go 的左端优先 NFA。
// 解析、指令生成和 Unicode 匹配仍使用 regexp/syntax。
type rxMatcher interface {
	MatchString(string) bool
	FindStringSubmatchIndex(string) []int
	String() string
}

// 短规则只挑可能含三位数以上重复次数的候选，避免为常见的 {1,3}
// 等小范围重复编译两遍。语法和实际展开大小仍由标准库判断。
func rxMayExpand(expr string) bool {
	for {
		_, rest, ok := strings.Cut(expr, "{")
		if !ok {
			return false
		}
		count, tail, ok := strings.Cut(rest, "}")
		if !ok {
			return false
		}
		lo, hi, _ := strings.Cut(count, ",")
		if len(lo) > 0 && lo[0] >= '0' && lo[0] <= '9' && (len(lo) >= 3 || len(hi) >= 3) {
			return true
		}
		expr = tail
	}
}

func compileRX(expr string) (rxMatcher, error) {
	// Go 1.27.5 regexp/backtrack.go 只对至多 500 条指令的程序启用回溯。
	// 纯字面量另有开头的失败指令和结尾的匹配指令。
	const maxBacktrack = 500
	if len(expr) <= maxBacktrack-2 && !rxMayExpand(expr) {
		return regexp.Compile(expr)
	}
	tree, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil, err
	}
	nsub := tree.MaxCap()
	tree = tree.Simplify()
	prog, err := syntax.Compile(tree)
	if err != nil {
		return nil, err
	}
	// regexp/onepass.go 只考虑少于 1000 条指令且以文本起始断言
	// 开头的程序。保留这类候选，让标准库选择执行方式。
	n := len(prog.Inst)
	first := &prog.Inst[prog.Start]
	if n <= maxBacktrack || uint64(n) > math.MaxUint32 ||
		(n < 1000 && first.Op == syntax.InstEmptyWidth && syntax.EmptyOp(first.Arg)&syntax.EmptyBeginText != 0) {
		return regexp.Compile(expr)
	}

	prefix, _ := prog.Prefix()
	re := &rxNFA{
		expr: expr, prefix: prefix, start: uint32(prog.Start), cond: prog.StartCond(),
		minBytes: minLen(tree), slots: prog.NumCap, resultLen: 2 * (nsub + 1),
		inst: make([]rxInst, len(prog.Inst)),
	}
	if !re.pack(prog) {
		return regexp.Compile(expr)
	}
	return re, nil
}

type rxNFA struct {
	expr, prefix               string
	start                      uint32
	cond                       syntax.EmptyOp
	minBytes, slots, resultLen int
	inst                       []rxInst
	chars                      []rune
}

// 每条指令 12 字节且无指针。字面量直接放在 arg 中，字符类的 arg
// 指向本程序的字符表，避免保留语法树节点及其切片的多余容量。
type rxInst struct {
	out, arg uint32
	size     uint16
	op       syntax.InstOp
	flags    uint8
}

func (re *rxNFA) pack(prog *syntax.Prog) bool {
	// 小字符类通常内容相同。大字符类只按原切片去重，避免 {n}
	// 展开后反复复制或扫描同一张 Unicode 表。
	type span struct {
		first *rune
		size  int
	}
	small := make(map[[5]rune]uint32)
	large := make(map[span]uint32)
	for k := range prog.Inst {
		src, dst := &prog.Inst[k], &re.inst[k]
		dst.op, dst.out, dst.arg = src.Op, src.Out, src.Arg
		switch src.Op {
		case syntax.InstRune1:
			dst.arg = uint32(src.Rune[0])
		case syntax.InstRune:
			n := len(src.Rune)
			if n > math.MaxUint16 || src.Arg > math.MaxUint8 || uint64(len(re.chars))+uint64(n) > math.MaxUint32 {
				return false
			}
			dst.flags, dst.size, dst.arg = uint8(src.Arg), uint16(n), uint32(len(re.chars))
			if n <= 4 {
				key := [5]rune{rune(n)}
				copy(key[1:], src.Rune)
				if off, ok := small[key]; ok {
					dst.arg = off
					continue
				}
				small[key] = dst.arg
			} else {
				key := span{&src.Rune[0], n}
				if off, ok := large[key]; ok {
					dst.arg = off
					continue
				}
				large[key] = dst.arg
			}
			re.chars = append(re.chars, src.Rune...)
		}
	}
	return true
}

func (re *rxNFA) String() string { return re.expr }

func (re *rxNFA) MatchString(s string) bool { return re.find(s, 0) != nil }

func (re *rxNFA) FindStringSubmatchIndex(s string) []int { return re.find(s, re.slots) }

type rxQueue struct {
	pcs  []uint32
	caps []int
}

func (q *rxQueue) reset() {
	q.pcs = q.pcs[:0]
	q.caps = q.caps[:0]
}

// 同一位置每条指令只保留最先到达的路径。队列仅存待匹配的指令，
// 捕获按队列顺序平铺，布尔匹配完全不复制捕获。池中不引用规则或输入。
type rxWork struct {
	seen   []uint32
	epoch  uint32
	q0, q1 rxQueue
	result []int
}

var rxWorkPool = sync.Pool{New: func() any { return new(rxWork) }}

func (re *rxNFA) find(s string, slots int) []int {
	if len(s) < re.minBytes || re.cond == ^syntax.EmptyOp(0) {
		return nil
	}
	w := rxWorkPool.Get().(*rxWork)
	if len(w.seen) < len(re.inst) {
		w.seen = make([]uint32, len(re.inst))
	}
	if cap(w.result) < slots {
		w.result = make([]int, slots)
	}
	w.result = w.result[:slots]
	for i := range w.result {
		w.result[i] = -1
	}
	var result []int
	if re.search(w, s) {
		if slots == 0 {
			result = []int{}
		} else {
			// 简化可能移除了末尾的 {0} 捕获，按原始表达式补齐下标。
			result = make([]int, re.resultLen)
			copy(result, w.result)
			for i := slots; i < len(result); i++ {
				result[i] = -1
			}
		}
	}
	// 异常大的工作区交给 GC，避免偶发大输入永久放大常用队列。
	if cap(w.seen)+cap(w.q0.pcs)+cap(w.q1.pcs) <= 32768 &&
		cap(w.q0.caps)+cap(w.q1.caps)+cap(w.result) <= 16384 {
		rxWorkPool.Put(w)
	}
	return result
}

func (w *rxWork) advance() {
	w.epoch++
	if w.epoch == 0 {
		clear(w.seen)
		w.epoch = 1
	}
}

func (re *rxNFA) search(w *rxWork, s string) bool {
	run, next := &w.q0, &w.q1
	run.reset()
	w.advance()
	matched := false
	slots := len(w.result)
	prev := rune(-1)
	for pos := 0; ; {
		if len(run.pcs) == 0 {
			if matched || (re.cond&syntax.EmptyBeginText != 0 && pos != 0) {
				return matched
			}
			if re.prefix != "" {
				skip := strings.Index(s[pos:], re.prefix)
				if skip < 0 {
					return false
				}
				if skip > 0 {
					pos += skip
					prev, _ = utf8.DecodeLastRuneInString(s[:pos])
					w.advance()
				}
			}
		}
		c, width := rune(-1), 0
		if pos < len(s) {
			c, width = utf8.DecodeRuneInString(s[pos:])
		}
		if !matched {
			if slots > 0 {
				w.result[0] = pos
			}
			re.add(w, run, re.start, pos, syntax.EmptyOpContext(prev, c), w.result)
		}
		after := rune(-1)
		if pos+width < len(s) {
			after, _ = utf8.DecodeRuneInString(s[pos+width:])
		}
		cond := syntax.EmptyOpContext(c, after)
		next.reset()
		w.advance()
	step:
		for j, pc := range run.pcs {
			inst := &re.inst[pc]
			caps := run.caps[j*slots : (j+1)*slots]
			var accept bool
			switch inst.op {
			case syntax.InstMatch:
				if slots == 0 {
					return true
				}
				copy(w.result, caps)
				w.result[1] = pos
				matched = true
				// 丢弃优先级更低的分支，已进入 next 的分支仍可改进匹配。
				break step
			case syntax.InstRune1:
				accept = c == rune(inst.arg)
			case syntax.InstRune:
				i := syntax.Inst{Op: inst.op, Arg: uint32(inst.flags), Rune: re.chars[inst.arg : inst.arg+uint32(inst.size)]}
				accept = i.MatchRune(c)
			case syntax.InstRuneAny:
				accept = true
			case syntax.InstRuneAnyNotNL:
				accept = c != '\n'
			default:
				panic("未知正则匹配指令")
			}
			if accept {
				re.add(w, next, inst.out, pos+width, cond, caps)
			}
		}
		if width == 0 {
			return matched
		}
		pos += width
		prev = c
		run, next = next, run
	}
}

// 按标准库的分支优先级展开零宽指令。捕获只在所属分支内临时更新。
func (re *rxNFA) add(w *rxWork, q *rxQueue, pc uint32, pos int, cond syntax.EmptyOp, caps []int) {
	for pc != 0 && w.seen[pc] != w.epoch {
		w.seen[pc] = w.epoch
		i := &re.inst[pc]
		switch i.op {
		case syntax.InstFail:
			return
		case syntax.InstAlt, syntax.InstAltMatch:
			re.add(w, q, i.out, pos, cond, caps)
			pc = i.arg
			continue
		case syntax.InstEmptyWidth:
			if syntax.EmptyOp(i.arg)&^cond != 0 {
				return
			}
		case syntax.InstNop:
		case syntax.InstCapture:
			if int(i.arg) < len(caps) {
				old := caps[i.arg]
				caps[i.arg] = pos
				re.add(w, q, i.out, pos, cond, caps)
				caps[i.arg] = old
				return
			}
		case syntax.InstMatch, syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			q.pcs = append(q.pcs, pc)
			q.caps = append(q.caps, caps...)
			return
		default:
			panic("未知正则分支指令")
		}
		pc = i.out
	}
}
