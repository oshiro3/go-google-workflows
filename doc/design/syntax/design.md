# 構文の定義

ワークフロー、サブワークフロー、ステップを表す Go の型と、その書き方を定める。方針は [architecture.md](../architecture.md) の「構文と 1 対 1 に対応させる」「定義は Go の値として組み立てる」「変数は、それを作る構文が持つ」にある。

構文の定義は、Google Cloud の公式の文書に合わせる（<https://docs.cloud.google.com/workflows/docs/apis>）。

## 定義の組み立て方

ステップ名は、利用者が明示的に書く。

- 呼んだ順にステップを記録する書き方（`b.Step("init").Assign(...)`）は、最初の版では作らない。必要になれば、内部で値の型を組み立てる書き方として足す
- 組み立て中のワークフローを、パッケージがグローバルに持つ形は採らない
- `assign` の行は `wf.Set(代入先, 値)` で書く。行の型はフィールド名の付いた構造体（`Target`、`Value`、`Comment`）で、コメントを付ける行はフィールド名を付けて書く。フィールド名を省いた構造体は、`go vet` が警告するので使わない

## 変数を作る構文

`for` の `value` と `index`、`except` の `as`、サブワークフローの `params` は、その構文が持つ。関数 `wf.For` と `wf.Except` が変数を作り、本体を返す関数に引数として渡す。サブワークフローは、関数 `wf.Subworkflow` で作り、`params` の変数を `self.Param` で宣言する。既定値を持つ引数は `self.ParamDefault("country", "England")` で宣言し、`params: [..., country: England]` と出力される。既定値を持つ引数は、呼び出しで省略できる。公式の文書には既定値に式を書けるかが書かれていないので、既定値はリテラル（null、真偽値、数値、文字列と、それらだけを含むリストとマップ）に限る。リテラルでないときは、違反 `invalid-default` になる。式の中でサブワークフローを呼ぶときは、`nameMessage.Expr("Ada", "Lovelace")` と書き、`${name_message("Ada", "Lovelace")}` と出力される。引数は、`Param` と `ParamDefault` で宣言した順に並べる。末尾の既定値を持つ引数は省略できる。引数の数が合わないときは、違反 `subworkflow-args` になる。式の中で呼んだサブワークフローも、`Call` で呼んだときと同じく出力に含まれる。

```go
wf.For("job", wf.Param("jobs"), func(job wf.Var) wf.Steps {
	return wf.Steps{ /* job を使うステップ */ }
})

// index を使う for と、range を使う for
wf.For.Index("job", "i", wf.Param("jobs"), func(job, i wf.Var) wf.Steps {
	return wf.Steps{ /* job と i を使うステップ */ }
})
wf.For.Range("i", 1, 10, func(i wf.Var) wf.Steps {
	return wf.Steps{ /* i を使うステップ */ }
})

wf.Except("e", func(e wf.Var) wf.Steps {
	return wf.Steps{ /* e を使うステップ */ }
})

// サブワークフロー
walk := wf.Subworkflow("walk", func(self *wf.SubworkflowDef) wf.Steps {
	n := self.Param("n") // params: [n]
	return wf.Steps{ /* n を使うステップ。self.Call(...) で自分自身を呼べる */ }
})

// 呼び出し
walk.Call(wf.Args{"n": 10}).Result(result)
```

- 返す値の型は、`wf.For`、`wf.For.Index`、`wf.For.Range` が `*wf.ForLoop`、`wf.Except` が `*wf.ExceptClause`、`wf.Subworkflow` が `*wf.SubworkflowDef` である。`For` と `Except` は関数の名前に使っているので、型には別の名前を付ける
- `wf.For` は、メソッドを持つ関数の値として定義する。そのため、`wf.For(...)` と `wf.For.Index(...)` の両方を書ける
- `for` の中のステップには、`break` と `continue` という名前を付けられない。Workflows がジャンプ先として予約しているためで、付けると違反 `reserved-step-name` になる。`for` の外では使える
- `for`、`except`、サブワークフローのほかの構文は、構造体で書く。`Try` は本体として `Steps` か `Call`（`try` の直下に呼び出しを 1 つ書く形）のどちらか一方と、`Retry` と `Except` を、`Parallel` は `For` か `Branches` を項目として持つ
- `parallel` のブランチは変数を持たないので、構造体で書く。`Parallel` の `Branches` に、名前とステップ列の組（`wf.Branch{Name, Steps}`）を並べる
- `for` と `except` が持つ変数の扱いは、[expression](../expression/design.md) の「変数」に書く

## サブワークフロー

- 2 つのサブワークフローが互いを呼ぶ形は、対象外とする。必要になったときに対応する
- 名前が同じで中身も同じサブワークフローの定義が複数あるときは、1 回だけ出力する。名前が同じで中身が違う定義は、エラーにする
- 参照されていないサブワークフローは出力しない。エラーにはしない
