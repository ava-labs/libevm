# Lean proof of the Quill runtime code

A machine-checked proof, against Nethermind's [EVMYulLean](https://github.com/NethermindEth/EVMYulLean) model of the EVM, that the Quill runtime bytecode behaves as an ERC-1271 verifier tied to its ML-DSA public key.

The proof is of the bytecode itself, not of the SpecOps source: EVMYulLean's interpreter executes the 105-byte template followed by the appended prefix.

## Trust base

If the following hold then the guarantees below hold.

1. The Lean 4 kernel is sound. The main theorem uses only Lean's standard axioms (`propext`, `Classical.choice`, `Quot.sound`); `build.sh` checks this.
2. EVMYulLean, at the pinned commit, is a faithful model of the EVM.
3. [`evmyullean.patch`](./evmyullean.patch) faithfully models the ML-DSA precompile (see [Modelling](#modelling)).
4. The template in [`Template.lean`](./QuillProof/Template.lean) equals the SpecOps output (see [Not proven](#not-proven)).

## Theorem

### Assumptions

Let $\ell_s$ be the signature length and $\ell_p$ the prefix length for the parameter set, and

```math
\mathit{pfx} = v \parallel \mathit{pk} \parallel c \parallel \mathit{context}, \qquad |\mathit{pfx}| = \ell_p,
```

where $c$ is the length of $\mathit{context}$ as a 32-byte word. The executing code is $\mathit{template}(\ell_s, \ell_p) \parallel \mathit{pfx}$, with $0 < \ell_s$, $0 < \ell_p$ and $\ell_p + \ell_s + 64 < 2^{16}$. Execution starts at $pc = 0$ with an empty stack and empty memory. Fuel and the set of valid jump destinations are arbitrary.

### Definitions

Let $D$ be the calldata, read with zero padding past its end, $D[i, n]$ the $n$ bytes at offset $i$, and $W(i) = D[i, 32]$ as a big-endian word. Let $V$ be the precompile's verification function.

```math
\begin{aligned}
\mathit{selector} &= \texttt{0x1626ba7e} & \mathit{magic} &= \mathit{selector} \ll 224 \\
\mathit{entryOk} &\iff \mathit{callvalue} = 0 \land W(0) \gg 224 = \mathit{selector} \\
\mathit{lenPos} &= 4 + W(36) \pmod{2^{256}} \\
\mathit{input} &= \mathit{pfx} \parallel D[\mathit{lenPos}, 32 + \ell_s] \parallel W(4)
\end{aligned}
```

$W(4)$ is the `hash` argument of `isValidSignature(bytes32 hash, bytes signature)`, and $\mathit{lenPos}$ is the ABI offset of `signature`'s length word, which its bytes immediately follow. $D[\mathit{lenPos}, 32 + \ell_s]$ is therefore the length word followed by $\ell_s$ bytes of `signature`, as the precompile expects; the precompile rejects input whose signature length isn't $\ell_s$, so the Quill doesn't check it.

### Statement (`QuillProof.quill`)

If execution ends without an exceptional halt, then exactly one of the following holds.

1. It reverts, and $\lnot \mathit{entryOk}$.
2. It returns output $o$ with final return-data buffer $R$, $\mathit{entryOk}$ holds, and for some boolean $b$:

```math
\begin{aligned}
o &= \begin{cases} \mathit{magic} & b \\ 0 & \lnot b \end{cases} \quad \text{(as a 32-byte word)} \\
b &\implies V(\mathit{input}) \\
b &\iff R \neq \varepsilon
\end{aligned}
```

$R$ is the precompile call's return data, which RETURN leaves unchanged.

### Precompile call (`QuillProof.call_mldsa`)

For a `STATICCALL` to the precompile that returns status $x$:

```math
\begin{aligned}
x &\in \{0, 1\} \\
R &= \begin{cases} \varepsilon & x = 0 \\ \mathit{out}(\mathit{in}) & x = 1 \end{cases}
\qquad \mathit{out}(\mathit{in}) = \begin{cases} 1 \text{ (32-byte word)} & V(\mathit{in}) \\ \varepsilon & \lnot V(\mathit{in}) \end{cases} \\
x = 0 &\implies \mathit{depth} \geq 1024 \lor g_\text{forwarded} < \mathit{gas}(\mathit{in})
\end{aligned}
```

## Guarantees

1. **No false positives.** `magic` is returned only if $V$ accepts $\mathit{input}$, which includes the signature's ABI length word. $\mathit{input}$ is a function of the code (hence of $\mathit{pk}$ and $\mathit{context}$) and of the calldata only; no other state can influence it.
2. **No false negatives except for depth or gas.** Composing the two theorems: if $\mathit{entryOk} \land V(\mathit{input})$, then the result is `magic` unless the call depth was at least 1024 or the gas forwarded to the precompile was below its price.
3. **Output shape.** A successful call returns exactly `magic` or 32 zero bytes; it never returns anything else.
4. **Reverts.** The code reverts only on a wrong selector or non-zero call value, and never reverts otherwise.

## Modelling

1. $V$ is `opaque`: the proof holds for every function $V$, so it needs no model of ML-DSA. It therefore covers the precompile's rejection of zero public keys, or any other change to $V$.
2. $\mathit{gas}$ is libevm's `RequiredGas` formula: a per-parameter-set base plus a per-32-byte-word charge on the message, with the ML-DSA-44 base for malformed input, including invalid length words. The coefficients are `opaque`, so the proof holds for any values.
3. The precompile is at the placeholder address `0x1111…11` (20 bytes). The real address is set at fork activation; changing it changes only the `PUSH20` immediate.
4. The patch also makes `ffi.ByteArray.zeroes` a definition, splits precompile dispatch out of `Θ` and adds three `UInt256` byte lemmas. Every change is marked `QUILL-PROOF FORK`.

## Not proven

1. **Liveness.** That execution completes given enough gas. EVMYulLean's fuel is a model artefact and exceptional halts (e.g. out of gas) are outside the statement.
2. **Jump validity.** That the `JUMPDEST` is a valid destination. Planned as a Go test.
3. **Template = SpecOps output.** The template is parameterised over $\ell_s$ and $\ell_p$ (five `PUSH2` immediates). Planned as a Go test over every parameter set and context length.
4. **Init code.** Only the runtime code is proven.

## Files

| File | Contents |
|---|---|
| [`QuillProof/Template.lean`](./QuillProof/Template.lean) | The runtime template as a function of $\ell_s, \ell_p$. |
| [`QuillProof/Decode.lean`](./QuillProof/Decode.lean) | One generated lemma per instruction offset: what the interpreter decodes there. |
| [`QuillProof/Bytes.lean`](./QuillProof/Bytes.lean) | `ByteArray` as `List UInt8`. |
| [`QuillProof/Ops.lean`](./QuillProof/Ops.lean) | The invariant `Holds` and the effect of each instruction on it. |
| [`QuillProof/Call.lean`](./QuillProof/Call.lean) | The precompile call (`call_mldsa`, `op_staticcall`). |
| [`QuillProof/Exec.lean`](./QuillProof/Exec.lean) | The interpreter loop `X` restated for stepping, including its exceptional-halt checks. |
| [`QuillProof/Main.lean`](./QuillProof/Main.lean) | Definitions above and the theorem `quill`. |
| [`evmyullean.patch`](./evmyullean.patch) | Changes to EVMYulLean. |

## Building

```bash
./build.sh [work-dir]
```

Clones EVMYulLean at the pinned commit into `work-dir` (default `.build`), applies the patch, builds the proof and checks the axioms of `QuillProof.quill`. Requires the Lean toolchain named in EVMYulLean's `lean-toolchain`.
