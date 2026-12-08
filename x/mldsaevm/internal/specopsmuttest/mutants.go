// Copyright 2026 the libevm authors.
//
// The libevm additions to go-ethereum are free software: you can redistribute
// them and/or modify them under the terms of the GNU Lesser General Public License
// as published by the Free Software Foundation, either version 3 of the License,
// or (at your option) any later version.
//
// The libevm additions are distributed in the hope that they will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU Lesser
// General Public License for more details.
//
// You should have received a copy of the GNU Lesser General Public License
// along with the go-ethereum library. If not, see
// <http://www.gnu.org/licenses/>.

package specopsmuttest

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/ethereum/go-ethereum/core/vm"
	"github.com/holiman/uint256"

	"github.com/arr4n/specops/stack"
	"github.com/arr4n/specops/types"

	. "github.com/arr4n/specops" //lint:ignore ST1001 SpecOps DSL is designed to be dot-imported
)

// A Mutant is a single change to a [Code]. It is created from a reference Code
// but can be applied to any Code with the same structure, such as Code built
// by the same function with different arguments.
type Mutant struct {
	// Path is the sequence of indices, from the root Code, of the nested Code
	// that holds the change.
	Path []int
	// Index is the index, within the Code at Path, of the change.
	Index int
	// Change describes the change, e.g. `EQ → LT`.
	Change string
	// Context is the Code at Path before the change.
	Context string

	mutate func(Code) (Code, error)
	// onApplyError, if non-nil, is called by Apply with any error.
	onApplyError func(error)
}

// String returns a human-readable description of the Mutant, with a long
// Context truncated.
func (m Mutant) String() string {
	const maxContext = 200
	ctx := m.Context
	if len(ctx) > maxContext {
		ctx = ctx[:maxContext] + "…"
	}
	return fmt.Sprintf("%v[%d]: %s in %s", m.Path, m.Index, m.Change, ctx)
}

// Apply returns a copy of c with the change applied. c is not modified. An
// error is returned if c's structure differs from that of the reference Code.
//
// If m was passed to a test by [Test], an error instead ends the test, which
// results in a status of [ApplyFailed].
func (m Mutant) Apply(c Code) (Code, error) {
	out, err := apply(c, m.Path, m.mutate)
	if err != nil && m.onApplyError != nil {
		m.onApplyError(err)
	}
	return out, err
}

func apply(c Code, path []int, mutate func(Code) (Code, error)) (Code, error) {
	if len(path) == 0 {
		return mutate(slices.Clone(c))
	}
	i := path[0]
	if i >= len(c) {
		return nil, fmt.Errorf("path index %d out of range for Code of length %d", i, len(c))
	}
	child, ok := c[i].(Code)
	if !ok {
		return nil, fmt.Errorf("path index %d is %T, not %T", i, c[i], Code{})
	}
	mutated, err := apply(child, path[1:], mutate)
	if err != nil {
		return nil, err
	}
	out := slices.Clone(c)
	out[i] = mutated
	return out, nil
}

// Mutants returns all Mutants of c. A Mutant MAY fail to compile, e.g. if it
// violates a [stack.ExpectDepth] assertion.
func Mutants(c Code) []Mutant {
	g := &generator{
		tags: make(map[string]func(string) types.Bytecoder),
	}
	g.collectTags(c)
	g.walk(c, nil)
	return g.mutants
}

type generator struct {
	tags    map[string]func(string) types.Bytecoder // tag name -> PUSH() of same kind
	mutants []Mutant
}

func (g *generator) collectTags(c Code) {
	for _, bc := range c {
		switch bc := bc.(type) {
		case Code:
			g.collectTags(bc)
		case JUMPDEST:
			g.tags[string(bc)] = func(s string) types.Bytecoder { return PUSH(JUMPDEST(s)) }
		case Label:
			g.tags[string(bc)] = func(s string) types.Bytecoder { return PUSH(Label(s)) }
		}
	}
}

func (g *generator) walk(c Code, path []int) {
	ctx := render(c)
	add := func(i int, change string, mutate func(Code) (Code, error)) {
		g.mutants = append(g.mutants, Mutant{
			Path:    slices.Clone(path),
			Index:   i,
			Change:  change,
			Context: ctx,
			mutate:  mutate,
		})
	}

	for i, bc := range c {
		if child, ok := bc.(Code); ok {
			g.walk(child, append(slices.Clone(path), i))
			continue
		}
		for _, r := range g.replacements(bc) {
			add(i, fmt.Sprintf("%s → %s", render(bc), r.desc), replaceAt(i, bc, r.replace))
		}
	}

	for i := range len(c) - 1 {
		if !swappable(c[i]) || !swappable(c[i+1]) || commutativeOperands(c, i) {
			continue
		}
		wantTypes := [2]reflect.Type{reflect.TypeOf(c[i]), reflect.TypeOf(c[i+1])}
		add(i, fmt.Sprintf("swap %s ↔ %s", render(c[i]), render(c[i+1])), func(c Code) (Code, error) {
			if i+1 >= len(c) {
				return nil, fmt.Errorf("swap index %d out of range for Code of length %d", i, len(c))
			}
			for j, want := range wantTypes {
				if got := reflect.TypeOf(c[i+j]); got != want {
					return nil, fmt.Errorf("swap index %d is %v; want %v", i+j, got, want)
				}
			}
			c[i], c[i+1] = c[i+1], c[i]
			return c, nil
		})
	}
}

