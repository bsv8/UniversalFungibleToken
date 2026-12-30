# Universal Fungible Token（UFT）

[UFT V1 设计和交易布局](docs/README.md) · [Hub 转移适配](../UniversalCovenantAssetHub/docs/UCA-20.md) · [离线场景](../BSV8_Engineering/unit/uft/README.md)

Go 模块 `github.com/bsv8/UniversalFungibleToken` 使用相邻仓库 `../UniversalCovenantAsset` 的 Go 登记模板。Go 1.26 或以上环境中执行 `go build ./...`。当前为离线实现，不负责联网、选币、密钥保管、广播或确认跟踪。

## 合约源码

[uft/manifest](uft/manifest) 声明状态、叶子、参数和方法。六份 BSF 入口通过 [BSF](../BitcoinScriptFunctions/docs/README.md) 调用 [common.bsf](uft/common.bsf) 和 [market.bsf](uft/market.bsf) 中的业务函数。Go SDK 通过 embed 加载 manifest 和 BSF 源文件，编译时内联函数。开发时需将 BitcoinScriptFunctions 放在 UFT 的同级目录。修改脚本后需重新构建，已有资产必须使用与发行时一致的程序。

| 编号 | 业务脚本 | 作用 |
| --- | --- | --- |
| 0 | [transfer.bsf](uft/transfer.bsf) | 公钥转移、拆分、挂牌与撤销 |
| 1 | [move.bsf](uft/move.bsf) | 已有余额之间的转账和合并 |
| 2 | [buy.bsf](uft/buy.bsf) | 购买到公钥 |
| 3 | [buymore.bsf](uft/buymore.bsf) | 购买到已有位置 |
| 4 | [mint.bsf](uft/mint.bsf) | 创始人增发 |
| 5 | [burn.bsf](uft/burn.bsf) | 创始人销毁 |

[UCA 登记树模板](../UniversalCovenantAsset/docs/登记树模板.md)负责装配和证明。UFT 的 Go 代码提供发行、类型转换、交易构造和回放接口。

## Go 调用

1. 用 `uft.New(config)` 编译指定深度的程序，调用 `program.Issue(supply, metadata)` 取得发行交易前两个输出。补齐创始人 P2PKH 输入 0、资金和找零后，使用 ALL|FORKID 签名。
2. 用 `program.Open(tx, supply, metadata)` 核验发行，记录可信的 `chain.AssetID`。已知资产须与预期发行 Outpoint 比对。离线交易需提供真实的前序输出。
3. 用 `chain.State.Leaf(index)` 读取余额，选定来源后执行 `chain.State.From(index).Transfer(recipient, amount)`。增发用 `chain.State.Mint(amount)`。其余操作通过 `Build` 传入 Call。
4. 以当前登记输出为输入 0，按顺序添加 `plan.Outputs`，再添加资金和找零。检查实际交付、收款及费用。若 `plan.Signer` 非空，以该密钥对最终交易的输入 0 签名，传入 DER 签名加 0x41。公开购买传 nil。调用 `plan.Unlock(tx, sig)` 装配并执行资产输入，独立签署和验证资金输入。
5. `chain.Follow(tx)` 返回新快照并保持原资产身份。只有核验交易来源、资金输入和链上有效性之后才能把候选状态用作可信余额。`plan.Next` 只表示预计交付。

以下为单独的构造示例，均基于同一个 `state`。每次调用都应检查返回的 error。

```go
gift, err := state.From(0).Transfer(bob, 300)
listing, err := state.Build(uft.Call{Method: uft.Transfer, Source: 0, Recipient: alice, Quantity: 300, TokensPerSat: 100})
move, err := state.Build(uft.Call{Method: uft.Move, Source: 0, Target: 2, Quantity: 20})
buy, err := state.Build(uft.Call{Method: uft.Buy, Source: 1, Recipient: bob, Quantity: 2})
more, err := state.Build(uft.Call{Method: uft.BuyMore, Source: 1, Target: 2, Quantity: 1})
mint, err := state.Mint(1000)
burn, err := state.Build(uft.Call{Method: uft.Burn, Source: 0, Quantity: 50})
```

`Quantity` 在 BUY 和 BUYMORE 中是支付给卖方的 sat 数，其他方法中是代币数量。部分 TRANSFER 和 BUY 默认追加，传入 `Allocation: &index` 可选择空位置。MINT 只追加。完整的签名和回放示例见[离线测试](../BSV8_Engineering/unit/uft/uft_test.go)。
