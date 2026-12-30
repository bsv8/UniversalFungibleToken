package uft

import (
	"embed"
	"errors"
	"io/fs"

	tx "github.com/bsv-blockchain/go-sdk/transaction"
	uca "github.com/bsv8/UniversalCovenantAsset"
	"github.com/bsv8/UniversalCovenantAsset/merkle"
)

//go:embed uft/manifest uft/*.bsf
var contracts embed.FS

const (
	Transfer = iota
	Move
	Buy
	BuyMore
	Mint
	Burn
)

type Config struct {
	Key      string
	Issuer   PublicKey
	Mintable bool
	MaxDepth uint8
}

type Program struct {
	cfg      Config
	registry *merkle.Program
}

func New(c Config) (*Program, error) {
	files, e := fs.Sub(contracts, "uft")
	if e != nil {
		return nil, e
	}
	return load(files, c)
}

func load(files fs.FS, c Config) (*Program, error) {
	flag := byte(0)
	if c.Mintable {
		flag = 1
	}
	r, e := merkle.Load(files, map[string][]byte{"key": []byte(c.Key), "issuer": c.Issuer[:], "mintable": {flag}, "maxDepth": {c.MaxDepth}})
	if e != nil {
		return nil, e
	}
	return &Program{c, r}, nil
}

func (s Ledger) Output() (*tx.TransactionOutput, error) {
	return s.program.registry.Output(s.snapshot())
}

// Allocation is optional for partial TRANSFER and BUY. Nil appends.
type Call struct {
	Method                 byte
	Source, Target         uint32
	Recipient              PublicKey
	Quantity, TokensPerSat uint64
	Allocation             *uint32
}

type Plan struct {
	Next    Ledger
	Outputs []*tx.TransactionOutput
	Witness []byte
	Signer  []byte
}

// Source binds a transfer to one selected registry position.
type Source struct {
	ledger Ledger
	index  uint32
}

func (s Ledger) From(index uint32) Source { return Source{s, index} }
func (s Source) Transfer(recipient PublicKey, amount uint64) (Plan, error) {
	return s.ledger.Build(Call{Method: Transfer, Source: s.index, Recipient: recipient, Quantity: amount})
}

func (s Ledger) Mint(amount uint64) (Plan, error) {
	return s.Build(Call{Method: Mint, Quantity: amount})
}

func (s Ledger) Build(c Call) (Plan, error) {
	if s.program == nil {
		return Plan{}, errors.New("uninitialized ledger")
	}
	plan, e := s.program.registry.Build(s.snapshot(), merkle.Call{
		Method: c.Method, Source: c.Source, Target: c.Target, Allocation: c.Allocation,
		Arguments: map[string][]byte{"quantity": le.AppendUint64(nil, c.Quantity), "quote": le.AppendUint64(nil, c.TokensPerSat), "recipient": c.Recipient[:]},
	})
	if e != nil {
		return Plan{}, e
	}
	return s.program.plan(plan), nil
}

func (p *Program) plan(r merkle.Plan) Plan {
	return Plan{Next: Ledger{p, tree{r.Next.Tree}, r.Next.Count, r.Next.Counter}, Outputs: r.Outputs, Witness: r.Witness, Signer: r.Signer}
}

// Unlock attaches the asset signature after funding and change are fixed.
func (p Plan) Unlock(t *tx.Transaction, sig []byte) error {
	u, e := uca.RegistryUnlock(t, len(p.Outputs), p.Witness, sig)
	if e != nil {
		return e
	}
	t.Inputs[0].UnlockingScript = u
	return uca.VerifyInput(t, 0)
}