// replaceAt returns a function that replaces the element at index i, which
// MUST be of the same kind as the reference element, ref.
func replaceAt(i int, ref types.Bytecoder, replace func(types.Bytecoder) (types.Bytecoder, error)) func(Code) (Code, error) {
	return func(c Code) (Code, error) {
		if i >= len(c) {
			return nil, fmt.Errorf("index %d out of range for Code of length %d", i, len(c))
		}
		if got, want := reflect.TypeOf(c[i]), reflect.TypeOf(ref); got != want {
			return nil, fmt.Errorf("index %d is %v; want %v", i, got, want)
		}
		r, err := replace(c[i])
		if err != nil {
			return nil, err
		}
		c[i] = r
		return c, nil
	}
}

// swappable reports whether bc results in bytecode; i.e. it isn't a compiler
// directive or a jump destination.
func swappable(bc types.Bytecoder) bool {
	switch bc.(type) {
	case JUMPDEST, Label, stack.ExpectDepth, stack.SetDepth:
		return false
	}
	return true
}

// commutativeOperands reports whether c[i] and c[i+1] are the operands of a
// commutative opcode, as returned by [Fn], in which case swapping them is an
// equivalent mutation.
func commutativeOperands(c Code, i int) bool {
	if len(c) != 3 || i != 0 {
		return false
	}
	op, ok := c[2].(types.OpCode)
	if !ok {
		return false
	}
	switch vm.OpCode(op) {
	case vm.ADD, vm.MUL, vm.AND, vm.OR, vm.XOR, vm.EQ:
		return true
	}
	return false
}

type replacement struct {
	desc    string
	replace func(types.Bytecoder) (types.Bytecoder, error)
}

// constant returns a replacement that ignores the element being replaced,
// other than checking that it is equal to the reference. Only comparable
// kinds are supported, to avoid a panic from ==.
func constant(ref, with types.Bytecoder, desc string) replacement {
	return replacement{
		desc: desc,
		replace: func(bc types.Bytecoder) (types.Bytecoder, error) {
			for _, x := range []types.Bytecoder{bc, ref} {
				if !comparableKind(x) {
					return nil, fmt.Errorf("constant replacement of non-comparable %T", x)
				}
			}
			if bc != ref {
				return nil, fmt.Errorf("replacing %s; want %s", render(bc), render(ref))
			}
			return with, nil
		},
	}
}

// comparableKind reports whether bc is of a kind supported by [constant].
func comparableKind(bc types.Bytecoder) bool {
	switch bc.(type) {
	case types.OpCode, Inverted:
		return true
	}
	_, ok := pushedTag(bc)
	return ok
}

// opcodeGroups are sets of opcodes, each with the same number of stack inputs
// and outputs, that are substituted for one another.
var opcodeGroups = [][]vm.OpCode{
	{vm.ADD, vm.SUB, vm.MUL, vm.DIV, vm.MOD},
	{vm.LT, vm.GT, vm.SLT, vm.SGT, vm.EQ},
	{vm.AND, vm.OR, vm.XOR},
	{vm.SHL, vm.SHR, vm.SAR, vm.BYTE},
	{vm.ISZERO, vm.NOT},
	{vm.CALLDATALOAD, vm.MLOAD},
	{vm.CALLVALUE, vm.CALLDATASIZE, vm.CODESIZE, vm.RETURNDATASIZE, vm.MSIZE, vm.GAS},
	{vm.CODECOPY, vm.CALLDATACOPY, vm.RETURNDATACOPY, vm.MCOPY},
	{vm.MSTORE, vm.MSTORE8},
	{vm.RETURN, vm.REVERT},
}

func (g *generator) replacements(bc types.Bytecoder) []replacement {
	switch bc := bc.(type) {
	case types.OpCode:
		return opcodeReplacements(bc)

	case Inverted:
		var rs []replacement
		for _, op := range adjacentStackOps(vm.OpCode(bc)) {
			r := Inverted(op)
			rs = append(rs, constant(bc, r, render(r)))
		}
		return rs

	case types.StackPusher:
		return pushReplacements()

	case Raw:
		if len(bc) == 0 {
			return nil
		}
		return []replacement{{
			desc: "first byte incremented",
			replace: func(bc types.Bytecoder) (types.Bytecoder, error) {
				r := slices.Clone(bc.(Raw))
				if len(r) == 0 {
					return nil, fmt.Errorf("empty %T", r)
				}
				r[0]++
				return r, nil
			},
		}}
	}

	if tag, ok := pushedTag(bc); ok {
		var rs []replacement
		for _, other := range sortedKeys(g.tags) {
			if other == tag {
				continue
			}
			rs = append(rs, constant(bc, g.tags[other](other), fmt.Sprintf("PUSH(%q)", other)))
		}
		return rs
	}
	return nil
}

