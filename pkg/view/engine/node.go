// Copyright 2016 José Santos <henrique_1609@me.com>
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
// http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package engine

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
)

var textFormat = "%s" //Changed to "%q" in tests for better error messages.

type Node interface {
	Type() NodeType
	String() string
	Position() Pos
	line() int
	error(error)
	errorf(string, ...any)
}

type Expression interface {
	Node
}

// Pos represents a byte position in the original input text from which
// this template was parsed.
type Pos int

func (p Pos) Position() Pos {
	return p
}

// NodeType identifies the type of a parse tree node.
type NodeType int

type NodeBase struct {
	TemplatePath string
	Line         int
	NodeType
	Pos
}

func (node *NodeBase) line() int {
	return node.Line
}

func (node *NodeBase) error(err error) {
	node.errorf("%s", err)
}

func (node *NodeBase) errorf(format string, v ...any) {
	panic(newRuntimeError(node.TemplatePath, node.Line, fmt.Errorf(format, v...)))
}

// Type returns itself and provides an easy default implementation
// for embedding in a Node. Embedded in all non-trivial Nodes.
func (t NodeType) Type() NodeType {
	return t
}

// String 让 NodeType 满足 fmt.Stringer：上游 `%s` 遇到无 Stringer 的类型会打印
// `%!s(engine.NodeType=5)`，这里给出稳定的可读形式（不改动任何节点的行为）。
func (t NodeType) String() string {
	return "NodeType(" + strconv.Itoa(int(t)) + ")"
}

const (
	NodeText       NodeType = iota //Plain text.
	NodeAction                     //A non-control action such as a field evaluation.
	NodeChain                      //A sequence of field accesses.
	NodeCommand                    //An element of a pipeline.
	NodeField                      //A field or method name.
	NodeIdentifier                 //An identifier; always a function name.
	NodeUnderscore                 //An underscore (discard in assignment, or slot in argument list for piped value)
	NodeList                       //A list of Nodes.
	NodePipe                       //A pipeline of commands.
	NodeSet
	//NodeWith                       //A with action.
	NodeInclude
	NodeBlock
	nodeEnd //An end action. Not added to tree.
	NodeYield
	nodeContent
	NodeIf    //An if action.
	nodeElse  //An else action. Not added to tree.
	NodeRange //A range action.
	NodeTry
	nodeCatch
	NodeReturn
	beginExpressions
	NodeString //A string constant.
	NodeNil    //An untyped nil constant.
	NodeNumber //A numerical constant.
	NodeBool   //A boolean constant.
	NodeAdditiveExpr
	NodeMultiplicativeExpr
	NodeComparativeExpr
	NodeNumericComparativeExpr
	NodeLogicalExpr
	NodeCallExpr
	NodeNotExpr
	NodeTernaryExpr
	NodeIndexExpr
	NodeSliceExpr
	NodeCoalesceExpr
	endExpressions
)

// Nodes.

// ListNode holds a sequence of nodes.
type ListNode struct {
	NodeBase
	Nodes []Node //The element nodes in lexical order.
}

func (l *ListNode) append(n Node) {
	// 解析期折叠相邻纯文本节点并跳过空文本节点，减少渲染期 Writer.Write 虚调用次数。
	if tn, ok := n.(*TextNode); ok {
		if len(tn.Text) == 0 {
			return
		}
		if nLen := len(l.Nodes); nLen > 0 {
			// 注释两侧的文本在源码中不连续，合并会丢失后半段标签的位置。
			if prev, ok := l.Nodes[nLen-1].(*TextNode); ok && prev.Pos+Pos(len(prev.Text)) == tn.Pos {
				prev.Text = append(prev.Text, tn.Text...)
				return
			}
		}
	}
	l.Nodes = append(l.Nodes, n)
}

func (l *ListNode) String() string {
	b := new(bytes.Buffer)
	for _, n := range l.Nodes {
		fmt.Fprint(b, n)
	}
	return b.String()
}

// TextNode holds plain text.
type TextNode struct {
	NodeBase
	Text []byte
}

func (t *TextNode) String() string {
	return fmt.Sprintf(textFormat, t.Text)
}

