# 対応範囲

Go の型は、最初の版から全構文の分を用意する。未対応の構文を使うと、解決でエラーになる。後から対応を足しても、型の形は変わらない。

| 対象 | 最初の版 | 最終 |
|---|---|---|
| 構文 | `assign`、`call`、`switch`、`for`（`value` と `in`）、`parallel`（`shared` と `for`）、`try`、`retry`、`except`、`raise`、`return`、`next` | 公式の構文リファレンスの全構文 |
| 式 | 17 個の演算子、フィールド、添字、穴。標準ライブラリの全関数と、式の組み込み関数 | 最初の版と同じ |
| コネクタ | 構造を持たない呼び出しの型（`wf.Call`）で書く。メソッド名は文字列、引数はマップで、検査はしない | BigQuery Data Transfer、Storage Transfer、Pub/Sub、Workflow Executions の 7 メソッドから構造を用意する。必要になったメソッドを CUE に書き足し、Go の構造体を生成する |
