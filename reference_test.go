package workflows_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"

	wf "github.com/oshiro3/go-google-workflows"
	"github.com/oshiro3/go-google-workflows/std"
)

// The examples in testdata/reference are copied verbatim from the Workflows
// syntax reference. Each test writes the same workflow from a Go definition and
// checks that the output has the same structure and the same expressions.
// Formatting (indentation, quotes, comments, spaces in expressions) is ignored.

func httpGet(url any, result wf.Variable) std.HTTPGet {
	return std.HTTPGet{URL: url, Result: result}
}

func main(body func(self *wf.SubworkflowDef) wf.Steps) *wf.SubworkflowDef {
	return wf.Subworkflow("main", body)
}

type referenceCase struct {
	file string
	// stepsOnly is set when the example is a list of steps, not a whole workflow.
	// It is compared with the steps of main.
	stepsOnly bool
	// exprs replaces expressions of the reference before the comparison.
	// The writer adds parentheses to operators of the same precedence, because
	// the reference does not state how they group (see expression/design.md).
	exprs map[string]string
	w     wf.Workflow
}

func referenceCases() []referenceCase {
	return []referenceCase{
		{file: "variables-04.yaml", w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			var e wf.Var
			return wf.Steps{
				{Name: "fail", Do: wf.Try{
					Call:   httpGet("https://foo.bar", wf.NewVar("nope")),
					Except: wf.Except("e", func(v wf.Var) wf.Steps { e = v; return nil }),
				}},
				{Name: "returnError", Do: wf.Return{Value: e}},
			}
		})}},

		{file: "calls-03.yaml", w: wf.Workflow{Main: main(func(self *wf.SubworkflowDef) wf.Steps {
			input := self.Param("input")
			searchTerm, location, wikiResult := wf.NewVar("searchTerm"), wf.NewVar("location"), wf.NewVar("wikiResult")
			return wf.Steps{
				{Name: "checkSearchTermInInput", Do: wf.Switch{Conditions: []wf.Condition{{
					If:     wf.In("searchTerm", input),
					Assign: wf.Assign{wf.Set(searchTerm, input.Field("searchTerm"))},
					Next:   "readWikipedia",
				}}}},
				{Name: "getLocation", Do: std.SysGetEnvCall{Name: "GOOGLE_CLOUD_LOCATION", Result: location}},
				{Name: "setFromCallResult", Do: wf.Assign{wf.Set(searchTerm, wf.Index(std.TextSplit(location, "-"), 0))}},
				{Name: "readWikipedia", Do: std.HTTPGet{
					URL:    "https://en.wikipedia.org/w/api.php",
					Query:  wf.Map{"action": "opensearch", "search": searchTerm},
					Result: wikiResult,
				}},
				{Name: "returnOutput", Do: wf.Return{Value: wikiResult.Field("body").Index(1)}},
			}
		})}},

		{file: "conditions-09.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			a := wf.NewVar("a")
			return wf.Steps{
				{Name: "step1", Do: wf.Assign{wf.Set(a, 1)}},
				{Name: "step2", Do: wf.Switch{Conditions: []wf.Condition{{
					If: wf.Eq(a, 1),
					Steps: wf.Steps{
						{Name: "stepA", Do: wf.Assign{wf.Set(a, wf.Add(a, 7))}},
						{Name: "stepB", Do: wf.Return{Value: wf.Add("increase a to:", std.String(a))}},
					},
				}}}},
				{Name: "step3", Do: wf.Return{Value: wf.Add("default a=", std.String(a))}},
			}
		})}},

		{file: "iteration-05.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			list, sum := wf.NewVar("list"), wf.NewVar("sum")
			return wf.Steps{
				{Name: "assignStep", Do: wf.Assign{wf.Set(list, wf.List{1, 2, 3, 4, 5}), wf.Set(sum, 0)}},
				{Name: "loopStep", Do: wf.For("v", list, func(v wf.Var) wf.Steps {
					return wf.Steps{{Name: "getStep", Do: wf.Assign{wf.Set(sum, wf.Add(sum, v))}}}
				})},
				{Name: "returnStep", Do: wf.Return{Value: sum}},
			}
		})}},

		{file: "iteration-15.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			sum := wf.NewVar("sum")
			return wf.Steps{
				{Name: "assignStep", Do: wf.Assign{wf.Set(sum, 0)}},
				{Name: "loopStep", Do: wf.For.Range("v", 1, 9, func(v wf.Var) wf.Steps {
					return wf.Steps{{Name: "sumStep", Do: wf.Assign{wf.Set(sum, wf.Add(sum, v))}}}
				})},
				{Name: "returnStep", Do: wf.Return{Value: sum}},
			}
		})}},

		{file: "jumps-03.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			return wf.Steps{
				{Name: "first_step", Do: httpGet("https://www.somewhere.com/callA", nil), Next: "second_step"},
				{Name: "third_step", Do: httpGet("https://www.somewhere.com/callB", nil), Next: wf.End},
				{Name: "second_step", Do: httpGet("https://www.somewhere.com/callC", nil), Next: "third_step"},
			}
		})}},

		{file: "parallel-steps-05.yaml", w: wf.Workflow{Main: main(func(self *wf.SubworkflowDef) wf.Steps {
			args := self.Param("args")
			user, notification := wf.NewVar("user"), wf.NewVar("notification")
			return wf.Steps{
				{Name: "init", Do: wf.Assign{wf.Set(user, wf.Map{}), wf.Set(notification, wf.Map{})}},
				{Name: "parallelStep", Do: wf.Parallel{
					Shared: wf.Vars{user, notification},
					Branches: []wf.Branch{
						{Name: "getUser", Steps: wf.Steps{{Name: "getUserCall",
							Do: httpGet(wf.Add("https://example.com/users/", args.Field("userId")), user)}}},
						{Name: "getNotification", Steps: wf.Steps{{Name: "getNotificationCall",
							Do: httpGet(wf.Add("https://example.com/notification/", args.Field("notificationId")), notification)}}},
					},
				}},
			}
		})}},

		{file: "parallel-steps-08.yaml", w: wf.Workflow{Main: main(func(self *wf.SubworkflowDef) wf.Steps {
			args := self.Param("args")
			total := wf.NewVar("total")
			return wf.Steps{
				{Name: "init", Do: wf.Assign{wf.Set(total, 0)}},
				{Name: "countComments", Do: wf.Parallel{
					Shared: wf.Vars{total},
					For: wf.For("postId", args.Field("posts"), func(postID wf.Var) wf.Steps {
						numComments := wf.NewVar("numComments")
						return wf.Steps{
							{Name: "getPostCommentCount", Do: httpGet(wf.Add("https://example.com/postComments/", postID), numComments)},
							{Name: "add", Do: wf.Assign{wf.Set(total, wf.Add(total, numComments))}},
						}
					}),
				}},
				{Name: "done", Do: wf.Return{Value: total}},
			}
		})}},

		{file: "parallel-steps-11.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			return wf.Steps{
				{Name: "parent", Do: wf.Parallel{
					ConcurrencyLimit: 2,
					For: wf.For.Range("i", 1, 3, func(wf.Var) wf.Steps {
						return wf.Steps{
							{Name: "parentHttpCall", Do: httpGet("www.foo.com", nil)},
							{Name: "nestedChild", Do: wf.Parallel{
								ConcurrencyLimit: 4,
								For: wf.For.Range("j", 1, 5, func(wf.Var) wf.Steps {
									return wf.Steps{{Name: "childHttpCall", Do: httpGet("www.bar.com", nil)}}
								}),
							}},
						}
					}),
				}},
			}
		})}},

		{file: "catching-errors-03.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			apiResponse := wf.NewVar("api_response")
			return wf.Steps{
				{Name: "read_item", Do: wf.Try{
					Call: httpGet("https://host.com/api", apiResponse),
					Except: wf.Except("e", func(e wf.Var) wf.Steps {
						return wf.Steps{
							{Name: "known_errors", Do: wf.Switch{Conditions: []wf.Condition{
								{If: wf.Not(wf.In("HttpError", e.Field("tags"))), Return: &wf.Return{Value: "Connection problem."}},
								{If: wf.Eq(e.Field("code"), 404), Return: &wf.Return{Value: "Sorry, URL wasn't found."}},
								{If: wf.Eq(e.Field("code"), 403), Return: &wf.Return{Value: "Authentication error."}},
							}}},
							{Name: "unhandled_exception", Do: wf.Raise{Value: e}},
						}
					}),
				}},
				{Name: "url_found", Do: wf.Return{Value: apiResponse.Field("body")}},
			}
		})}},

		{file: "retrying-19.yaml", w: func() wf.Workflow {
			predicate := wf.Subworkflow("custom_predicate", func(self *wf.SubworkflowDef) wf.Steps {
				e := self.Param("e")
				return wf.Steps{
					{Name: "what_to_repeat", Do: wf.Switch{Conditions: []wf.Condition{
						{If: wf.Eq(e.Field("code"), 500), Return: &wf.Return{Value: true}},
					}}},
					{Name: "otherwise", Do: wf.Return{Value: false}},
				}
			})
			return wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
				return wf.Steps{
					{Name: "read_item", Do: wf.Try{
						Call: httpGet("https://host.com/api", wf.NewVar("api_response")),
						Retry: &wf.Retry{
							Predicate:  predicate,
							MaxRetries: 5,
							Backoff:    &wf.Backoff{InitialDelay: 2, MaxDelay: 60, Multiplier: 2},
						},
					}},
					{Name: "last_step", Do: wf.Return{Value: "OK"}},
				}
			})}
		}()},

		{file: "raising-errors-05.yaml", stepsOnly: true, w: wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
			return wf.Steps{{Name: "step_a", Do: wf.Raise{Value: wf.Map{"code": 55, "message": "Something went wrong."}}}}
		})}},

		{file: "subworkflows-05.yaml",
			exprs: map[string]string{
				`${"Hello " + first_name + " " + last_name + " from " + country + "."}`: `${((((("Hello " + first_name) + " ") + last_name) + " from ") + country) + "."}`,
				`${output + " " + output2}`: `${(output + " ") + output2}`,
			},
			w: func() wf.Workflow {
				nameMessage := wf.Subworkflow("name_message", func(self *wf.SubworkflowDef) wf.Steps {
					first, last := self.Param("first_name"), self.Param("last_name")
					country := self.ParamDefault("country", "England")
					return wf.Steps{{Name: "prepareMessage", Do: wf.Return{
						Value: wf.Add("Hello ", first, " ", last, " from ", country, "."),
					}}}
				})
				return wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
					output, output2 := wf.NewVar("output"), wf.NewVar("output2")
					return wf.Steps{
						{Name: "call_subworkflow", Do: nameMessage.Call(wf.Args{"first_name": "Ada", "last_name": "Lovelace"}).Result(output)},
						{Name: "call_subworkflow2", Do: nameMessage.Call(wf.Args{"first_name": "Sherlock", "last_name": "Holmes"}).Result(output2)},
						{Name: "return_message", Do: wf.Return{Value: wf.Add(output, " ", output2)}},
					}
				})}
			}()},

		{file: "subworkflows-06.yaml",
			exprs: map[string]string{
				`${"Hello " + first_name + " " + last_name + " from " + country + "."}`: `${((((("Hello " + first_name) + " ") + last_name) + " from ") + country) + "."}`,
				`${output + " " + output2}`: `${(output + " ") + output2}`,
			},
			w: func() wf.Workflow {
				nameMessage := wf.Subworkflow("name_message", func(self *wf.SubworkflowDef) wf.Steps {
					first, last := self.Param("first_name"), self.Param("last_name")
					country := self.ParamDefault("country", "England")
					return wf.Steps{{Name: "prepareMessage", Do: wf.Return{
						Value: wf.Add("Hello ", first, " ", last, " from ", country, "."),
					}}}
				})
				return wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
					output, output2 := wf.NewVar("output"), wf.NewVar("output2")
					return wf.Steps{
						{Name: "call_subworkflow", Do: wf.Assign{wf.Set(output, nameMessage.Expr("Ada", "Lovelace"))}},
						{Name: "call_subworkflow2", Do: wf.Assign{wf.Set(output2, nameMessage.Expr("Sherlock", "Holmes"))}},
						{Name: "return_message", Do: wf.Return{Value: wf.Add(output, " ", output2)}},
					}
				})}
			}()},

		{file: "subworkflows-07.yaml", w: func() wf.Workflow {
			hello := wf.Subworkflow("hello", func(self *wf.SubworkflowDef) wf.Steps {
				return wf.Steps{{Name: "first", Do: wf.Return{Value: wf.Add("Hello ", self.Param("input"))}}}
			})
			return wf.Workflow{Main: main(func(*wf.SubworkflowDef) wf.Steps {
				someOutput := wf.NewVar("some_output")
				return wf.Steps{
					{Name: "first", Do: hello.Call(wf.Args{"input": "Kristof"}).Result(someOutput)},
					{Name: "second", Do: wf.Return{Value: someOutput}},
				}
			})}
		}()},
	}
}

