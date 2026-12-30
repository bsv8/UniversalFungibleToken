// Package uft implements fungible tokens over a single Merkle registry.
package uft

import (
	"encoding/binary"

	"github.com/bsv8/UniversalCovenantAsset/merkle"
)

type Hash = [32]byte
type PublicKey [33]byte
type Leaf struct {
	Owner                PublicKey
	Amount, TokensPerSat uint64
}

var le = binary.LittleEndian

func (l Leaf) bytes() []byte {
	b := append([]byte{}, l.Owner[:]...)
	return le.AppendUint64(le.AppendUint64(b, l.Amount), l.TokensPerSat)
}

func decodeLeaf(b []byte) Leaf { return Leaf{PublicKey(b[:33]), le.Uint64(b[33:]), le.Uint64(b[41:])} }

// tree adapts UFT's typed records to the UCA byte tree.
type tree struct{ merkle.Tree }

func (t tree) put(i uint32, d int, l Leaf) tree { return tree{t.With(i, d, l.bytes())} }

type Ledger struct {
	program       *Program
	tree          tree
	count, supply uint64
}

func (s Ledger) snapshot() merkle.State {
	return merkle.State{Tree: s.tree.Tree, Count: s.count, Counter: s.supply}
}

func (s Ledger) Root() Hash         { return s.program.registry.Root(s.snapshot()) }
func (s Ledger) Count() uint64      { return s.count }
func (s Ledger) Supply() uint64     { return s.supply }
func (s Ledger) Leaf(i uint32) Leaf { return decodeLeaf(s.program.registry.Leaf(s.snapshot(), i)) }
