// Copyright 2024-2025 the libevm authors.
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

package vm

import (
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/holiman/uint256"
	"golang.org/x/exp/slog"

	"github.com/ava-labs/libevm/common"
	"github.com/ava-labs/libevm/core/types"
	"github.com/ava-labs/libevm/libevm"
	"github.com/ava-labs/libevm/libevm/set"
	"github.com/ava-labs/libevm/log"
	"github.com/ava-labs/libevm/params"
)

// P256Verify is a [PrecompiledContract] implementation of P-256 (secp256r1)
// ECDSA verification, as defined by [EIP-7951].
//
// [EIP-7951]: https://eips.ethereum.org/EIPS/eip-7951
type P256Verify struct {
	p256Verify
}

// ActivePrecompiles returns the precompiles enabled with the current configuration.
func ActivePrecompiles(rules params.Rules) []common.Address {
	orig := activePrecompiles(rules) // original, upstream implementation
	active := rules.Hooks().ActivePrecompiles(append([]common.Address{}, orig...))

	// As all set computation is done lazily and only when debugging, there is
	// some duplication in favour of simplified code.
	log.Debug(
		"Overriding active precompiles",
		"added", log.Lazy(func() slog.Value {
			diff := set.From(active...).Sub(set.From(orig...))
			return slog.AnyValue(diff.Slice())
		}),
		"removed", log.Lazy(func() slog.Value {
			diff := set.From(orig...).Sub(set.From(active...))
			return slog.AnyValue(diff.Slice())
		}),
		"unchanged", log.Lazy(func() slog.Value {
			both := set.From(active...).Intersect(set.From(orig...))
			return slog.AnyValue(both.Slice())
		}),
	)

	return active
}

// evmCallArgs mirrors the parameters of the [EVM] methods Call(), CallCode(),
// DelegateCall() and StaticCall(). Its fields are identical to those of the
// parameters, prepended with the receiver name and call type. As
// {Delegate,Static}Call don't accept a value, they MAY set the respective field
// to nil as it will be ignored.
//
// Instantiation can be achieved by merely copying the parameter names, in
// order, which is trivially achieved with AST manipulation:
//
//	func (evm *EVM) StaticCall(caller ContractRef, addr common.Address, input []byte, gas uint64) ... {
//	    ...
//	    args := &evmCallArgs{evm, staticCall, caller, addr, input, gas, nil /*value*/}
type evmCallArgs struct {
	evm      *EVM
	callType CallType

	// args:start
	caller       ContractRef
	addr         common.Address
	input        []byte
	gasRemaining uint64
	value        *uint256.Int
	// args:end
}

// A CallType refers to a *CALL* [OpCode] / respective method on [EVM].
type CallType OpCode

const (
	Call         CallType = CallType(CALL)
	CallCode     CallType = CallType(CALLCODE)
	DelegateCall CallType = CallType(DELEGATECALL)
	StaticCall   CallType = CallType(STATICCALL)
)

func (t CallType) isValid() bool {
	switch t {
	case Call, CallCode, DelegateCall, StaticCall:
		return true
	default:
		return false
	}
}

// readOnly returns whether the CallType induces a read-only state if not
// already in one.
func (t CallType) readOnly() bool {
	return t == StaticCall
}

// String returns a human-readable representation of the CallType.
func (t CallType) String() string {
	if t.isValid() {
		return t.OpCode().String()
	}
	return fmt.Sprintf("Unknown %T(%d)", t, t)
}

// OpCode returns t's equivalent OpCode.
func (t CallType) OpCode() OpCode {
	if t.isValid() {
		return OpCode(t)
	}
	return INVALID
}

// StateMutability describes the available state access.
type StateMutability uint

const (
	// Pure is a Solidity concept disallowing all access, read or write, to
	// state.
	Pure StateMutability = iota + 1
	// ReadOnlyState is equivalent to Solidity's "view".
	ReadOnlyState
	// MutableState can be both read from and written to.
	MutableState
)

// String returns a human-readable representation of the StateMutability.
func (m StateMutability) String() string {
	switch m {
	case MutableState:
		return "mutable"
	case ReadOnlyState:
		return "read-only"
	case Pure:
		return "no state access"
	}
	return fmt.Sprintf("unknown %T(%[1]d)", m)
}

