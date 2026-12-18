#!/usr/bin/env bash
# Builds the Lean proof of the Quill Verifier runtime code against a patched EVMYulLean,
# then checks that it depends on no axioms beyond Lean's standard three.
#
# Usage: ./build.sh [work-dir]   (default: .build next to this script)

set -euo pipefail

readonly EVMYULLEAN_REPO=https://github.com/NethermindEth/EVMYulLean
readonly EVMYULLEAN_COMMIT=047f63070309f436b66c61e276ab3b6d1169265a

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="${1:-${here}/.build}"

if [ ! -d "${work}/.git" ]; then
	git clone "${EVMYULLEAN_REPO}" "${work}"
fi
cd "${work}"
git fetch --quiet origin "${EVMYULLEAN_COMMIT}" 2>/dev/null || true
git checkout --quiet --force "${EVMYULLEAN_COMMIT}"
git apply "${here}/evmyullean.patch"
rm -rf QuillVerifierProof QuillVerifierProof.lean
cp -r "${here}/QuillVerifierProof" "${here}/QuillVerifierProof.lean" .

# Mathlib's prebuilt cache; if unavailable, Mathlib is built from source.
lake exe cache get || true
lake build QuillVerifierProof

axioms="$(echo $'import QuillVerifierProof\n#print axioms QuillVerifierProof.quillVerifier_spec' | lake env lean --stdin)"
echo "${axioms}"
[ "${axioms}" = "'QuillVerifierProof.quillVerifier_spec' depends on axioms: [propext, Classical.choice, Quot.sound]" ]
