---
name: update-stdlib
description: Update package std to the latest Workflows standard library reference by editing std/stdlib.json and regenerating the Go code. Use when asked to update, check or add standard library functions such as text.split or sys.log.
---

# Update the standard library

Package `std` is generated from `std/stdlib.json` by `tools/stdgen`, which does not read the web. The design is in `doc/design/expression/design.md`.

## Rules

- The official reference on the web is the source: https://docs.cloud.google.com/workflows/docs/reference/stdlib/overview
- Do not copy descriptions from the reference into the repository. Its text is CC BY 4.0, and copying it requires attribution. Write only names and flags.
- Never edit `*_gen.go` by hand.
- The user is responsible for the table matching the reference. Report every difference with its page URL so that they can review it.
- If the user named specific functions, check only those and leave `checked` as it is. `checked` is the date the whole table was checked.

## Steps

1. **List the functions in the reference.** Download the overview page with curl into the scratchpad and extract the function names with `python3 -I`. Compare them with the names in `std/stdlib.json` to find added and removed functions.

2. **Check the arguments** on each function's page, `https://docs.cloud.google.com/workflows/docs/reference/stdlib/<module>/<function>` (`text.split` is at `text/split`). Compare argument names, order, and whether each is optional.
   - Order matters: expression functions pass arguments by position.
   - When the page does not say whether an argument is optional, do not decide silently. Record the judgment in `doc/design/expression/todo.md` and report it.

3. **Check the blocking functions** in the "Blocking calls" section of the expression reference: https://docs.cloud.google.com/workflows/docs/reference/syntax/expressions
   Two places hold this list and no test compares them, so change both:
   - `blocking` in `std/stdlib.json`
   - `blockingPrefixes` in `resolve.go`, including the date in its comment

4. **Edit `std/stdlib.json`.** An entry is one of:

   ```json
   {"name": "text.split", "blocking": false, "args": [{"name": "source", "optional": false}, {"name": "separator", "optional": false}]}
   {"name": "http.default_retry", "value": true}
   ```

   - `value`: a name used as a value, such as a retry policy, not called.
   - `blocking`: usable only in a call step.
   - Follow the formatting and the order of the existing entries.
   - After checking the whole table, set `checked` to today's date, and update the same date in `doc/design/expression/design.md`.

   The expression helpers (`int`, `string`, `len`, `default`, `if`, ...) are not in the table. They are written by hand in `std/helpers.go`.

5. **Generate and test** from the repository root:

   ```sh
   go generate ./std
   go vet ./... && go test ./...
   ```

   - The generator rejects a non-blocking function whose required argument follows an optional one.
   - Check the generated Go names. Add an abbreviation to `initialisms` in `tools/stdgen/main.go` if a name breaks Go naming.
   - Add a test to `std/std_test.go` for a new function with an unusual shape.

6. **Report** the functions and arguments added, changed and removed, with page URLs, and any judgment calls. Point out changes that break users' code: a removed function, a renamed or reordered argument, an optional argument that became required, and a function that became blocking or stopped being so (its struct name changes).
