module github.com/bsv8/UniversalFungibleToken

go 1.26.0

require (
	github.com/bsv-blockchain/go-sdk v1.7.2
	github.com/bsv8/BitcoinScriptFunctions v0.0.0 // indirect
	github.com/bsv8/UniversalCovenantAsset v0.0.0
)

require (
	github.com/mrz1836/go-whatsonchain v1.3.0 // indirect
	github.com/pkg/errors v0.9.1 // indirect
	golang.org/x/crypto v0.57.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)

replace github.com/bsv8/UniversalCovenantAsset => ../UniversalCovenantAsset

replace github.com/bsv8/BitcoinScriptFunctions => ../BitcoinScriptFunctions
