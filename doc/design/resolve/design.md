# 解決と ResolvedAST

解決で行う検査、違反の形、ResolvedAST と `Walk` を定める。方針は [architecture.md](../architecture.md) の「誤りは、デプロイの前にまとめて見つける」にある。

## 検査の範囲

解決で行う検査は、Cloud Workflows の公式の文書から判定できるものに限る。式の型と、変数が使われる前に代入されているかは、検査しない。

解決で止めるのは、Workflows の構文として正しくない定義である。構文との不整合（必須の引数の不足、引数と `params` の不一致、項目に合わない種類の値など）も、検査の対象である。動作はするが望ましくない書き方を指摘する検査（lint）は行わない。例えば、`shared` に書いた変数へ `parallel` の中で一度も代入していない場合は、エラーにしない。

値と変数の種類の検査は [expression](../expression/design.md)、コネクタの引数と返り値の検査は [connector](../connector/design.md) に書く。

## 違反

解決では、違反は最初の 1 つで止まらず、すべて返される。違反は、検査の種類を表す識別子（`Code`）、位置（サブワークフロー名とステップ名の並び）、英語のメッセージを持つ。違反が 1 つでもあれば、ResolvedAST は返されない。定義の誤りでは panic させない。ただし、`wf.Bind` に構造体へのポインタ以外を渡したときは、Go のプログラムの誤りとして panic する。

## ResolvedAST と Walk

- ResolvedAST は、解決を通った 1 つのワークフローを表す木である。項目はメソッドで読み、書き換えはできない
- 利用者の検査は、ResolvedAST を `Walk` でたどって書く。`Walk` は、すべてのノードを定義に書いた順に渡す。ノードの型は、構文の種類ごとに分かれる。型の名前は末尾を `Node` にする

| ノードの型 | 表すもの |
|---|---|
| `SubworkflowNode` | `main` とサブワークフロー |
| `StepNode` | ステップ |
| `AssignNode`、`CallNode`、`SwitchNode`、`ForNode`、`ParallelNode`、`TryNode`、`ReturnNode`、`RaiseNode` | 同じ名前の構文の本体 |
| `ConditionNode` | `switch` の条件 1 つ |
| `BranchNode` | `parallel` のブランチ 1 つ |
| `ExceptNode` | `try` の `except` |
| `StepsNode` | 入れ子のステップ列（`steps`） |
| `JumpNode` | `next` だけを持つステップの本体 |

- ステップには、利用者が目印（`Labels`）を付けられる。go-google-workflows は目印の中身を読まず、YAML にも出力しない。利用者の検査は、目印を ResolvedAST から読んで使う