// PipeNode holds a pipeline with optional declaration
type PipeNode struct {
	NodeBase                //The line number in the input. Deprecated: Kept for compatibility.
	Cmds     []*CommandNode //The commands in lexical order.
}

func (p *PipeNode) append(command *CommandNode) {
	p.Cmds = append(p.Cmds, command)
}

func (p *PipeNode) String() string {
	s := ""
	for i, c := range p.Cmds {
		if i > 0 {
			s += " | "
		}
		s += c.String()
	}
	return s
}

// ActionNode holds an action (something bounded by delimiters).
// Control actions have their own nodes; ActionNode represents simple
// ones such as field evaluations and parenthesized pipelines.
type ActionNode struct {
	NodeBase
	Set  *SetNode
	Pipe *PipeNode
}

func (a *ActionNode) String() string {
	if a.Set != nil {
		if a.Pipe == nil {
			return fmt.Sprintf("{{%s}}", a.Set)
		}
		return fmt.Sprintf("{{%s;%s}}", a.Set, a.Pipe)
	}
	return fmt.Sprintf("{{%s}}", a.Pipe)
}

// CommandNode holds a command (a pipeline inside an evaluating action).
type CommandNode struct {
	NodeBase
	CallExprNode
}

func (c *CommandNode) String() string {
	if c.Exprs == nil {
		return c.BaseExpr.String()
	}

	arguments := ""
	for i, expr := range c.Exprs {
		if i > 0 {
			arguments += ", "
		}
		arguments += expr.String()
	}
	return fmt.Sprintf("%s(%s)", c.BaseExpr, arguments)
}

// IdentifierNode holds an identifier.
type IdentifierNode struct {
	NodeBase
	Ident string //The identifier's name.
}

func (i *IdentifierNode) String() string {
	return i.Ident
}

// UnderscoreNode is used for one of two things:
// - signals to discard the corresponding right side of an assignment
// - tells Jet where in a pipelined function call to inject the piped value
type UnderscoreNode struct {
	NodeBase
}

func (i *UnderscoreNode) String() string {
	return "_"
}

// NilNode holds the special identifier 'nil' representing an untyped nil constant.
type NilNode struct {
	NodeBase
}

func (n *NilNode) String() string {
	return "nil"
}

// FieldNode holds a field (identifier starting with '.').
// The names may be chained ('.x.y').
// The period is dropped from each ident.
type FieldNode struct {
	NodeBase
	Ident []string //The identifiers in lexical order.
}

func (f *FieldNode) String() string {
	s := ""
	for _, id := range f.Ident {
		s += "." + id
	}
	return s
}

// ChainNode holds a term followed by a chain of field accesses (identifier starting with '.').
// The names may be chained ('.x.y').
// The periods are dropped from each ident.
type ChainNode struct {
	NodeBase
	Node  Node
	Field []string //The identifiers in lexical order.
	// Safe 与 Field 对齐：该跳为 true 时，若左侧求值为 nil 就整链返回 nil 而不是报错
	// （模板里的 `a?.b`，对应 JS 可选链语义）。
	Safe []bool
	// SafeRoot 表示这条链的起点本身已是一条安全链（`a?.b[0].c` 中 `[0]` 之后新起的那段）。
	// 安全语义必须粘住整条表达式，否则 `?.` 短路出的 nil 会在后续普通字段访问上又被
	// 升级成「没有该字段」的渲染错误。与 Safe 分开是因为起点不是字段跳，String 里不该出现 `?`。
	SafeRoot bool
}

// Add adds the named field (which should start with a period) to the end of the chain.
func (c *ChainNode) Add(field string) {
	if len(field) == 0 || field[0] != '.' {
		panic("no dot in field")
	}
	field = field[1:] //Remove leading dot.
	if field == "" {
		panic("empty field")
	}
	c.Field = append(c.Field, field)
}

// AddSafe 追加一个安全跳（`?.name`）。名字同样带前导点。
func (c *ChainNode) AddSafe(field string) {
	c.Add(field)
	for len(c.Safe) < len(c.Field)-1 {
		c.Safe = append(c.Safe, false)
	}
	c.Safe = append(c.Safe, true)
}

