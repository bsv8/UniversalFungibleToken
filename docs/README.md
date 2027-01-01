# Universal Fungible Token（UFT）V1 与 V2

## V2 权限组合

[V2 清单](../uft/manifest2) 由 NewV2 接收 BurnPolicy。mintable、issuerBurnable、holderBurnable 彼此独立。两项销毁开关分别控制发行人和普通持有人销毁自己的余额，均需对应叶子持有人签名。MINT 由发行人授权，Recipient 指定接收人，省略时默认发行人。V1 仍通过 New 加载。

[合约介绍与追加修订](../../UniversalCovenantAsset/docs/签名记录.md#追加修订)独立于权限。下文描述 V1。

## V1

[项目入口](../README.md) · [UCA 框架](../../UniversalCovenantAsset/docs/README.md)

**Go 离线实现。** UFT V1 基于 UCA 契约模板实现同质化代币。UFT 选择单树登记和按叶子挂牌的市场规则。每种代币由一个 UCA 登记合约维护。交易花费当前登记 UTXO，生成承载新账本根的后继 UTXO。持有人凭公钥控制各自的登记余额。发行后，普通转移、挂牌和成交均无需创始人参与。

## 发行与身份

资产唯一标识为发行输出的 `assetId = genesisTxId:vout`。后继交易改变当前可花费的 Outpoint，资产身份保持不变。相同的名称、创始人公钥或合约内容不能替代发行输出身份。

创始人用 `issuer` 对发行交易的输入签名，签名须覆盖发行合约输出和发行元数据。初始登记在位置 0，归创始人所有，数量等于初始供应量，未挂牌。创始人对其他持有人的余额没有管理权。

钱包从可信发行输出核验发行授权和初始状态，沿实际花费关系确认当前登记合约。发行交易的最终 TXID 在交易形成后确定。Go 的 Chain 从已验签的发行交易取得 assetId，逐笔核对前序 TXID、输出编号和完整脚本。assetId 不重复写入 MAP。孤立的脚本副本无法证明发行来源。

## 数据结构

以下为逻辑字段。UCA 公共识别字段采用 [MAP SET 布局](../../UniversalCovenantAsset/docs/交易布局与调用约定.md#全量-map-布局)，其中逻辑上的 `standard` 对应 MAP 的 `app`。UFT 的账本状态用根哈希表示，不在每个输出中重复全部叶子。

```yaml
standard: uca
standardVersion: 1
protocol: uft
version: 1

immutable:
  key: bytes
  issuer: publicKey
  mintable: bool
  maxDepth: uint8

state:
  supply: uint64
  root: bytes32
  leafCount: uint64

metadata:
  logo:
    seedHash: bytes32
    mimeType: string
  description:
    seedHash: bytes32
    mimeType: string

leaf:
  owner: publicKey
  amount: uint64
  tokensPerSat: uint64
```

- `key` 是代币的业务标识。公钥采用 33 字节压缩公钥原始字节。
- `metadata` 仅随发行交易发布。Logo 和说明文档分别以 [BitFS](../../BSV8_Engineering/docs/BitFSProtocol/README.md) SeedHash 引用，各自携带 MIME 类型。钱包按资产身份读取发行资料。
- `supply` 是当前总供应量，始终等于全部有效叶子的数量之和，含挂牌余额。代币只计整数，无小数位，数量独立于合约 UTXO 的 sat 面额。
- `owner` 属于 UFT 叶子。同一个公钥可以持有多片叶子，甚至多片内容完全相同的叶子。每片叶子可独立挂牌。
- `tokensPerSat` 为零表示未挂牌，正数表示每支付 1 sat 购买的代币数量。没有单独的价格、份数或冻结余额字段。

## 单树登记与证明

余额和卖单共用一棵按位置编号的二叉 Merkle Tree。发行时固定最大验证层数 `maxDepth`，容量为 `2^maxDepth` 个位置。实际树高由已分配的位置数决定。对于至少一个位置，树高为 `ceil(log2(leafCount))`。编号从 0 开始，业务接口以 uint32 表示位置，最多可寻址 2³² 个位置。

| 操作 | 位置变化 | leafCount |
| --- | --- | --- |
| 修改 | 原位更改余额、公钥或报价 | 不变 |
| 追加 | 使用原 leafCount 作为新编号，容量已满时禁止追加 | 加一 |
| 释放 | 余额耗尽后将原位置置空 | 不变 |
| 复用 | 证明已分配的位置为空，再写入新叶子 | 不变 |

释放不移动其他叶子，树高不回退。一个编号可以在不同时间属于不同的人。即使所有位置都曾分配过，仍可复用已释放的位置。

交易提供受影响的旧叶子、编号及相对于当前根的证明。合约按编号决定左右顺序，核对旧根，验证授权及数量变化，重算新根并约束后继输出。双叶更新必须证明两个不同位置属于同一旧状态，计算新根时同时纳入两处变化。追加还需验证插入位置及必要的扩层。历史交易保持不变。

钱包或索引服务可从发行开始按顺序重建登记表，按公钥列出全部有效位置，分别统计可用量和挂牌量。交易须公开足以重建变化的数据。索引服务提供发现和证明，合约依据当前根验证。单片证明只能确认该位置的状态，不能证明服务列出了某个公钥的全部余额。

面向钱包的来源选择与多笔规划见 [Hub 转移适配](../../UniversalCovenantAssetHub/docs/UCA-20.md)。

## 六个方法

[合约源码](../README.md#合约源码)由 [manifest](../uft/manifest)、六份 BSF 入口和两份 BSF 函数库组成。[公共函数](../uft/common.bsf)检查数量、目标挂牌状态和扣减后的余额，并生成空叶子和空付款槽。[市场函数](../uft/market.bsf)复用公共函数，计算成交数量、判断剩余余额能否继续挂牌并清理交付时的临时数量。BUYMORE 比 BUY 多传入目标余额和报价，因此两个入口分别调用 quoteAfterBuyMore 和 quoteAfterBuy 读取不同栈位置的原报价。

每份脚本在 inputs 上依次返回 A 和 B 的 owner、amount、tokensPerSat，再返回新 supply、付款金额、收款公钥和签名公钥。未使用的记录或付款槽填零。框架约定见 [UCA 登记树模板](../../UniversalCovenantAsset/docs/登记树模板.md)。

编号和参数顺序如下。表中只列业务参数，签名、证明、追加或复用的位置及 UCA 公共数据由交易构造层处理。所有数量与付款参数均为正整数，运算不得溢出，扣减不得超过余额。

| 编号 | 方法与参数 | 授权 | 效果 |
| --- | --- | --- | --- |
| 0 | `TRANSFER(sourceIndex, recipient, amount, tokensPerSat)` | 来源持有人签名 | 全量时原位修改，部分时拆出独立登记 |
| 1 | `MOVE(sourceIndex, targetIndex, amount)` | 来源持有人签名 | 向另一片已有余额转账，同公钥全额转入即合并 |
| 2 | `BUY(sourceIndex, recipient, satoshis)` | 满足挂牌付款条件 | 全部成交时原位交付，部分成交时为接收公钥分配独立登记 |
| 3 | `BUYMORE(sourceIndex, targetIndex, satoshis)` | 满足挂牌付款条件 | 将买到的数量计入另一片已有余额 |
| 4 | `MINT(amount)` | 创始人签名且 mintable 为真 | 追加创始人新登记，供应量同步增加 |
| 5 | `BURN(sourceIndex, amount)` | 创始人签名 | 仅销毁创始人名下余额，供应量同步减少 |

`sourceIndex` 和 `targetIndex` 为 uint32，`recipient` 为 publicKey，`amount`、`tokensPerSat` 和 `satoshis` 为 uint64。报价参数允许为零。普通转移与成交均保持总供应量不变。

### 管理和转移

- TRANSFER 全量转给自己时，设置正数报价即可挂牌或改价，设置零即可撤销。转给其他公钥时，交付的余额强制取消挂牌。
- TRANSFER 部分转给自己时，可以在拆分的同时为新叶子设置报价。部分转给他人时，新叶子未挂牌。持有人主动部分转出已挂牌余额时，来源剩余余额也取消挂牌。
- MOVE 和 BUYMORE 的接收位置必须是另一片有效、未挂牌的叶子。不能借转入改变他人的卖单。MOVE 部分转出时适用同样的来源撤牌规则。来源耗尽且未原位交付时释放该位置。

### 挂牌与部分成交

每个挂牌叶子是一张独立卖单。买方指定支付的整数 sat，卖方无需在线或再次签名。合约验证同一笔交易直接向原卖方公钥对应的收款脚本支付指定金额，并交付计算出的代币数量。

```text
buyAmount = satoshis × source.tokensPerSat
remaining = source.amount − buyAmount
```

来源必须已挂牌，购买量不得超过挂牌余额。买方收到的余额未挂牌。部分成交后，仍可成交的卖单保持原报价。购买计算无需除法或舍入。

例如 Alice 的位置 0 有 10,000 个代币。她调用 `TRANSFER(0, Alice, 3000, 100)`，保留 7,000 个未挂牌代币，将 3,000 个拆到位置 1 挂牌。Bob 调用 `BUY(1, Bob, 5)`，直接付给 Alice 5 sat，得到 500 个代币。位置 1 还剩 2,500 个，报价仍为每 sat 100 个。若 Bob 接着用 BUYMORE 将剩余 2,500 个买入自己的已有余额，Alice 再收到 25 sat，位置 1 释放。

整数乘法仍可能留下不足 1 sat 对应数量的余额。例如 1,050 个按每 sat 100 个挂牌，支付 10 sat 后余 50 个，按原报价无法再成交。这 50 个仍归卖方，计入供应量。合约自动将剩余报价归零，卖方可以重新挂牌。

### 增发与销毁

`mintable` 在发行时永久确定。创始人无法通过修改后继合约恢复已放弃的增发权。MINT 只接受数量，以当前 leafCount 为新编号，向 issuer 追加一片未挂牌叶子。即使有空位也不复用，不增加已有叶子的余额。没有追加容量时拒绝增发。BURN 可直接销毁创始人指定位置的已挂牌余额，部分销毁会同时撤牌，不得直接扣减其他人的余额。销毁至零时保留登记合约及原资产身份，释放耗尽的位置。

| mintable | 增发 | 销毁至零 | 归零后重新增发 |
| --- | --- | --- | --- |
| true | 允许 | 允许 | 有追加容量时允许，仍限创始人名下 |
| false | 禁止 | 允许 | 永久禁止 |

## Go 交易布局

[发行与回放](../genesis.go)使用输出 0 的 1 sat 合约，随后为 0 sat 的 `OP_FALSE OP_RETURN` 输出，写入 MAP 地址和 SET。两个输出依次写 app=uca、standardVersion=0x01、protocol=uft、version=0x01、role。输出 0 使用 ASCII contract，输出 1 使用 ASCII genesis。发行声明依次写 logo、logoMime、document、documentMime，两份 SeedHash 使用原始 32 字节，MIME 为文本。后继交易只继承账本，不重复声明。输入 0 使用创始人的 P2PKH 输出，签名类型为 ALL|FORKID。调用者向 Open 提供预期发行配置、初始数量及元数据。

后继交易的输入 0 花费上一笔输出 0。输出 0 为 1 sat 后继合约，购买时输出 1 精确支付给原卖方的 P2PKH 脚本。其他输出序列化合计最多 68 字节。资产输入自栈底向上为 `tail sig witness prevouts preimage`，使用 [Go Registry 模板](../../UniversalCovenantAsset/registry.go)。公开购买的 sig 为空，其他签名为 DER 加 0x41。

[登记声明](../uft/manifest)按 app、standardVersion、protocol、version、role、key、issuer、mintable、maxDepth、supply、root、leafCount 顺序写一条 MAP SET。版本、布尔和深度为单字节，计数、代币量和报价为 8 字节无符号小端。业务标识 key 使用 1 至 255 字节 UTF-8。UFT 使用独立的登记模板，支持完整 uint64 数量。

### 证明与脚本

[树](../../UniversalCovenantAsset/merkle/tree.go)的位置从根到叶按编号的高位到低位决定左右。叶子为 SHA256(owner || amount || tokensPerSat)，空位置对 49 个零字节做相同计算。内节点为 SHA256(left || right)。叶子和内节点的原像分别为 49 和 64 字节。未分配区域用对应层级的空子树根补齐。

[manifest](../uft/manifest) 的 tree.proof 指向 [BSF 标准证明脚本](../../BitcoinScriptFunctions/std/merkle/update.bsf)。[通用展开器](../../BitcoinScriptFunctions/docs/README.md)按发行深度展开单层验证片段。witness 依次编码以下内容，编号与数值均为小端。

| 数据 | 字节 | 说明 |
| --- | ---: | --- |
| 方法编号 | 1 | 0 至 5 |
| 位置 A、位置 B | 4 + 4 | A 通常为来源，MINT 由构造层填入 leafCount 并由脚本核对。B 为第二次更新位置 |
| 数量、报价 | 8 + 8 | 购买时数量为 sat。仅向自己 TRANSFER 可设非零报价 |
| 接收公钥 | 33 | TRANSFER、BUY 使用 |
| 原叶 A、原叶 B | 49 + 49 | 未使用的固定字段填零 |
| 接收公钥 Y 坐标 | 32 | 仅 TRANSFER、BUY 附带，小端。脚本校验压缩公钥对应的曲线点 |
| 路径 | 每层 32 | 每个受影响位置按从叶到根的顺序提供兄弟哈希 |

交易构造和花费校验执行相同的业务指令。先验证 A 并更新根，再用中间根验证 B。只有一次更新时省略第二条路径。追加导致扩层时，以原根为左子树、同高空树为右子树，验证新位置为空后写入。末尾不得夹带多余证明数据。

## 实现边界

Go 版支持指定可信发行信息的离线签名验证、交易构造和顺序回放。[单元场景](../../BSV8_Engineering/unit/uft/README.md)使用本地 Bitcoin Script 解释器，不验证矿工接收、区块确认、链重组、在线索引或 TypeScript 互通。模板按 maxDepth 展开，交易体积会随预设上限增加。