// run runs the [PrecompiledContract], differentiating between stateful and
// regular types, updating `args.gasRemaining` in the stateful case.
func (args *evmCallArgs) run(p PrecompiledContract, input []byte) (ret []byte, err error) {
	sp, ok := p.(statefulPrecompile)
	if !ok {
		return p.Run(input)
	}

	env := args.env()
	// Depth and read-only setting are handled by [EVMInterpreter.Run],
	// which isn't used for precompiles, so we need to do it ourselves to
	// maintain the expected invariants.
	in := env.evm.interpreter

	in.evm.depth++
	defer func() { in.evm.depth-- }()

	if env.callType.readOnly() && !in.readOnly {
		in.readOnly = true
		defer func() { in.readOnly = false }()
	}

	ret, err = sp(env, slices.Clone(input))
	args.gasRemaining = env.Gas()
	if r := new(RevertError); errors.As(err, r) {
		return r.Bytes(), r.Unwrap()
	}
	return ret, err
}

// PrecompiledStatefulContract is the stateful equivalent of a
// [PrecompiledContract].
//
// Instead of receiving and returning gas arguments, stateful precompiles use
// the respective methods on [PrecompileEnvironment]. If a call to UseGas()
// returns false, a stateful precompile SHOULD return [ErrOutOfGas].
//
// Failures that are expected to occur in production SHOULD return a raw,
// non-wrapped [ErrExecutionReverted], while failures that need to be detected in
// development MAY return an arbitrary error. The former will bubble up through
// execution contexts as a revert while the latter will consume all gas. This
// usage mirrors Solidity's `require` and `assert` respectively; see [Solidity
// docs] for more information.
//
// [Solidity docs]:
// https://docs.soliditylang.org/en/v0.8.37/control-structures.html#panic-via-assert-and-error-via-require
type PrecompiledStatefulContract func(env PrecompileEnvironment, input []byte) (ret []byte, err error)

// NewStatefulPrecompile constructs a new PrecompiledContract that can be used
// via an [EVM] instance but MUST NOT be called directly; a direct call to Run()
// reserves the right to panic. See other requirements defined in the comments
// on [PrecompiledContract].
func NewStatefulPrecompile(run PrecompiledStatefulContract) PrecompiledContract {
	return statefulPrecompile(run)
}

// statefulPrecompile implements the [PrecompiledContract] interface to allow a
// [PrecompiledStatefulContract] to be carried with regular geth plumbing. The
// methods are defined on this unexported type instead of directly on
// [PrecompiledStatefulContract] to hide implementation details.
type statefulPrecompile PrecompiledStatefulContract

// RequiredGas always returns zero as this gas is consumed by native geth code
// before the contract is run.
func (statefulPrecompile) RequiredGas([]byte) uint64 { return 0 }

func (p statefulPrecompile) Run([]byte) ([]byte, error) {
	// https://google.github.io/styleguide/go/best-practices.html#when-to-panic
	// This would indicate an API misuse and would occur in tests, not in
	// production.
	panic(fmt.Sprintf("BUG: call to %T.Run(); MUST call %T itself", p, p))
}

