# コネクタ

コネクタの構造を CUE で定義し、Go の構造体を生成する方法を定める。方針は [architecture.md](../architecture.md) の「コネクタの構造を CUE で定義する」にある。

## CUE の定義

- CUE の定義は、人が書いて管理する
- Discovery にない Workflows 固有の情報も、同じ CUE のファイルに書く。完了を待つメソッドかどうかと、`executions.run` のような Workflows 独自のメソッドが該当する。返り値の型には、コネクタのリファレンスに書かれた型を書く
- CUE の定義が満たす形は、CUE のスキーマ（`#Method`）として書く。定義が `#Method` に合うかは、生成するツールで検査される。`cue` コマンドは使わない
- `#Method` の項目は、呼び出し名（`call`）、ボディ以外の引数（`args`）、ボディの型（`body`）、返り値の型（`response`）、完了を待つかどうか（`waits`）の 5 つである。サービスの CUE の `methods` のキーが、生成する Go の構造体の名前になる。必須の引数は CUE の `!` で書く。送出する例外のタグは `waits` から決まるので、メソッドごとには書かない
- 引数、ボディ、返り値の型は、CUE の型として書く。入れ子の型は CUE の参照、自由なキーのマップは `[string]: T`、列挙値は `|` で書く
- サービスごとの固有の内容は、CUE のファイルのコメントか `doc.go` に書く
- サーバーが値を入れる項目（Discovery で `readOnly` のものや、説明に「呼び出し側は入れない」と書かれたもの）は、リクエストの型に書かない
- `args` に `body` と `connector_params` は書けない。どちらも Workflows が決めた引数名で、`body` は `#Method` の `body`、`connector_params` は全メソッド共通の型で表す

## 生成する Go の構造体

- 呼び出しは、メソッドごとに生成した Go の構造体で書く。引数名の誤りは、Go のコンパイルで見つかる
- 生成する構造体の項目の型は、すべて `any` にする。どの項目にも、式、変数、穴を書ける必要があるためである。CUE に書いた型は、解決の検査で使う。検査されるのは、Go の値を直接書いたときの値の種類、入れ子の構造体の型、列挙値、必須の引数の不足、種類の違う変数と穴である。種類を持たない式と変数は検査しない
- `body` を持つメソッドでは、`Body` は必須の引数になる
- `connector_params` の型（`wf.ConnectorParamsType`）は、コネクタのリファレンスの「Invoke a connector call」に書かれた `timeout`、`polling_policy`（`initial_delay`、`multiplier`、`max_delay`）、`skip_polling`、`scopes` を持つ
- 型の検査で見つかる違反は、必須の引数や項目の不足が `call-args`、型にない引数や項目が `unknown-field`、値の種類や列挙値の違いが `kind-mismatch` である。整数は、小数を求める項目にも書ける。`null` は、どの項目にも書ける
- 生成する構造体の項目名は、CUE のキーの先頭を大文字にしたものである。`_` は除き、続く文字を大文字にする（`max_delay` は `MaxDelay`）。単語 `id` は `ID`、`ids` は `IDs` と書く（`workflow_id` と `workflowId` は `WorkflowID`）。返り値を入れる変数（`Result`）と `ConnectorParams` は、すべてのメソッドの構造体が同じ形で持つ

## 返り値の型の検査

`Result` に書いた変数には、そのメソッドの返り値の型が結び付く。結び付いた変数から `.Field(...)` と `.Index(...)` でたどった経路に、型にない項目があると、解決でエラーになる。

- その変数にほかの代入があるとき、返り値の型を書いていないとき、自由なキーのマップに入った先は、検査しない
- 型は代入で伝わらない
- 列挙値との比較の検査は、最初の版には入れない

## 構造を持たないメソッドの呼び出し

コネクタの構造は、ほかの部分より後に作る。構造をまだ持たないメソッドは、`wf.Call` で書く。

- 書けるのは `googleapis.` で始まる呼び出しだけで、メソッド名と引数は検査しない
- 使った位置は、ResolvedAST から一覧できる
- 構造ができた後も、CUE にまだ書いていないメソッドを呼ぶ手段として残す