func TestReferenceExamples(t *testing.T) {
	for _, tc := range referenceCases() {
		t.Run(tc.file, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("testdata", "reference", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			var want any
			if err := yaml.Unmarshal(src, &want); err != nil {
				t.Fatal(err)
			}

			ast, err := wf.Resolve(tc.w)
			if err != nil {
				t.Fatal(err)
			}
			out, err := wf.Emit(ast, wf.YAML)
			if err != nil {
				t.Fatal(err)
			}
			var got any
			if err := yaml.Unmarshal(out, &got); err != nil {
				t.Fatalf("output is not YAML: %v\n%s", err, out)
			}
			if tc.stepsOnly {
				m, _ := got.(map[string]any)
				if len(m) != 1 {
					t.Fatalf("want only main in the output:\n%s", out)
				}
				got = m["main"].(map[string]any)["steps"]
			}

			want = replaceExprs(want, tc.exprs)
			if g, w := normalize(got), normalize(want); !reflect.DeepEqual(g, w) {
				gb, _ := yaml.Marshal(g)
				wb, _ := yaml.Marshal(w)
				t.Errorf("output differs from the reference\n--- got\n%s\n--- want\n%s\n--- emitted\n%s", gb, wb, out)
			}
		})
	}
}

func replaceExprs(v any, exprs map[string]string) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = replaceExprs(e, exprs)
		}
	case []any:
		for i, e := range x {
			x[i] = replaceExprs(e, exprs)
		}
	case string:
		if r, ok := exprs[x]; ok {
			return r
		}
	}
	return v
}

// normalize removes the differences that do not change the meaning:
// spaces outside string literals in expressions.
func normalize(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = normalize(e)
		}
		return m
	case []any:
		l := make([]any, len(x))
		for i, e := range x {
			l[i] = normalize(e)
		}
		return l
	case string:
		if strings.HasPrefix(x, "${") && strings.HasSuffix(x, "}") {
			return "${" + stripSpaces(x[2:len(x)-1]) + "}"
		}
	}
	return v
}

func stripSpaces(expr string) string {
	var b strings.Builder
	var quote rune
	escaped := false
	for _, r := range expr {
		switch {
		case quote != 0:
			b.WriteRune(r)
			if escaped {
				escaped = false
			} else if r == '\\' {
				escaped = true
			} else if r == quote {
				quote = 0
			}
		case r == '"' || r == '\'':
			quote = r
			b.WriteRune(r)
		case r == ' ' || r == '\t' || r == '\n':
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