func (c *ChainNode) String() string {
	s := c.Node.String()
	if _, ok := c.Node.(*PipeNode); ok {
		s = "(" + s + ")"
	}
	for i, field := range c.Field {
		if i < len(c.Safe) && c.Safe[i] {
			s += "?." + field
			continue
		}
		s += "." + field
	}
	return s
}

// CoalesceNode 是 `a ?? b ?? c`：从左到右取第一个非 nil 值。
//
// 只把「无效值 / nil 指针 / nil interface / nil map / nil slice / nil func / nil chan」
// 当作空；空字符串、0、false 都是真实值（与 `??` 的字面语义一致，避免模板里
// 把合法的 0 当缺省值吃掉）。
type CoalesceNode struct {
	NodeBase
	Operands []Expression
}

func (c *CoalesceNode) String() string {
	parts := make([]string, 0, len(c.Operands))
	for _, operand := range c.Operands {
		parts = append(parts, operand.String())
	}
	return strings.Join(parts, " ?? ")
}

// BoolNode holds a boolean constant.
type BoolNode struct {
	NodeBase
	True bool //The value of the boolean constant.
}

func (b *BoolNode) String() string {
	if b.True {
		return "true"
	}
	return "false"
}

// NumberNode holds a number: signed or unsigned integer, float, or complex.
// The value is parsed and stored under all the types that can represent the value.
// This simulates in a small amount of code the behavior of Go's ideal constants.
type NumberNode struct {
	NodeBase

	IsInt      bool       //Number has an integral value.
	IsUint     bool       //Number has an unsigned integral value.
	IsFloat    bool       //Number has a floating-point value.
	IsComplex  bool       //Number is complex.
	Int64      int64      //The signed integer value.
	Uint64     uint64     //The unsigned integer value.
	Float64    float64    //The floating-point value.
	Complex128 complex128 //The complex value.
	Text       string     //The original textual representation from the input.
}

// simplifyComplex pulls out any other types that are represented by the complex number.
// These all require that the imaginary part be zero.
func (n *NumberNode) simplifyComplex() {
	n.IsFloat = imag(n.Complex128) == 0
	if n.IsFloat {
		n.Float64 = real(n.Complex128)
		n.IsInt = float64(int64(n.Float64)) == n.Float64
		if n.IsInt {
			n.Int64 = int64(n.Float64)
		}
		n.IsUint = float64(uint64(n.Float64)) == n.Float64
		if n.IsUint {
			n.Uint64 = uint64(n.Float64)
		}
	}
}

func (n *NumberNode) String() string {
	return n.Text
}

// StringNode holds a string constant. The value has been "unquoted".
type StringNode struct {
	NodeBase

	Quoted string //The original text of the string, with quotes.
	Text   string //The string, after quote processing.
}

func (s *StringNode) String() string {
	return s.Quoted
}

// endNode represents an {{end}} action.
// It does not appear in the final parse tree.
type endNode struct {
	NodeBase
}

func (e *endNode) String() string {
	return "{{end}}"
}

// endNode represents an {{end}} action.
// It does not appear in the final parse tree.
type contentNode struct {
	NodeBase
}

func (e *contentNode) String() string {
	return "{{content}}"
}

// elseNode represents an {{else}} action. Does not appear in the final tree.
type elseNode struct {
	NodeBase //The line number in the input. Deprecated: Kept for compatibility.
}

func (e *elseNode) String() string {
	return "{{else}}"
}

// SetNode represents a set action, ident( ',' ident)* '=' expression ( ',' expression )*
type SetNode struct {
	NodeBase
	Let                bool
	IndexExprGetLookup bool
	Left               []Expression
	Right              []Expression
}

func (set *SetNode) String() string {
	var s = ""

	for i, v := range set.Left {
		if i > 0 {
			s += ", "
		}
		s += v.String()
	}

	if set.Let {
		s += ":="
	} else {
		s += "="
	}

	for i, v := range set.Right {
		if i > 0 {
			s += ", "
		}
		s += v.String()
	}

	return s
}

// BranchNode is the common representation of if, range, and with.
type BranchNode struct {
	NodeBase
	Set        *SetNode
	Expression Expression
	List       *ListNode
	ElseList   *ListNode
}

