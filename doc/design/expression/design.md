# 値、変数、式

リテラル、変数への参照、式の木、穴、標準ライブラリの関数の書き方を定める。方針は [architecture.md](../architecture.md) の「値が決まる時点を区別する」「式は型を付けない木で表す」にある。

## 値

- リストは `wf.List{...}`、マップは `wf.Map{"key": 値}` で書く。それぞれ `[]any` と `map[string]any` の別名である
- マップは、解決で、キーと値の組のリストに変換される。並びは、キーの名前の順である。同じ定義からは、常に同じ順で出力される

## 穴

- 穴は `wf.Param("kind")` で書く。穴の種類は省略できる。種類を決めるときは、`wf.ParamInt("max_retries")` や `wf.ParamString("kind")` のように書く
- 文字列の一部に穴を置くときは、`wf.Str("projects/", wf.Param("project_id"))` と書く。`wf.Str` に書けるのは、文字列と穴だけである

## 変数

ワークフローの全体で使う変数は、構造体のフィールドとして宣言する（`wf.VarBool` など）。`for`、`except`、サブワークフローが作る変数の書き方は、[syntax](../syntax/design.md) の「変数を作る構文」に書く。

- 構造体のフィールドの変数は、関数 `wf.Bind` に通すと名前が付けられる。名前は、フィールド名の先頭を小文字にしたものである。タグ `wf:"..."` で指定もできる。`wf.Bind` を通していない変数を使うと、解決でエラーになる
- 変数の型は `wf.Var` を基本にする。種類を決めた変数（`wf.VarBool`、`wf.VarInt`、`wf.VarDouble`、`wf.VarString`、`wf.VarList`、`wf.VarMap`）は、`wf.Var` を埋め込んだ別の型で、`Field` や `Index` を `wf.Var` と同じように使える。`wf.VarAny` も同じ形の型で、種類を持たない。種類を決めた変数と並べて宣言するときに、種類がないことを明示するために使う。`wf.Var` と `wf.VarAny` の検査の扱いは同じである
- 別の構造体に同じ名前の変数があれば、Workflows の上では同じ変数になる。構文の誤りではないので、エラーにしない
- 変数のスコープは、Workflows の規則どおり、最初に代入した場所で決まる。Go で宣言した場所では決まらない
- 代入先（`assign` の代入先と、`call` の `result`）には、どの変数も書ける。`for` や `except` の外で先に代入した変数へ、その中で代入できる
- `for` や `except` の中だけで使う変数は、構造体のフィールドにせず、その場で作れる（`wf.NewVar("runResult")`）
- `for` と `except` が持つ変数のうち、種類を持つのは `for` の `index` だけで、整数とする。公式の構文リファレンス（2026-12-26 に確認）で種類が 1 つに決まるのが、0 から始まる `index` だけであるためである。関数に渡す引数の型は、どれも `wf.Var` にする。ほかの変数は、次の理由で種類を持たない
  - `in` を使う `for` の `value`：リストの要素によって変わる
  - `range` を使う `for` の `value`：範囲の値によって、整数か小数になる
  - `except` の `as`：マップと書かれているが、`raise` には文字列も書ける。そのときに `as` の変数が文字列になるかは書かれていない
- 種類を決めた変数（`wf.VarBool` など）や穴（`wf.ParamInt` など）を、種類の合わない項目に書くと、解決でエラーになる。種類を持たない式と変数は検査しない

## 式

- 式の中の変数、関数、演算子が Go の値になるので、存在しない変数や関数の参照を検査できる
- 式に型は付けない。後から型を付けられる形にしておく
- 演算子は `wf.Eq`、`wf.And` のような関数で書き、標準ライブラリの関数は `std.TimeFormat` のように、モジュール名と関数名をつなげた名前で書く。かっこは、優先順位に合わせて書き出しが付ける（下の「かっこの付け方」を参照）
- 式の木で表せない記法のために、文字列をそのまま書く手段（`wf.RawExpr`）を残す。使った箇所は検査されず、ResolvedAST から一覧できる

## かっこの付け方

演算子の優先順位は、公式のデータ型のリファレンスの「Order of operations」の表に従う（<https://docs.cloud.google.com/workflows/docs/reference/syntax/datatypes>、2026-12-26 に確認）。結び付きの強い順に次のとおりである。

| 優先順位 | 演算子 |
|---|---|
| 1 | `()` |
| 2 | `.`、`[]` |
| 3 | `not` |
| 4 | 単項の `-` |
| 5 | `*`、`/`、`//`、`%` |
| 6 | `+`、`-` |
| 7 | `<`、`<=`、`>=`、`>`、`==`、`!=`、`in` |
| 8 | `and` |
| 9 | `or` |

- `not` は比較より強く結び付く。`wf.Not(wf.Eq(a, b))` は `not (a == b)`、`wf.Eq(wf.Not(a), b)` は `not a == b` と書き出される
- リファレンスには、同じ優先順位の演算子がどちらから結び付くかが書かれていない。そのため、二項演算の被演算子が同じ優先順位の演算子のときは、左右どちらでもかっこが付けられる（`(a - b) - c`）
- 単項の `-` の後ろに単項の `-` か負の数が続くときは、かっこが付けられる（`-(-a)`）
- `wf.RawExpr` の本文は中身が分からないので、演算子の被演算子になるときは常にかっこが付けられる
- これらの規則は、`precedence_test.go` のテストを仕様とする

## 標準ライブラリ

- 関数の一覧と引数は、公式の標準ライブラリのリファレンス（<https://docs.cloud.google.com/workflows/docs/reference/stdlib/overview>、2026-12-26 に確認）から写し、`std/stdlib.json` に書く。Go のコードは、`tools/stdgen` がこの表から生成する。リファレンスが変わったら、表を書き直す。手順は Skill の [update-stdlib](../../../.claude/skills/update-stdlib/SKILL.md) に書く。表がリファレンスと合っていることは、人が確かめる
- リファレンスには「すべての関数は `call` で呼べるが、式の中では止まらない（non-blocking）関数しか使えない」と書かれている。そのため、関数ごとに次の書き方を用意する

| 関数の種類 | `call` で呼ぶ | 式の中で使う |
|---|---|---|
| 止まる関数（`http.*`、`sys.log`、`sys.sleep`、`events.await_callback`、`experimental.executions.map`、`experimental.executions.run`） | 構造体 `std.HTTPGet`、`std.SysLog` など | 書けない |
| ほかの関数 | 構造体 `std.TextSplitCall` など（名前の末尾に `Call` が付く） | 関数 `std.TextSplit(s, "-")` など |
| 式の組み込み関数（`double`、`int`、`string`、`keys`、`len`、`default`、`if`、`get_type`） | なし | 関数 `std.Int(x)` など。`in` は演算子 `wf.In` で書く |
| 値として使う名前（`http.default_retry`、`retry.always` など） | なし | 変数 `std.HTTPDefaultRetry` など。`retry` の `Policy` や `Predicate` に書く |

- 構造体の引数の項目は `any` 型で、値を入れなかった項目は出力されない。リファレンスで必須の引数を書かなかったときは、違反 `call-args` になる
- 式の中で使う関数の省略できる引数は、必須の引数の後ろに可変長引数として渡す（`std.TimeFormat(t, "Asia/Tokyo")`）。数が多すぎるときは、違反 `call-args` になる
- `wf.Func` に止まる関数の名前を書くと、違反 `blocking-in-expr` になる。止まる関数の一覧は、式のリファレンスの「Blocking calls」に従う
