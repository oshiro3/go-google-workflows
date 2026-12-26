# 開発の進め方

- モジュールのパスは `github.com/oshiro3/go-google-workflows` とする。リポジトリのルートに `go.mod` を置く
- モジュールのルートのパッケージ（`workflows`）は、別名 `wf` で import する（`import wf "github.com/oshiro3/go-google-workflows"`）。コードと文書は、この別名で書く
- パッケージは次のように分ける

| パッケージ | 内容 |
|---|---|
| `workflows`（モジュールのルート） | 構文の定義、値、変数、式、解決、ResolvedAST、書き出し |
| `std` | 標準ライブラリの関数。`std/stdlib.json` から生成する |
| `connectors/<サービス>/<バージョン>` | コネクタのメソッドごとの構造体。CUE から生成する |

コネクタの CUE と、Go の構造体を生成するツールの置き場所と実行方法は、[connector](design/connector/design.md) に書く。

標準ライブラリの関数は、次の手順で更新する。

1. 人が公式の標準ライブラリのリファレンスを確認し、`std/stdlib.json` を書き直す。関数ごとに、名前、止まる関数か、値として使う名前か、引数の名前と省略できるかを書く。確認した日を `checked` に書く。リファレンスの説明の文は写さない。文書の本文は CC BY 4.0 で、写すと出典の表示が必要になるため
2. `std` で `go generate` を実行する。`tools/stdgen` が `calls_gen.go`、`functions_gen.go`、`values_gen.go` を書き直す
3. 生成したファイルもコミットする。`stdlib.json` と生成したファイルが食い違うと、`tools/stdgen` のテストが失敗する

`tools/stdgen` は Web を読まない。リファレンスの内容を `stdlib.json` に反映するのは人の責務とする。式の組み込み関数（`std/helpers.go`）は、数が少ないので手で書く。

テストの方針は [testing.md](testing.md) に書く。