## ファイルの置き場所と生成ツール

```
go-google-workflows/
├── go.mod                  本体。cuelang.org/go に依存しない
├── *.go                    パッケージ workflows
├── std/
├── connectors/
│   ├── pubsub/
│   │   └── v1/                 パッケージ pubsub
│   │       ├── doc.go          Discovery の URL と go:generate
│   │       ├── types.cue       複数のリソースで使う型。人が書く
│   │       ├── topics.cue      projects.topics.* のメソッドと、そこだけで使う型
│   │       ├── types_gen.go    生成物。コミットする
│   │       └── topics_gen.go
│   └── bigquerydatatransfer/v1/  storagetransfer/v1/  workflowexecutions/v1/
└── tools/connectorgen/
    ├── go.mod              ツール。cuelang.org/go を使う
    ├── schema.cue          #Method
    └── main.go
```

### コネクタを増やすときのルール

- CUE は、サービスとバージョンごとのディレクトリ（`connectors/<サービス>/<バージョン>/`）に、生成先の Go のパッケージと同じ場所に置く
- サービス名は Discovery ドキュメントのサービス名（`bigquerydatatransfer` など）、バージョンは Discovery のバージョン（`v1`、`v1beta1` など）にする。パッケージ名はサービス名にする。import のパスは `.../connectors/pubsub/v1`、パッケージ名は `pubsub` になる
- 同じ名前のメソッドでも、バージョンが違えば別のパッケージに入る。1つのワークフローで2つのバージョンを使うときは、import に別名（`pubsubv1` など）を付ける
- 型はバージョンごとに定義し、バージョンをまたいで共有しない。Discovery の `schemas` はバージョンごとに別のもので、同じ名前の型でも項目が違うことがあるためである
- メソッドは、リソースの名前のファイルに書く。`projects.topics.publish` は `topics.cue` に書く。そのリソースのメソッドだけが使う型も同じファイルに書く。複数のリソースのメソッドが使う型は `types.cue` に書く
- 使うことになったメソッドだけを定義する。サービスの全メソッドは定義しない
- Discovery の URL は `doc.go` のパッケージのコメントに書く。メソッドのないサービスは `doc.go` だけを置く

### 生成ツール

- CUE を読むのは、Go の構造体を生成するツールだけである。ツールは、Go のパッケージ `cuelang.org/go` で CUE を直接読む。ディレクトリの CUE ファイルは1つの CUE パッケージとして読まれるので、ほかのファイルの定義を参照できる
- 1つの CUE ファイルから、1つの `<ファイル名>_gen.go` が生成される。メソッドも、メソッドから参照される定義も書かれていないファイルからは、何も生成されない。どの CUE ファイルからも生成されない `_gen.go` は、生成のときに消される
- ツールは、次の場合にエラーにする
  - ディレクトリ名がバージョンの形（`v1`、`v1beta1` など）でない
  - CUE のパッケージ名がサービス名と違う
  - `call` が `googleapis.<サービス>.<バージョン>.` で始まらない
  - メソッドが、そのリソースの名前のファイルに書かれていない
  - メソッドが `#Method` に合わない
- ツールは、本体とは別の Go のモジュールにする。`cuelang.org/go` とその間接の依存を、本体の `go.mod` に入れないためである
- `#Method` はツールが持ち、読み込むときに各メソッドへ当てる。サービスの CUE には `import` を書かない。CUE のモジュール（`cue.mod`）も作らない
- 生成は `go generate ./connectors/...` で実行する。各ディレクトリの `doc.go` に、`go run -C ../../../tools/connectorgen . ../../connectors/<サービス>/<バージョン>` を `go:generate` として書く。ツールが別のモジュールなので、`-C` でツールのディレクトリに移って実行する。生成物はコミットする。テストで、再生成した結果とコミット済みのファイルが一致することと、余分な `_gen.go` がないことを確かめる
- `cuelang.org/go` v0.18.1 で試作し、必須（`!`）と省略可（`?`）の区別、型の参照、列挙値、自由なキーのマップ、リストの要素の型を読めることと、`#Method` に合わない定義がエラーになることを確認した