func opcodeReplacements(op types.OpCode) []replacement {
	var rs []replacement
	with := func(r types.Bytecoder, desc string) {
		rs = append(rs, constant(op, r, desc))
	}

	o := vm.OpCode(op)
	for _, grp := range opcodeGroups {
		if !slices.Contains(grp, o) {
			continue
		}
		for _, r := range grp {
			if r != o {
				with(types.OpCode(r), r.String())
			}
		}
	}

	switch o {
	case vm.ISZERO, vm.NOT:
		with(Code{}, "<removed>")
	case vm.PUSH0:
		with(PUSH(1), "PUSH(1)")
	case vm.JUMPI:
		with(Code{POP, POP}, "<never jump>")
		with(Code{SWAP1, POP, JUMP}, "<always jump>")
	}
	for _, r := range adjacentStackOps(o) {
		with(types.OpCode(r), r.String())
	}
	return rs
}

// adjacentStackOps returns the DUP or SWAP opcodes with indices one less and
// one more than op, if they exist.
func adjacentStackOps(op vm.OpCode) []vm.OpCode {
	var lo, hi vm.OpCode
	switch {
	case op >= vm.DUP1 && op <= vm.DUP16:
		lo, hi = vm.DUP1, vm.DUP16
	case op >= vm.SWAP1 && op <= vm.SWAP16:
		lo, hi = vm.SWAP1, vm.SWAP16
	default:
		return nil
	}
	var ops []vm.OpCode
	if op > lo {
		ops = append(ops, op-1)
	}
	if op < hi {
		ops = append(ops, op+1)
	}
	return ops
}

func pushReplacements() []replacement {
	pushed := func(bc types.Bytecoder) (*uint256.Int, error) {
		p, ok := bc.(types.StackPusher)
		if !ok {
			return nil, fmt.Errorf("%T is not a %T", bc, types.StackPusher(nil))
		}
		return new(uint256.Int).SetBytes(p.ToPush()), nil
	}
	delta := func(desc string, f func(x *uint256.Int) *uint256.Int) replacement {
		return replacement{
			desc: desc,
			replace: func(bc types.Bytecoder) (types.Bytecoder, error) {
				x, err := pushed(bc)
				if err != nil {
					return nil, err
				}
				return PUSH(*f(x)), nil
			},
		}
	}
	one := uint256.NewInt(1)

	return []replacement{
		delta("+1", func(x *uint256.Int) *uint256.Int { return x.Add(x, one) }),
		delta("-1", func(x *uint256.Int) *uint256.Int { return x.Sub(x, one) }),
		delta("0", func(x *uint256.Int) *uint256.Int { return x.Clear() }),
	}
}

// pushedTag returns the tag pushed by bc if it was returned by [PUSH] with a
// JUMPDEST, Label, or string. The type is unexported so is identified with
// reflection.
func pushedTag(bc types.Bytecoder) (string, bool) {
	t := reflect.TypeOf(bc)
	if t.PkgPath() != reflect.TypeOf(Code{}).PkgPath() || t.Name() != "pushTag" || t.Kind() != reflect.String {
		return "", false
	}
	return reflect.ValueOf(bc).String(), true
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// render returns a human-readable representation of bc. A [Code] is rendered
// in bytecode order, which is the reverse of the arguments to [Fn].
func render(bc types.Bytecoder) string {
	switch bc := bc.(type) {
	case Code:
		parts := make([]string, len(bc))
		for i, b := range bc {
			parts[i] = render(b)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case types.OpCode:
		return bc.String()
	case Inverted:
		return fmt.Sprintf("Inverted(%v)", vm.OpCode(bc))
	case types.StackPusher:
		return fmt.Sprintf("PUSH(%#x)", new(uint256.Int).SetBytes(bc.ToPush()))
	case JUMPDEST:
		return fmt.Sprintf("JUMPDEST(%q)", string(bc))
	case Label:
		return fmt.Sprintf("Label(%q)", string(bc))
	case Raw:
		return fmt.Sprintf("Raw(%d bytes)", len(bc))
	case stack.ExpectDepth:
		return fmt.Sprintf("ExpectDepth(%d)", bc)
	case stack.SetDepth:
		return fmt.Sprintf("SetDepth(%d)", bc)
	}
	if tag, ok := pushedTag(bc); ok {
		return fmt.Sprintf("PUSH(%q)", tag)
	}
	return fmt.Sprintf("%T", bc)
}