func (b *BranchNode) String() string {

	if b.NodeType == NodeRange {
		s := ""
		if b.Set != nil {
			s = b.Set.String()
		} else {
			s = b.Expression.String()
		}

		if b.ElseList != nil {
			return fmt.Sprintf("{{range %s}}%s{{else}}%s{{end}}", s, b.List, b.ElseList)
		}
		return fmt.Sprintf("{{range %s}}%s{{end}}", s, b.List)
	} else {
		s := ""
		if b.Set != nil {
			s = b.Set.String() + ";"
		}
		if b.ElseList != nil {
			return fmt.Sprintf("{{if %s%s}}%s{{else}}%s{{end}}", s, b.Expression, b.List, b.ElseList)
		}
		return fmt.Sprintf("{{if %s%s}}%s{{end}}", s, b.Expression, b.List)
	}
}

// IfNode represents an {{if}} action and its commands.
type IfNode struct {
	BranchNode
}

// RangeNode represents a {{range}} action and its commands.
type RangeNode struct {
	BranchNode
}

type BlockParameter struct {
	Identifier string
	Expression Expression
}

type BlockParameterList struct {
	NodeBase
	List []BlockParameter
}

func (bplist *BlockParameterList) Param(name string) (Expression, int) {
	for i := 0; i < len(bplist.List); i++ {
		param := &bplist.List[i]
		if param.Identifier == name {
			return param.Expression, i
		}
	}
	return nil, -1
}

func (bplist *BlockParameterList) String() (str string) {
	buff := bytes.NewBuffer(nil)
	for _, bp := range bplist.List {
		if bp.Identifier == "" {
			fmt.Fprintf(buff, "%s,", bp.Expression)
		} else {
			if bp.Expression == nil {
				fmt.Fprintf(buff, "%s,", bp.Identifier)
			} else {
				fmt.Fprintf(buff, "%s=%s,", bp.Identifier, bp.Expression)
			}
		}
	}
	if buff.Len() > 0 {
		str = buff.String()[0 : buff.Len()-1]
	}
	return
}

// BlockNode represents a {{block }} action.
type BlockNode struct {
	NodeBase        //The line number in the input. Deprecated: Kept for compatibility.
	Name     string //The name of the template (unquoted).

	Parameters *BlockParameterList
	Expression Expression //The command to evaluate as dot for the template.

	List    *ListNode
	Content *ListNode
}

func (t *BlockNode) String() string {
	if t.Content != nil {
		if t.Expression == nil {
			return fmt.Sprintf("{{block %s(%s)}}%s{{content}}%s{{end}}", t.Name, t.Parameters, t.List, t.Content)
		}
		return fmt.Sprintf("{{block %s(%s) %s}}%s{{content}}%s{{end}}", t.Name, t.Parameters, t.Expression, t.List, t.Content)
	}
	if t.Expression == nil {
		return fmt.Sprintf("{{block %s(%s)}}%s{{end}}", t.Name, t.Parameters, t.List)
	}
	return fmt.Sprintf("{{block %s(%s) %s}}%s{{end}}", t.Name, t.Parameters, t.Expression, t.List)
}

// YieldNode represents a {{yield}} action
type YieldNode struct {
	NodeBase          //The line number in the input. Deprecated: Kept for compatibility.
	Name       string //The name of the template (unquoted).
	Parameters *BlockParameterList
	Expression Expression //The command to evaluate as dot for the template.
	Content    *ListNode
	IsContent  bool
}

func (t *YieldNode) String() string {
	if t.IsContent {
		if t.Expression == nil {
			return "{{yield content}}"
		}
		return fmt.Sprintf("{{yield content %s}}", t.Expression)
	}

	if t.Content != nil {
		if t.Expression == nil {
			return fmt.Sprintf("{{yield %s(%s) content}}%s{{end}}", t.Name, t.Parameters, t.Content)
		}
		return fmt.Sprintf("{{yield %s(%s) %s content}}%s{{end}}", t.Name, t.Parameters, t.Expression, t.Content)
	}

	if t.Expression == nil {
		return fmt.Sprintf("{{yield %s(%s)}}", t.Name, t.Parameters)
	}
	return fmt.Sprintf("{{yield %s(%s) %s}}", t.Name, t.Parameters, t.Expression)
}

// IncludeNode represents a {{include }} action.
type IncludeNode struct {
	NodeBase
	Name    Expression
	Context Expression
}

