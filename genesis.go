package uft

import (
	"bytes"
	"errors"
	"fmt"
	"mime"

	ec "github.com/bsv-blockchain/go-sdk/primitives/ec"
	"github.com/bsv-blockchain/go-sdk/script"
	tx "github.com/bsv-blockchain/go-sdk/transaction"
	"github.com/bsv-blockchain/go-sdk/transaction/template/p2pkh"
	uca "github.com/bsv8/UniversalCovenantAsset"
)

type Resource struct {
	SeedHash Hash
	MIME     string
}
type Metadata struct{ Logo, Description Resource }

// Issue produces the two leading outputs. The issuer signs funding input 0
// with ALL|FORKID after fixing the change. Open verifies that signature.
func (p *Program) Issue(supply uint64, meta Metadata) ([]*tx.TransactionOutput, error) {
	s := p.initial(supply)
	out, e := s.Output()
	if e != nil {
		return nil, e
	}
	for _, r := range []Resource{meta.Logo, meta.Description} {
		if _, _, e = mime.ParseMediaType(r.MIME); e != nil || len(r.MIME) > 255 {
			return nil, errors.New("invalid resource MIME type")
		}
	}
	info, e := uca.GenesisMAP("uft", p.version(),
		uca.MAPField{Key: "logo", Value: meta.Logo.SeedHash[:]},
		uca.MAPField{Key: "logoMime", Value: []byte(meta.Logo.MIME)},
		uca.MAPField{Key: "document", Value: meta.Description.SeedHash[:]},
		uca.MAPField{Key: "documentMime", Value: []byte(meta.Description.MIME)})
	if e != nil {
		return nil, e
	}
	return []*tx.TransactionOutput{out, {LockingScript: info}}, nil
}
func (p *Program) initial(supply uint64) Ledger {
	s := Ledger{program: p, count: 1, supply: supply}
	if supply > 0 {
		s.tree = s.tree.put(0, 0, Leaf{Owner: p.cfg.Issuer, Amount: supply})
	}
	return s
}

// Chain tracks provenance separately from the reusable ledger snapshot.
// As with every offline verifier, prevouts must come from a trusted source.
type Chain struct {
	AssetID string
	TxID    string
	State   Ledger
}

func (p *Program) Open(t *tx.Transaction, supply uint64, m Metadata) (Chain, error) {
	expected, e := p.Issue(supply, m)
	if e != nil {
		return Chain{}, e
	}
	if t == nil || len(t.Inputs) == 0 || len(t.Outputs) < 2 || !bytes.Equal(expected[0].Bytes(), t.Outputs[0].Bytes()) || !bytes.Equal(expected[1].Bytes(), t.Outputs[1].Bytes()) {
		return Chain{}, errors.New("invalid issuance outputs")
	}
	in := t.Inputs[0]
	key, _ := ec.ParsePubKey(p.cfg.Issuer[:])
	addr, e := script.NewAddressFromPublicKey(key, false)
	if e != nil {
		return Chain{}, e
	}
	lock, e := p2pkh.Lock(addr)
	if e != nil {
		return Chain{}, e
	}
	if in.SourceTxOutput() == nil || in.UnlockingScript == nil || !bytes.Equal(*lock, *in.SourceTxOutput().LockingScript) {
		return Chain{}, errors.New("expected issuer P2PKH input")
	}
	ops, e := in.UnlockingScript.Chunks()
	if e != nil || len(ops) != 2 || len(ops[0].Data) == 0 || ops[0].Data[len(ops[0].Data)-1] != 0x41 || !bytes.Equal(ops[1].Data, p.cfg.Issuer[:]) {
		return Chain{}, errors.New("expected issuer ALL|FORKID signature")
	}
	if e = uca.VerifyInput(t, 0); e != nil {
		return Chain{}, e
	}
	id := t.TxID().String()
	return Chain{id + ":0", id, p.initial(supply)}, nil
}

// Follow verifies the actual successor and reconstructs the tree from the
// unlocking witness. The caller validates funding inputs and chain inclusion.
func (c Chain) Follow(t *tx.Transaction) (Chain, error) {
	if t == nil || len(t.Inputs) == 0 || c.State.program == nil {
		return Chain{}, errors.New("missing registry")
	}
	in := t.Inputs[0]
	old, e := c.State.Output()
	if e != nil {
		return Chain{}, e
	}
	if in.SourceTXID == nil || in.SourceTXID.String() != c.TxID || in.SourceTxOutIndex != 0 || in.SourceTxOutput() == nil || !bytes.Equal(old.Bytes(), in.SourceTxOutput().Bytes()) || in.UnlockingScript == nil {
		return Chain{}, errors.New("unrelated registry input")
	}
	if e = uca.VerifyInput(t, 0); e != nil {
		return Chain{}, e
	}
	ops, e := in.UnlockingScript.Chunks()
	if e != nil || len(ops) != 5 {
		return Chain{}, errors.New("invalid registry witness")
	}
	result, e := c.State.program.registry.Replay(c.State.snapshot(), ops[2].Data)
	if e != nil {
		return Chain{}, fmt.Errorf("replay: %w", e)
	}
	plan := c.State.program.plan(result)
	if len(t.Outputs) == 0 || !bytes.Equal(plan.Outputs[0].Bytes(), t.Outputs[0].Bytes()) {
		return Chain{}, errors.New("replay mismatch")
	}
	return Chain{c.AssetID, t.TxID().String(), plan.Next}, nil
}