// A PrecompileEnvironment provides (a) information about the context in which a
// precompiled contract is being run; and (b) a means of calling other
// contracts.
type PrecompileEnvironment interface {
	ChainConfig() *params.ChainConfig
	Rules() params.Rules
	// StateDB returns a non-nil [StateDB] i.f.f StateMutability() returns
	// [MutableState], otherwise it returns [ErrWriteProtection].
	StateDB() (StateDB, error)
	// ReadOnlyState returns a non-nil [libevm.StateReader] i.f.f.
	// StateMutability() does not return [Pure]. The boolean indicates whether
	// the reader is non-nil and acts only to nudge the call site against
	// nil-pointer usage.

	ReadOnlyState() (libevm.StateReader, bool)

	// StateMutability can infer [MutableState] vs [ReadOnlyState] based on EVM
	// context, but [Pure] is a Solidity concept that is enforced by user code.
	StateMutability() StateMutability
	// AsReadOnly returns a copy of the current environment for which
	// StateMutability() is at most [ReadOnlyState]; i.e. if mutability is
	// already limited to [Pure], AsReadOnly() will not expand access. It can be
	// used as a guard against accidental writes when a read-only function is
	// invoked with EVM call() instead of staticcall().
	AsReadOnly() PrecompileEnvironment
	// AsPure returns a copy of the current environment that has no access to
	// state; i.e. StateMutability() returns [Pure]. All calls to both StateDB()
	// and ReadOnlyState() will return nil.
	AsPure() PrecompileEnvironment

	IncomingCallType() CallType
	Addresses() *libevm.AddressContext
	// Equivalent to respective methods on [Contract].
	Gas() uint64
	UseGas(uint64) (hasEnoughGas bool)
	Value() *uint256.Int

	BlockHeader() *types.Header
	BlockNumber() *big.Int
	BlockTime() uint64

	// Invalidate invalidates the transaction calling this precompile.
	InvalidateExecution(error)

	// Call is equivalent to [EVM.Call] except that the `caller` argument is
	// removed and automatically determined according to the type of call that
	// invoked the precompile.
	//
	// Standard gas rules are enforced as per EIPs currently in force, and the
	// [CALL] op code's constant and dynamic gas in the current [JumpTable].
	//
	// WARNING: using this method makes the precompile susceptible to reentrancy
	// attacks as with a regular contract. The Checks-Effects-Interactions
	// pattern, libevm's `reentrancy` package, or some other protection MUST be
	// used in conjunction with `Call()`.
	Call(addr common.Address, input []byte, gas uint64, value *uint256.Int, _ ...CallOption) (ret []byte, _ error)
}

func (args *evmCallArgs) env() *environment {
	var (
		self  common.Address
		value = args.value
	)
	switch args.callType {
	case StaticCall:
		value = new(uint256.Int)
		fallthrough
	case Call:
		self = args.addr

	case DelegateCall:
		value = nil // inherited from `args.caller` inside [Contract.AsDelegate]
		fallthrough
	case CallCode:
		self = args.caller.Address()
	}

	// This is equivalent to the `contract` variables created by evm.*Call*()
	// methods, for non precompiles, to pass to [EVMInterpreter.Run].
	contract := NewContract(args.caller, AccountRef(self), value, args.gasRemaining)
	if args.callType == DelegateCall {
		contract = contract.AsDelegate()
	}

	return &environment{
		evm:      args.evm,
		self:     contract,
		callType: args.callType,
	}
}

var (
	// These lock in the assumptions made when implementing [evmCallArgs]. If
	// these break then the struct fields SHOULD be changed to match these
	// signatures.
	_ = [](func(ContractRef, common.Address, []byte, uint64, *uint256.Int) ([]byte, uint64, error)){
		(*EVM)(nil).Call,
		(*EVM)(nil).CallCode,
	}
	_ = [](func(ContractRef, common.Address, []byte, uint64) ([]byte, uint64, error)){
		(*EVM)(nil).DelegateCall,
		(*EVM)(nil).StaticCall,
	}
)

// A RevertError couples [ErrExecutionReverted] with the EVM return buffer; it
// is not used by vanilla geth.
//
// It exists for a libevm `precompilegen` method, whose return value is the
// typed, ABI-packed output and thus has no channel for a raw revert buffer.
// Returning a RevertError lets the method revert with raw bytes, bypassing the
// regular argument packing.
//
// Although any [PrecompiledStatefulContract] MAY return a RevertError, it
// already returns a ([]byte, error) pair so using a RevertError is both
// redundant and ambiguous: the returned []byte is discarded and replaced by
// [RevertError.Bytes]. Such contracts SHOULD instead return the raw buffer with
// a plain [ErrExecutionReverted].
type RevertError []byte

// Error is equivalent to the respective method on [ErrExecutionReverted].
func (e RevertError) Error() string { return ErrExecutionReverted.Error() }

// Bytes returns the return buffer with which an EVM context reverted.
func (e RevertError) Bytes() []byte { return []byte(e) }

// Unwrap returns [ErrExecutionReverted].
func (e RevertError) Unwrap() error {
	return ErrExecutionReverted
}