func (t *IncludeNode) String() string {
	if t.Context == nil {
		return fmt.Sprintf("{{include %s}}", t.Name)
	}
	return fmt.Sprintf("{{include %s %s}}", t.Name, t.Context)
}

type binaryExprNode struct {
	NodeBase
	Operator    item
	Left, Right Expression
}

func (node *binaryExprNode) String() string {
	return fmt.Sprintf("%s %s %s", node.Left, node.Operator.val, node.Right)
}

// AdditiveExprNode represents an add or subtract expression
// ex: expression ( '+' | '-' ) expression
type AdditiveExprNode struct {
	binaryExprNode
}

// MultiplicativeExprNode represents a multiplication, division, or module expression
// ex: expression ( '*' | '/' | '%' ) expression
type MultiplicativeExprNode struct {
	binaryExprNode
}

// LogicalExprNode represents a boolean expression, 'and' or 'or'
// ex: expression ( '&&' | '||' ) expression
type LogicalExprNode struct {
	binaryExprNode
}

// ComparativeExprNode represents a comparative expression
// ex: expression ( '==' | '!=' ) expression
type ComparativeExprNode struct {
	binaryExprNode
}

// NumericComparativeExprNode represents a numeric comparative expression
// ex: expression ( '<' | '>' | '<=' | '>=' ) expression
type NumericComparativeExprNode struct {
	binaryExprNode
}

// NotExprNode represents a negate expression
// ex: '!' expression
type NotExprNode struct {
	NodeBase
	Expr Expression
}

func (s *NotExprNode) String() string {
	return fmt.Sprintf("!%s", s.Expr)
}

type CallArgs struct {
	Exprs       []Expression
	HasPipeSlot bool
}

// CallExprNode represents a call expression
// ex: expression '(' (expression (',' expression)* )? ')'
type CallExprNode struct {
	NodeBase
	BaseExpr Expression
	CallArgs
}

func (s *CallExprNode) String() string {
	arguments := ""
	for i, expr := range s.Exprs {
		if i > 0 {
			arguments += ", "
		}
		arguments += expr.String()
	}
	return fmt.Sprintf("%s(%s)", s.BaseExpr, arguments)
}

// TernaryExprNod represents a ternary expression,
// ex: expression '?' expression ':' expression
type TernaryExprNode struct {
	NodeBase
	Boolean, Left, Right Expression
}

func (s *TernaryExprNode) String() string {
	return fmt.Sprintf("%s?%s:%s", s.Boolean, s.Left, s.Right)
}

type IndexExprNode struct {
	NodeBase
	Base  Expression
	Index Expression
	// Safe 表示 Base 链上出现过 `?.`（`a?.b[0]`），解析期由 isSafeChainRoot 置位。
	// 下标起点为 nil 时整链短路且不求下标；非 nil 的空切片和真实越界仍然报错。
	Safe bool
}

func (s *IndexExprNode) String() string {
	return fmt.Sprintf("%s[%s]", s.Base, s.Index)
}

type SliceExprNode struct {
	NodeBase
	Base     Expression
	Index    Expression
	EndIndex Expression
}

func (s *SliceExprNode) String() string {
	var index_string, len_string string
	if s.Index != nil {
		index_string = s.Index.String()
	}
	if s.EndIndex != nil {
		len_string = s.EndIndex.String()
	}
	return fmt.Sprintf("%s[%s:%s]", s.Base, index_string, len_string)
}

type ReturnNode struct {
	NodeBase
	Value Expression
}

func (n *ReturnNode) String() string {
	return fmt.Sprintf("return %v", n.Value)
}

type TryNode struct {
	NodeBase
	List  *ListNode
	Catch *catchNode
}

func (n *TryNode) String() string {
	if n.Catch != nil {
		return fmt.Sprintf("{{try}}%s%s", n.List, n.Catch)
	}
	return fmt.Sprintf("{{try}}%s{{end}}", n.List)
}

type catchNode struct {
	NodeBase
	Err  *IdentifierNode
	List *ListNode
}

func (n *catchNode) String() string {
	return fmt.Sprintf("{{catch %s}}%s{{end}}", n.Err, n.List)
}
